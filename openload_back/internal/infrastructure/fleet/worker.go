package fleet

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3/log"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

// RunnerLookup resolves a protocol to its Runner. Satisfied by
// infraexec.Registry.
type RunnerLookup interface {
	Get(protocol string) (domexec.Runner, bool)
}

// SnapshotLookup returns live progress for a run. Satisfied by
// infraexec.ProgressRegistry.
type SnapshotLookup interface {
	GetSnapshot(runID string) (domexec.RunSnapshot, bool)
}

// Agent is the worker half of the fleet. It registers with the master, keeps a
// liveness poll running, runs one shard at a time through the ordinary runner
// registry — accepting assignments pushed to its internal API — and reports
// progress back.
//
// Dispatch is a push (the master dials the worker) so a shard does not wait out
// the poll interval before starting; the poll remains the liveness path, so
// master loss is detected by the same mechanism that keeps the worker alive,
// with no separate channel that could itself fail.
type Agent struct {
	workerID string
	address  string
	hostname string

	master    *MasterClient
	runners   RunnerLookup
	snapshots SnapshotLookup
	sampler   PressureSampler

	heartbeat time.Duration
	timeout   time.Duration

	mu         sync.Mutex
	current    *shardExecution
	registered bool
	// stopping refuses new assignments once shutdown has begun. Flipped under
	// mu so a pushed assignment either completes its wg.Add before Stop's
	// wg.Wait or is refused outright (see startShard).
	stopping bool

	stop chan struct{}
	wg   sync.WaitGroup
}

type shardExecution struct {
	runID      string
	shardIndex int
	cancel     context.CancelFunc

	mu       sync.Mutex
	requests int
	failures int
	vuCount  int
}

type AgentConfig struct {
	WorkerID  string
	Address   string
	Heartbeat time.Duration
	Timeout   time.Duration
}

func NewAgent(master *MasterClient, runners RunnerLookup, snapshots SnapshotLookup, sampler PressureSampler, cfg AgentConfig) *Agent {
	hostname, _ := os.Hostname()
	if cfg.WorkerID == "" {
		// The pod name is a stable identity across restarts of the same pod and
		// is unique within the namespace, which is exactly what the registry
		// needs to update a worker in place rather than double-count it.
		cfg.WorkerID = hostname
	}
	return &Agent{
		workerID:  cfg.WorkerID,
		address:   cfg.Address,
		hostname:  hostname,
		master:    master,
		runners:   runners,
		snapshots: snapshots,
		sampler:   sampler,
		heartbeat: cfg.Heartbeat,
		timeout:   cfg.Timeout,
		stop:      make(chan struct{}),
	}
}

// Start begins the register/poll loop.
func (a *Agent) Start() {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.loop()
	}()
}

func (a *Agent) Stop() {
	// Refuse new work before anything else: the internal server is still
	// listening while Stop runs, and an assignment pushed concurrently with
	// wg.Wait() would call Add on a WaitGroup that may already be at zero —
	// a documented sync.WaitGroup misuse panic. The flag under mu makes every
	// startShard either complete its Add before Wait begins or refuse.
	a.mu.Lock()
	a.stopping = true
	a.mu.Unlock()

	close(a.stop)
	a.abortCurrent()
	a.wg.Wait()
}

// WorkerID is this agent's identity in the fleet.
func (a *Agent) WorkerID() string { return a.workerID }

func (a *Agent) loop() {
	ticker := time.NewTicker(a.heartbeat)
	defer ticker.Stop()

	// lastContact tracks the last successful exchange with the master, not the
	// last attempt: retries that all fail must not look like contact.
	lastContact := time.Now()

	for {
		select {
		case <-a.stop:
			return
		case <-ticker.C:
		}

		// ⚠️ The deadline is deliberately NOT a.heartbeat.
		//
		// A worker at full tilt holds tens of thousands of sockets and its Go
		// scheduler is busy; a 2s round trip to a master that is itself under
		// load is ordinary, not a fault. Deadlining at the tick interval made
		// every slow-but-healthy exchange count as "master unreachable", and
		// enough of them in a row tripped the timeout below, which aborted a
		// perfectly good shard.
		//
		// Half the master timeout keeps the failure detector honest — several
		// consecutive real failures are still needed to trip it — while giving
		// a loaded exchange room to finish.
		deadline := a.timeout / 2
		if deadline < a.heartbeat {
			deadline = a.heartbeat
		}
		ctx, cancel := context.WithTimeout(context.Background(), deadline)
		ok := a.tick(ctx)
		cancel()

		if ok {
			lastContact = time.Now()
			continue
		}

		// Master silent. Keep generating — a brief blip during a rolling
		// restart must not kill a 10-minute run — but give up once the silence
		// exceeds the timeout, so an orphaned worker stops hammering a target
		// nobody is measuring.
		if time.Since(lastContact) > a.timeout {
			if a.abortCurrent() {
				log.Warnw("fleet: master silent past timeout, shard aborted",
					"worker_id", a.workerID, "silence", time.Since(lastContact).String())
			}
			a.markUnregistered()
			lastContact = time.Now() // avoid re-aborting every tick
		}
	}
}

// tick performs one exchange with the master. Returns false when the master
// could not be reached.
func (a *Agent) tick(ctx context.Context) bool {
	if !a.isRegistered() {
		// Announce what we are still running, so a master that already knows
		// about this shard leaves it alone instead of orphaning it.
		activeRun, activeShard := a.activeAssignment()
		resp, err := a.master.Register(ctx, domfleet.RegisterRequest{
			WorkerID:         a.workerID,
			Address:          a.address,
			Hostname:         a.hostname,
			ActiveRunID:      activeRun,
			ActiveShardIndex: activeShard,
		})
		if err != nil || !resp.Accepted {
			return false
		}
		a.markRegistered()
		return true
	}

	req := a.heartbeatRequest()
	resp, err := a.master.Heartbeat(ctx, req)
	if err != nil {
		return false
	}
	if !resp.Known {
		// The master restarted and lost its registry. Re-announce on the next
		// tick rather than heartbeating into a void.
		a.markUnregistered()
		return true
	}

	if resp.CancelRunID != "" {
		a.cancelRun(resp.CancelRunID)
	}
	return true
}

func (a *Agent) heartbeatRequest() domfleet.HeartbeatRequest {
	req := domfleet.HeartbeatRequest{
		WorkerID: a.workerID,
		Status:   domfleet.WorkerIdle,
	}
	if a.sampler != nil {
		req.Pressure = a.sampler.Pressure()
	}

	a.mu.Lock()
	current := a.current
	a.mu.Unlock()

	if current == nil {
		return req
	}

	req.Status = domfleet.WorkerBusy
	req.RunID = current.runID

	// Prefer live runner state over the counters we last cached: the snapshot
	// is what the master shows as progress.
	if snap, ok := a.snapshots.GetSnapshot(current.runID); ok {
		req.Requests = snap.TotalRequests
		req.Failures = snap.TotalFailures
		if len(snap.History) > 0 {
			req.VUCount = snap.History[len(snap.History)-1].UserCount
		}
		current.mu.Lock()
		current.requests, current.failures, current.vuCount = req.Requests, req.Failures, req.VUCount
		current.mu.Unlock()
		return req
	}

	current.mu.Lock()
	req.Requests, req.Failures, req.VUCount = current.requests, current.failures, current.vuCount
	current.mu.Unlock()
	return req
}

// startShard begins executing an assignment.
//
// Returns false when this worker is already running a shard. A repeat of the
// same assignment is a benign retry; a different one means the master thinks
// this worker is free when it is not, and refusing keeps one shard per worker —
// the invariant the whole port budget rests on. The caller turns a refusal into
// a distinguishable status so the master can fail that shard immediately rather
// than wait on a worker that never accepted it.
func (a *Agent) startShard(assignment domfleet.ShardAssignment) bool {
	a.mu.Lock()
	if a.stopping {
		// Shutdown has begun. The master treats the refusal as a failed
		// shard, which is the honest answer for a worker that is leaving.
		a.mu.Unlock()
		return false
	}
	if a.current != nil {
		busyWith := a.current.runID
		a.mu.Unlock()
		return busyWith == assignment.RunID
	}

	var plan domexec.Plan
	if err := json.Unmarshal(assignment.PlanJSON, &plan); err != nil {
		a.mu.Unlock()
		log.Errorw("fleet: undecodable shard plan", "run_id", assignment.RunID, "error", err)
		a.reportResult(assignment, domfleet.ShardFailed, domexec.Result{
			Status: domanalytics.RunStatusFailed,
		}, err.Error())
		return true
	}

	deadline := time.Duration(assignment.DeadlineSec) * time.Second
	if deadline <= 0 {
		deadline = time.Hour
	}
	ctx, cancel := context.WithTimeout(context.Background(), deadline)

	exec := &shardExecution{
		runID:      assignment.RunID,
		shardIndex: assignment.ShardIndex,
		cancel:     cancel,
	}
	a.current = exec
	// Add while still holding mu: Stop() flips `stopping` under the same
	// lock, so this Add either happens-before Stop's wg.Wait or never happens.
	a.wg.Add(1)
	a.mu.Unlock()

	log.Infow("fleet: shard started",
		"worker_id", a.workerID, "run_id", assignment.RunID,
		"shard", assignment.ShardIndex, "of", assignment.ShardCount,
		"load_value", plan.LoadValue)

	go func() {
		defer a.wg.Done()
		defer cancel()
		a.runShard(ctx, assignment, plan)
	}()
	return true
}

func (a *Agent) runShard(ctx context.Context, assignment domfleet.ShardAssignment, plan domexec.Plan) {
	defer a.clearCurrent(assignment.RunID)

	runner, ok := a.runners.Get(plan.Kind)
	if !ok {
		a.reportResult(assignment, domfleet.ShardFailed, domexec.Result{
			Status: domanalytics.RunStatusFailed,
		}, "no runner for kind "+plan.Kind)
		return
	}

	// Stream digests while the shard runs so the master's live view stays
	// current without it having to poll every worker.
	//
	// finished is separate from ctx on purpose. A shard that completes normally
	// leaves ctx alive until its deadline (the deferred cancel runs only after
	// this function returns), so keying the streamer off ctx alone would hold
	// the result back until the deadline expired — the master would wait
	// minutes for a shard that finished in seconds.
	finished := make(chan struct{})
	digestDone := make(chan struct{})
	go func() {
		defer close(digestDone)
		a.streamDigests(ctx, finished, assignment)
	}()

	result, err := runner.Execute(ctx, plan)
	close(finished)
	<-digestDone

	switch {
	case err != nil:
		a.reportResult(assignment, domfleet.ShardFailed, domexec.Result{
			Status: domanalytics.RunStatusFailed,
		}, err.Error())
	case ctx.Err() != nil:
		// Cancelled or deadline hit: report what was generated, flagged, rather
		// than discarding it. The master decides what a partial run means.
		a.reportResult(assignment, domfleet.ShardAborted, result, ctx.Err().Error())
	default:
		a.reportResult(assignment, domfleet.ShardCompleted, result, "")
	}
}

// streamDigests pushes a progress digest once per heartbeat until the shard
// ends — either because it finished (finished closed) or because it was
// cancelled or hit its deadline (ctx done).
func (a *Agent) streamDigests(ctx context.Context, finished <-chan struct{}, assignment domfleet.ShardAssignment) {
	ticker := time.NewTicker(a.heartbeat)
	defer ticker.Stop()

	for {
		select {
		case <-finished:
			return
		case <-ctx.Done():
			return
		case <-a.stop:
			return
		case <-ticker.C:
		}

		snap, ok := a.snapshots.GetSnapshot(assignment.RunID)
		if !ok {
			continue
		}

		digest := domfleet.Digest{
			WorkerID:    a.workerID,
			RunID:       assignment.RunID,
			ShardIndex:  assignment.ShardIndex,
			ElapsedSec:  snap.ElapsedSec,
			DurationSec: snap.DurationSec,
			Requests:    snap.TotalRequests,
			Failures:    snap.TotalFailures,
		}
		if len(snap.History) > 0 {
			digest.VUCount = snap.History[len(snap.History)-1].UserCount
		}
		if a.sampler != nil {
			digest.Pressure = a.sampler.Pressure()
		}
		if encoded, err := json.Marshal(snap); err == nil {
			digest.SnapshotJSON = encoded
		}

		sendCtx, cancel := context.WithTimeout(context.Background(), a.heartbeat)
		if err := a.master.SendDigest(sendCtx, digest); err != nil {
			// Digests are best-effort: a dropped one costs a stale second in
			// the live view, nothing more. Master loss is handled by the poll
			// loop, which owns the timeout.
			log.Debugw("fleet: digest not delivered", "run_id", assignment.RunID, "error", err)
		}
		cancel()
	}
}

// reportResult sends the final shard outcome, retrying briefly because this is
// the one message whose loss would leave the master waiting on a shard that
// already finished.
func (a *Agent) reportResult(assignment domfleet.ShardAssignment, status string, result domexec.Result, errMsg string) {
	payload := domfleet.ShardResult{
		WorkerID:   a.workerID,
		RunID:      assignment.RunID,
		ShardIndex: assignment.ShardIndex,
		Status:     status,
		Error:      errMsg,
	}
	if encoded, err := json.Marshal(result); err == nil {
		payload.ResultJSON = encoded
	} else {
		log.Errorw("fleet: cannot encode shard result", "run_id", assignment.RunID, "error", err)
	}

	for attempt := 0; attempt < 3; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := a.master.SendResult(ctx, payload)
		cancel()
		if err == nil {
			return
		}
		log.Warnw("fleet: result delivery failed",
			"run_id", assignment.RunID, "attempt", attempt+1, "error", err)
		select {
		case <-a.stop:
			return
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	log.Errorw("fleet: giving up on result delivery", "run_id", assignment.RunID)
}

// AcceptAssignment starts a shard pushed directly by the master, bypassing the
// poll interval so dispatch latency does not become ramp skew between shards.
//
// Returns false when this worker is already busy with a different run.
func (a *Agent) AcceptAssignment(assignment domfleet.ShardAssignment) bool {
	return a.startShard(assignment)
}

// CancelRun stops the shard for runID, if this worker is running it.
func (a *Agent) CancelRun(runID string) { a.cancelRun(runID) }

func (a *Agent) cancelRun(runID string) {
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()

	if current != nil && current.runID == runID {
		current.cancel()
	}
}

// abortCurrent stops the running shard. Returns whether there was one.
//
// It only cancels: runShard is already waiting on that context and reports the
// aborted result itself, so the outcome travels one path whether the abort came
// from a user cancel, the deadline, or master silence.
func (a *Agent) abortCurrent() bool {
	a.mu.Lock()
	current := a.current
	a.mu.Unlock()

	if current == nil {
		return false
	}
	current.cancel()
	return true
}

func (a *Agent) clearCurrent(runID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current != nil && a.current.runID == runID {
		a.current = nil
	}
}

// activeAssignment reports the shard this agent is generating right now, or
// ("", 0) when idle. Sent with re-registration so the master can tell "I
// restarted" from "I am alive, we just lost touch".
func (a *Agent) activeAssignment() (string, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current == nil {
		return "", 0
	}
	return a.current.runID, a.current.shardIndex
}

func (a *Agent) isRegistered() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.registered
}

func (a *Agent) markRegistered() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.registered = true
}

func (a *Agent) markUnregistered() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.registered = false
}

// CurrentRun reports the run this worker is executing, if any.
func (a *Agent) CurrentRun() (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current == nil {
		return "", false
	}
	return a.current.runID, true
}
