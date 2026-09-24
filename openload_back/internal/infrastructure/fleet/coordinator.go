package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"slices"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3/log"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
	infraexec "openload-backend/internal/infrastructure/execution"
	httprunner "openload-backend/internal/infrastructure/execution/http"
)

// PressureSampler reports the master's own resource pressure in [0, 1+].
// Satisfied by autoscale.CombinedSampler.
type PressureSampler interface {
	Pressure() float64
}

// distributedRun is the master's in-flight state for one distributed run.
type distributedRun struct {
	runID      string
	shardCount int
	startedAt  time.Time

	mu        sync.Mutex
	results   map[int]domexec.Result // by shard index
	statuses  map[int]string
	snapshots map[int]domexec.RunSnapshot
	done      chan struct{}
	closeOnce sync.Once
}

func (d *distributedRun) recordResult(shardIndex int, status string, result domexec.Result) {
	d.mu.Lock()
	d.results[shardIndex] = result
	d.statuses[shardIndex] = status
	complete := len(d.results) >= d.shardCount
	d.mu.Unlock()

	if complete {
		d.closeOnce.Do(func() { close(d.done) })
	}
}

// abandon releases anything waiting on this run. Used when a shard's worker is
// declared lost: without it the master would wait for a result that can never
// arrive, right up to the run deadline.
func (d *distributedRun) abandon() {
	d.closeOnce.Do(func() { close(d.done) })
}

func (d *distributedRun) recordSnapshot(shardIndex int, snap domexec.RunSnapshot) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.snapshots[shardIndex] = snap
}

func (d *distributedRun) mergedSnapshot() domexec.RunSnapshot {
	d.mu.Lock()
	snaps := make([]domexec.RunSnapshot, 0, len(d.snapshots))
	indexes := make([]int, 0, len(d.snapshots))
	for idx := range d.snapshots {
		indexes = append(indexes, idx)
	}
	slices.Sort(indexes)
	for _, idx := range indexes {
		snaps = append(snaps, d.snapshots[idx])
	}
	d.mu.Unlock()

	return MergeSnapshots(snaps)
}

// collected returns the shard results gathered so far, in shard order, plus
// whether any shard is missing.
func (d *distributedRun) collected() ([]domexec.Result, []int) {
	d.mu.Lock()
	defer d.mu.Unlock()

	out := make([]domexec.Result, 0, d.shardCount)
	var missing []int
	for i := 0; i < d.shardCount; i++ {
		res, ok := d.results[i]
		if !ok {
			missing = append(missing, i)
			continue
		}
		out = append(out, res)
	}
	return out, missing
}

// Dispatcher sends assignments to a worker. Split out so the coordinator can be
// tested without HTTP.
type Dispatcher interface {
	StartShard(ctx context.Context, worker domfleet.Worker, assignment domfleet.ShardAssignment) error
	CancelShard(ctx context.Context, worker domfleet.Worker, runID string) error
}

// Coordinator is the master half of the fleet: it plans shards, dispatches
// them, merges what comes back, and decides what to do when a worker or the
// master itself disappears.
type Coordinator struct {
	registry  *WorkerRegistry
	dispatch  Dispatcher
	sampler   PressureSampler
	loadShare float64
	ceiling   float64
	timeout   time.Duration
	heartbeat time.Duration

	shards domfleet.ShardRepository

	mu   sync.RWMutex
	runs map[string]*distributedRun

	// pendingCancel holds runs a user stopped. Cancellation rides the next
	// heartbeat because the master keeps no open channel to workers.
	pendingCancel map[string]map[string]struct{} // workerID -> runIDs

	stop chan struct{}
	wg   sync.WaitGroup
	now  func() time.Time
}

type CoordinatorConfig struct {
	LoadShare       float64
	PressureCeiling float64
	MasterTimeout   time.Duration
	Heartbeat       time.Duration

	// Shards persists dispatched assignments so a restarted master can reap
	// runs it no longer remembers. Optional: nil keeps the fleet fully
	// in-memory, at the cost of orphaned runs surviving a restart as RUNNING.
	Shards domfleet.ShardRepository
}

func NewCoordinator(reg *WorkerRegistry, dispatch Dispatcher, sampler PressureSampler, cfg CoordinatorConfig) *Coordinator {
	return &Coordinator{
		registry:      reg,
		dispatch:      dispatch,
		sampler:       sampler,
		loadShare:     cfg.LoadShare,
		ceiling:       cfg.PressureCeiling,
		timeout:       cfg.MasterTimeout,
		heartbeat:     cfg.Heartbeat,
		shards:        cfg.Shards,
		runs:          make(map[string]*distributedRun),
		pendingCancel: make(map[string]map[string]struct{}),
		stop:          make(chan struct{}),
		now:           time.Now,
	}
}

// Start begins the background reaper that expires silent workers.
func (c *Coordinator) Start() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(c.timeout / 2)
		defer ticker.Stop()
		for {
			select {
			case <-c.stop:
				return
			case <-ticker.C:
				c.reap()
			}
		}
	}()
}

func (c *Coordinator) Stop() {
	close(c.stop)
	c.wg.Wait()
}

// reap marks silent workers lost and unblocks any run waiting on their shards.
func (c *Coordinator) reap() {
	for _, worker := range c.registry.ExpireStale() {
		log.Warnw("fleet worker lost", "worker_id", worker.ID, "run_id", worker.RunID)
		if worker.RunID == "" {
			continue
		}
		c.mu.RLock()
		run, ok := c.runs[worker.RunID]
		c.mu.RUnlock()
		if !ok {
			continue
		}
		// Record the shard as failed rather than waiting for a result that is
		// never coming: the merge then reports the run as failed, which is
		// honest — the requested load was not generated.
		run.recordResult(worker.ShardIndex, domfleet.ShardFailed, domexec.Result{
			Status: domanalytics.RunStatusFailed,
		})
		run.abandon()
	}
	// Workers lost for ten timeouts are gone for good, not restarting.
	c.registry.Prune(10 * c.timeout)
}

// Pressure reports the master's own resource pressure, 0 when unsampled.
func (c *Coordinator) Pressure() float64 {
	if c.sampler == nil {
		return 0
	}
	return c.sampler.Pressure()
}

// Plan decides the shard layout for a run without dispatching anything.
func (c *Coordinator) Plan(plan domexec.Plan) (ShardPlan, error) {
	return PlanShards(plan, c.registry.Available(), c.registry.Registered(),
		c.loadShare, c.Pressure(), c.ceiling)
}

// RegisterWorker records a worker and fails any shard it abandoned by
// re-registering.
//
// A restarted pod comes back under the same ID and heartbeats normally, so the
// stale-worker reaper never fires for it — without this the run it was holding
// would wait for a result nobody owes, all the way to its deadline.
func (c *Coordinator) RegisterWorker(req domfleet.RegisterRequest) *domfleet.Worker {
	worker, orphan := c.registry.Register(req)
	if orphan.RunID == "" {
		return worker
	}

	c.mu.RLock()
	run, ok := c.runs[orphan.RunID]
	c.mu.RUnlock()
	if !ok {
		return worker
	}

	log.Warnw("fleet: worker re-registered mid-shard, failing its shard",
		"worker_id", req.WorkerID, "run_id", orphan.RunID, "shard", orphan.ShardIndex)
	run.recordResult(orphan.ShardIndex, domfleet.ShardFailed, domexec.Result{
		Status: domanalytics.RunStatusFailed,
	})
	run.abandon()
	return worker
}

// Distribute plans and dispatches a run across the fleet, returning the plan
// the master itself should execute plus a handle for collecting the rest.
//
// The master's own shard is deliberately executed by the caller rather than
// here: it goes through the same runner path as a single-process run, so the
// non-distributed code path stays the one that is exercised in every test.
//
// Returns the domfleet.RunHandle port, not the concrete type, so callers can
// depend on the interface: *RunHandle is an implementation detail of this
// package that nothing outside it names.
func (c *Coordinator) Distribute(ctx context.Context, plan domexec.Plan, deadlineSec int) (domexec.Plan, domfleet.RunHandle, error) {
	shardPlan, err := c.Plan(plan)
	if err != nil {
		return domexec.Plan{}, nil, err
	}

	if shardPlan.ShardCount <= 1 && shardPlan.MasterRuns() {
		// Nothing to distribute — run it exactly as before the fleet existed.
		return plan, nil, nil
	}

	// Global hooks run ONCE, on the master, before anything is dispatched.
	//
	// They cannot be delegated to shard 0. Every shard is dispatched in the
	// same loop below, so at dispatch time shard 0 has not run the hook yet and
	// PreHookVars is still empty — shards 1..N would receive stripped hooks and
	// no variables, and every `from: pre_hook` path param in the scenario would
	// fail to resolve. Hoisting also removes the barrier that "shard 0 seeds,
	// everyone else waits" would otherwise need.
	//
	// This is setup, not load, so it does not violate MASTER_LOAD_SHARE=0.
	if plan.GlobalPreHook != nil {
		vars, hookErr := c.runGlobalHook(ctx, *plan.GlobalPreHook, plan.PreHookVars)
		if hookErr != nil && plan.GlobalPreHook.AbortOnFailure {
			return domexec.Plan{}, nil, fmt.Errorf("global pre-hook failed: %w", hookErr)
		}
		if len(vars) > 0 {
			plan.PreHookVars = vars
		}
		log.Infow("fleet: global pre-hook executed on master",
			"run_id", plan.RunID, "vars", len(plan.PreHookVars))
	}

	startedAt := c.now()
	run := &distributedRun{
		runID:      plan.RunID,
		shardCount: shardPlan.ShardCount,
		startedAt:  startedAt,
		results:    make(map[int]domexec.Result),
		statuses:   make(map[int]string),
		snapshots:  make(map[int]domexec.RunSnapshot),
		done:       make(chan struct{}),
	}

	c.mu.Lock()
	c.runs[plan.RunID] = run
	c.mu.Unlock()

	// Dispatch every shard with the hooks stripped: the coordinator ran them
	// once above, so no pod re-seeds the fixtures.
	dispatched := 0
	for pos, worker := range shardPlan.Workers {
		shardIndex := shardPlan.ShardIndexFor(pos)
		shard := domexec.Shard{
			Index: shardIndex, Count: shardPlan.ShardCount, WorkerID: worker.ID,
		}
		slice := domexec.ApplyShard(plan, shard)
		// Every shard gets hooks stripped, the master's extracted variables
		// injected, and the array-valued variables split into disjoint slices —
		// no shard re-runs the setup, all of them can resolve `from: pre_hook`
		// references, and no two shards rotate through the same ids.
		slice = domexec.StripGlobalHooks(slice, domexec.PartitionPreHookVars(plan.PreHookVars, shard))

		planJSON, marshalErr := json.Marshal(slice)
		if marshalErr != nil {
			return domexec.Plan{}, nil, fmt.Errorf("marshal shard plan: %w", marshalErr)
		}

		assignment := domfleet.ShardAssignment{
			RunID:       plan.RunID,
			ShardIndex:  shardIndex,
			ShardCount:  run.shardCount,
			PlanJSON:    planJSON,
			StartedAt:   startedAt,
			DeadlineSec: deadlineSec,
		}

		// Claim BEFORE dispatching. Available() and dispatch are separate
		// steps, so two runs planned concurrently would otherwise both send to
		// the same idle worker; the worker refuses the second, but the master
		// would have counted it dispatched and then waited for a result that
		// never comes.
		if !c.registry.TryClaim(worker.ID, plan.RunID, shardIndex) {
			log.Warnw("fleet: worker taken between planning and dispatch",
				"worker_id", worker.ID, "run_id", plan.RunID)
			run.recordResult(shardIndex, domfleet.ShardFailed, domexec.Result{
				Status: domanalytics.RunStatusFailed,
			})
			continue
		}

		if err := c.dispatch.StartShard(ctx, worker, assignment); err != nil {
			// A worker that cannot be reached at dispatch time is treated as a
			// failed shard immediately rather than waited on: the run will
			// report failed, which beats a run that hangs to its deadline and
			// then reports numbers from a fraction of the requested load.
			log.Errorw("fleet dispatch failed", "worker_id", worker.ID, "run_id", plan.RunID, "error", err)
			c.registry.Release(worker.ID)
			run.recordResult(shardIndex, domfleet.ShardFailed, domexec.Result{
				Status: domanalytics.RunStatusFailed,
			})
			continue
		}

		c.recordShard(plan.RunID, shardIndex, run.shardCount, worker.ID,
			domfleet.ShardRunning, startedAt, deadlineSec)
		dispatched++
	}

	if dispatched == 0 && !shardPlan.MasterRuns() {
		c.Forget(plan.RunID)
		return domexec.Plan{}, nil, domfleet.ErrNoCapacity
	}

	masterPlan := plan
	if shardPlan.MasterRuns() {
		masterShard := domexec.Shard{Index: shardPlan.MasterShardIndex, Count: run.shardCount}
		masterPlan = domexec.ApplyShard(plan, masterShard)
		// Stripped for the same reason as the workers: the hook already ran
		// above, and leaving it here would seed the fixtures a second time
		// underneath shards that are already generating against them. The
		// variables are partitioned the same way, so the master rotates
		// through its own share of the ids rather than reusing the workers'.
		masterPlan = domexec.StripGlobalHooks(masterPlan, domexec.PartitionPreHookVars(plan.PreHookVars, masterShard))
	} else {
		// The master is not generating load; it still owns the run's lifecycle.
		masterPlan = domexec.Plan{}
	}

	return masterPlan, &RunHandle{
		coordinator: c,
		run:         run,
		shardPlan:   shardPlan,
	}, nil
}

// runGlobalHook executes a one-shot setup/teardown phase on the master and
// returns any variables it extracted.
//
// Uses the same executor as the single-process path (httprunner.ExecuteGlobalHook),
// so a hook behaves identically whether or not the run is distributed — the
// alternative, a second implementation here, would drift.
func (c *Coordinator) runGlobalHook(ctx context.Context, hook domexec.GlobalHook, vars domexec.PreHookResult) (domexec.PreHookResult, error) {
	timeout := time.Duration(hook.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return httprunner.ExecuteGlobalHook(ctx, &nethttp.Client{Timeout: timeout}, hook, vars)
}

// RunPostHook executes the run's teardown on the master, after every shard has
// reported. Non-fatal by contract: a failed cleanup must not turn a completed
// run into a failed one.
func (h *RunHandle) RunPostHook(ctx context.Context, plan domexec.Plan) {
	if plan.GlobalPostHook == nil {
		return
	}
	if _, err := h.coordinator.runGlobalHook(ctx, *plan.GlobalPostHook, plan.PreHookVars); err != nil {
		log.Warnw("fleet: global post-hook failed", "run_id", plan.RunID, "error", err)
	}
}

// recordShard persists a dispatched assignment, best-effort.
//
// A failure here is logged, not fatal: losing the record costs the ability to
// reap this run after a restart, whereas aborting the dispatch would cost the
// run itself. The cheaper failure wins.
func (c *Coordinator) recordShard(runID string, shardIndex, shardCount int, workerID, status string, startedAt time.Time, deadlineSec int) {
	if c.shards == nil {
		return
	}
	deadlineAt := startedAt.Add(time.Duration(deadlineSec) * time.Second)
	if deadlineSec <= 0 {
		// The master's own shard has no dispatch deadline — it is bounded by
		// the run context. Leave the deadline in the past so a record that
		// somehow survives as "running" is reapable rather than immortal.
		deadlineAt = startedAt
	}
	err := c.shards.RecordShard(domfleet.ShardRecord{
		RunID:        runID,
		ShardIndex:   shardIndex,
		ShardCount:   shardCount,
		WorkerID:     workerID,
		Status:       status,
		DispatchedAt: startedAt,
		DeadlineAt:   deadlineAt,
	})
	if err != nil {
		log.Warnw("fleet: could not persist shard record",
			"run_id", runID, "shard", shardIndex, "error", err)
	}
}

// ReapOrphanedRuns finds distributed runs abandoned by a previous master
// process and hands them to onOrphan for cleanup.
//
// Called once at boot. Only shards past their deadline are considered: a run
// still inside its deadline may legitimately be in flight, and reaping it would
// kill a healthy run that merely outlived a master restart.
//
// The workers themselves need no involvement — they abort on MASTER_TIMEOUT
// long before any run deadline, so by the time a run shows up here nothing is
// still generating load for it.
func (c *Coordinator) ReapOrphanedRuns(onOrphan func(runID string) error) {
	if c.shards == nil {
		return
	}

	runIDs, err := c.shards.UnfinishedRunIDs(c.now())
	if err != nil {
		log.Errorw("fleet: could not scan for orphaned runs", "error", err)
		return
	}

	for _, runID := range runIDs {
		log.Warnw("fleet: reaping run orphaned by a master restart", "run_id", runID)
		if err := onOrphan(runID); err != nil {
			log.Errorw("fleet: could not reap orphaned run", "run_id", runID, "error", err)
			continue
		}
		if err := c.shards.DeleteShards(runID); err != nil {
			log.Warnw("fleet: could not clear shard records", "run_id", runID, "error", err)
		}
	}
}

// RunHandle is the master's view of one in-flight distributed run.
type RunHandle struct {
	coordinator *Coordinator
	run         *distributedRun
	shardPlan   ShardPlan
}

// MasterRuns reports whether the master generates load for this run.
func (h *RunHandle) MasterRuns() bool { return h.shardPlan.MasterRuns() }

// ShardCount is the number of shards the run was split into.
func (h *RunHandle) ShardCount() int { return h.run.shardCount }

// RecordMasterResult files the master's own shard result.
func (h *RunHandle) RecordMasterResult(status string, result domexec.Result) {
	if !h.shardPlan.MasterRuns() {
		return
	}
	h.run.recordResult(h.shardPlan.MasterShardIndex, status, result)
	// The master's shard gets a record too, so the per-shard view accounts for
	// the whole run rather than showing a gap where shard 0 should be.
	h.coordinator.recordShard(h.run.runID, h.shardPlan.MasterShardIndex,
		h.run.shardCount, "", status, h.run.startedAt, 0)
	h.coordinator.recordOutcome(h.run.runID, h.shardPlan.MasterShardIndex, status, "", result)
}

// RecordMasterSnapshot files the master's own live snapshot for the merged
// progress view.
func (h *RunHandle) RecordMasterSnapshot(snap domexec.RunSnapshot) {
	if !h.shardPlan.MasterRuns() {
		return
	}
	h.run.recordSnapshot(h.shardPlan.MasterShardIndex, snap)
}

// Snapshot returns the merged live progress across all shards.
func (h *RunHandle) Snapshot() domexec.RunSnapshot { return h.run.mergedSnapshot() }

// Wait blocks until every shard has reported or ctx ends, then returns the
// merged result.
//
// A context that ends first is not an error here: the shards that did report
// are merged and returned alongside the list of those that did not, so a
// partial run is still stored with an explicit record of what is missing
// rather than being discarded.
func (h *RunHandle) Wait(ctx context.Context) (domexec.Result, []int, error) {
	select {
	case <-h.run.done:
	case <-ctx.Done():
	}

	results, missing := h.run.collected()
	if len(results) == 0 {
		return domexec.Result{}, missing, errors.New("no shard reported a result")
	}

	merged := MergeResults(results)
	if len(missing) > 0 {
		merged.Status = domanalytics.RunStatusFailed
	}
	return merged, missing, nil
}

// Release returns this run's workers to the idle pool and drops its state.
func (h *RunHandle) Release() { h.coordinator.Forget(h.run.runID) }

// SubmitDigest records a worker's periodic progress report.
func (c *Coordinator) SubmitDigest(digest domfleet.Digest) error {
	c.mu.RLock()
	run, ok := c.runs[digest.RunID]
	c.mu.RUnlock()
	if !ok {
		return domfleet.ErrShardUnknown
	}

	var snap domexec.RunSnapshot
	if len(digest.SnapshotJSON) > 0 {
		if err := json.Unmarshal(digest.SnapshotJSON, &snap); err != nil {
			return fmt.Errorf("decode digest snapshot: %w", err)
		}
	}
	snap.TotalRequests = digest.Requests
	snap.TotalFailures = digest.Failures
	if snap.ElapsedSec == 0 {
		snap.ElapsedSec = digest.ElapsedSec
	}
	if snap.DurationSec == 0 {
		snap.DurationSec = digest.DurationSec
	}

	run.recordSnapshot(digest.ShardIndex, snap)
	return nil
}

// SubmitResult records a worker's final shard result.
func (c *Coordinator) SubmitResult(res domfleet.ShardResult) error {
	c.mu.RLock()
	run, ok := c.runs[res.RunID]
	c.mu.RUnlock()
	if !ok {
		return domfleet.ErrShardUnknown
	}

	var result domexec.Result
	if len(res.ResultJSON) > 0 {
		if err := json.Unmarshal(res.ResultJSON, &result); err != nil {
			return fmt.Errorf("decode shard result: %w", err)
		}
	}
	if res.Status != domfleet.ShardCompleted {
		result.Status = domanalytics.RunStatusFailed
	}

	run.recordResult(res.ShardIndex, res.Status, result)
	c.registry.Release(res.WorkerID)
	c.recordOutcome(res.RunID, res.ShardIndex, res.Status, res.Error, result)
	return nil
}

// recordOutcome persists a finished shard's summary, best-effort.
//
// This is the per-shard attribution the merge itself destroys: merging unions
// every shard's samples to compute true run percentiles, after which there is
// no way to ask which pod was slow.
func (c *Coordinator) recordOutcome(runID string, shardIndex int, status, errMsg string, result domexec.Result) {
	if c.shards == nil {
		return
	}

	outcome := domfleet.ShardOutcome{Status: status, Error: errMsg}
	var samples []float64
	for _, route := range result.Routes {
		outcome.Requests += route.Requests
		outcome.Failures += route.Failures
		samples = append(samples, preferredSamples(route)...)
	}
	// infraexec.Percentile, not a local implementation: per-shard numbers get
	// compared against the run's own percentiles, and two different rounding
	// conventions would make a shard look faster or slower than the run it is
	// part of for no reason. Note it takes percent (0-100), not a fraction.
	outcome.P50MS = infraexec.Percentile(samples, 50)
	outcome.P95MS = infraexec.Percentile(samples, 95)
	outcome.P99MS = infraexec.Percentile(samples, 99)

	if err := c.shards.RecordShardOutcome(runID, shardIndex, outcome); err != nil {
		log.Warnw("fleet: could not persist shard outcome",
			"run_id", runID, "shard", shardIndex, "error", err)
	}
}

// preferredSamples picks the latency series that best represents a route,
// mirroring infraexec.PreferredLatencyTimes: for WebSocket the message times
// are the real application latency, and response times are mostly handshakes.
func preferredSamples(route domexec.RouteResult) []float64 {
	switch {
	case len(route.MessageTimesMS) > 0:
		return route.MessageTimesMS
	case len(route.HandshakeTimesMS) > 0:
		return route.HandshakeTimesMS
	default:
		return route.ResponseTimesMS
	}
}

// Cancel stops a run across the fleet.
//
// Each worker is pushed to directly for immediacy, and the stop is *also*
// queued for its next heartbeat. Belt and braces on purpose: a user pressing
// stop expects the load to end now, but a worker that is mid-restart or
// briefly unreachable would miss the push, and an uncancelled worker keeps
// hammering the target until the run's deadline.
func (c *Coordinator) Cancel(runID string) {
	workers := c.registry.WorkersForRun(runID)

	c.mu.Lock()
	for _, worker := range workers {
		if c.pendingCancel[worker.ID] == nil {
			c.pendingCancel[worker.ID] = make(map[string]struct{})
		}
		c.pendingCancel[worker.ID][runID] = struct{}{}
	}
	c.mu.Unlock()

	for _, worker := range workers {
		go func(w domfleet.Worker) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := c.dispatch.CancelShard(ctx, w, runID); err != nil {
				// Not fatal: the queued copy still rides the next heartbeat.
				log.Warnw("fleet: cancel push failed, will retry on heartbeat",
					"worker_id", w.ID, "run_id", runID, "error", err)
			}
		}(worker)
	}
}

// TakeCancel returns and clears a queued cancellation for a worker.
func (c *Coordinator) TakeCancel(workerID string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for runID := range c.pendingCancel[workerID] {
		delete(c.pendingCancel[workerID], runID)
		if len(c.pendingCancel[workerID]) == 0 {
			delete(c.pendingCancel, workerID)
		}
		return runID
	}
	return ""
}

// Forget drops a run's state and frees its workers.
func (c *Coordinator) Forget(runID string) {
	c.mu.Lock()
	run, ok := c.runs[runID]
	delete(c.runs, runID)
	// pendingCancel maps workerID -> set of runIDs, so a forgotten run must be
	// dropped from every worker's set — deleting the top-level key by runID
	// would only match a worker that happened to be named after the run.
	for workerID, set := range c.pendingCancel {
		delete(set, runID)
		if len(set) == 0 {
			delete(c.pendingCancel, workerID)
		}
	}
	c.mu.Unlock()

	if ok {
		run.abandon()
	}
	for _, worker := range c.registry.WorkersForRun(runID) {
		c.registry.Release(worker.ID)
	}

	// Shard records are NOT deleted here. They double as the run's per-shard
	// analytics, which outlive the run itself; the boot-time reaper filters on
	// (status, deadline) through an index, so leaving finished rows in place
	// does not slow it down. They are removed with the run in DeleteRun.
	//
	// Any shard still marked running at this point never reported — dispatch
	// failed, or its worker vanished. Mark them so the boot reaper does not
	// later mistake a finished run for an abandoned one.
	if c.shards != nil {
		for _, rec := range c.shardsStillRunning(runID) {
			if err := c.shards.MarkShardStatus(runID, rec.ShardIndex, domfleet.ShardFailed); err != nil {
				log.Warnw("fleet: could not close out shard record",
					"run_id", runID, "shard", rec.ShardIndex, "error", err)
			}
		}
	}
}

func (c *Coordinator) shardsStillRunning(runID string) []domfleet.ShardRecord {
	recs, err := c.shards.ShardsForRun(runID)
	if err != nil {
		log.Warnw("fleet: could not read shard records", "run_id", runID, "error", err)
		return nil
	}
	var out []domfleet.ShardRecord
	for _, rec := range recs {
		if rec.Status == domfleet.ShardRunning {
			out = append(out, rec)
		}
	}
	return out
}

// SnapshotFor returns the merged live snapshot of a distributed run, for the
// progress endpoint.
func (c *Coordinator) SnapshotFor(runID string) (domexec.RunSnapshot, bool) {
	c.mu.RLock()
	run, ok := c.runs[runID]
	c.mu.RUnlock()
	if !ok {
		return domexec.RunSnapshot{}, false
	}
	return run.mergedSnapshot(), true
}

// ActiveRuns lists the distributed runs the master is currently tracking.
func (c *Coordinator) ActiveRuns() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, 0, len(c.runs))
	for runID := range c.runs {
		out = append(out, runID)
	}
	slices.Sort(out)
	return out
}

// ShardsForRun returns the per-shard breakdown of a run: which shard ran where,
// how much it generated, and how slow it was.
//
// This is what the merged run cannot tell you. The merge unions every shard's
// samples to compute true percentiles for the run, which is correct and also
// erases the answer to "which pod dragged it".
func (c *Coordinator) ShardsForRun(runID string) ([]domfleet.ShardRecord, error) {
	if c.shards == nil {
		return nil, domfleet.ErrRunNotDistributed
	}
	recs, err := c.shards.ShardsForRun(runID)
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, domfleet.ErrRunNotDistributed
	}
	return recs, nil
}

// DeleteShardsForRun drops a run's shard records, called when the run itself is
// deleted.
func (c *Coordinator) DeleteShardsForRun(runID string) error {
	if c.shards == nil {
		return nil
	}
	return c.shards.DeleteShards(runID)
}

// Registry exposes the worker registry for the fleet API and /app-info.
func (c *Coordinator) Registry() *WorkerRegistry { return c.registry }

// HeartbeatInterval is the cadence workers are told to poll at.
func (c *Coordinator) HeartbeatInterval() time.Duration { return c.heartbeat }

// MasterTimeout is how long workers keep going without hearing from the master.
func (c *Coordinator) MasterTimeout() time.Duration { return c.timeout }
