package fleet

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

// --- concurrent runs ---------------------------------------------------------

func TestPlanShards_BusyFleetIsRefusedNotRunOnTheMaster(t *testing.T) {
	// The dangerous case: a second run starts while the fleet is committed.
	// Falling back to a lone-master run would put 100% of its load on a pod
	// sized for a quarter of it — and silently break the share cap.
	_, err := PlanShards(domexec.Plan{LoadValue: 1000}, nil, 3, 0.5, 0.1, 0.95)

	assert.ErrorIs(t, err, domfleet.ErrNoCapacity)
}

func TestPlanShards_NoWorkersRegisteredStillRunsOnTheMaster(t *testing.T) {
	// Same "no workers available" symptom, opposite meaning: nobody ever
	// registered, so this is a lone-master deployment and a full in-process run
	// is exactly right.
	got, err := PlanShards(domexec.Plan{LoadValue: 1000}, nil, 0, 0.5, 0.1, 0.95)

	require.NoError(t, err)
	assert.True(t, got.MasterRuns())
	assert.Equal(t, 1, got.ShardCount)
}

func TestDistribute_SecondConcurrentRunIsRefused(t *testing.T) {
	c, _ := newTestCoordinator(t, 2, 0.1)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 1000}, 60)
	require.NoError(t, err)
	require.NotNil(t, handle)

	_, _, err = c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-2", LoadValue: 1000}, 60)

	assert.ErrorIs(t, err, domfleet.ErrNoCapacity,
		"a second run must not quietly land entirely on the master")
}

func TestDistribute_FleetIsReusableAfterTheFirstRunReleases(t *testing.T) {
	c, _ := newTestCoordinator(t, 2, 0.1)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 1000}, 60)
	require.NoError(t, err)
	handle.Release()

	_, handle2, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-2", LoadValue: 1000}, 60)

	require.NoError(t, err)
	require.NotNil(t, handle2)
	assert.Equal(t, 3, handle2.ShardCount())
}

// --- claim race --------------------------------------------------------------

func TestTryClaim_OnlyOneCallerWinsAWorker(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})

	const racers = 20
	var wins int64
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if reg.TryClaim("w1", "run", n) {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	assert.EqualValues(t, 1, wins, "exactly one shard per worker, always")
}

func TestTryClaim_RejectsBusyAndStaleWorkers(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "busy"})
	reg.Assign("busy", "other-run", 0)
	assert.False(t, reg.TryClaim("busy", "run", 1))

	reg.Register(domfleet.RegisterRequest{WorkerID: "stale"})
	base := time.Now()
	reg.now = func() time.Time { return base.Add(time.Hour) }
	assert.False(t, reg.TryClaim("stale", "run", 1))

	assert.False(t, reg.TryClaim("ghost", "run", 1))
}

func TestDistribute_DispatchFailureReturnsTheWorkerToThePool(t *testing.T) {
	// Otherwise a transient dispatch error would leak the worker as
	// permanently busy and shrink the fleet with every failed run.
	c, dispatch := newTestCoordinator(t, 2, 0.1)
	dispatch.failWith = assert.AnError

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 60)
	require.NoError(t, err)
	require.NotNil(t, handle)

	assert.Len(t, c.Registry().Available(), 2, "both workers back to idle")
}

// --- worker re-registration mid-shard ---------------------------------------

func TestRegisterWorker_MidShardReRegistrationFailsTheOrphanedShard(t *testing.T) {
	// A restarted pod comes back under the same ID and heartbeats normally, so
	// the stale reaper never fires — without this the run waits for a result
	// nobody owes, right up to its deadline.
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 60)
	require.NoError(t, err)
	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{
		Status: domanalytics.RunStatusCompleted,
	})

	c.RegisterWorker(domfleet.RegisterRequest{WorkerID: "a", Address: "http://new-ip"})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Empty(t, missing, "the orphaned shard was resolved, not left outstanding")
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
}

func TestRegistry_ReRegistrationReportsTheAbandonedRun(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	reg.Assign("w1", "run-7", 3)

	_, orphan := reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})

	assert.Equal(t, "run-7", orphan.RunID)
	assert.Equal(t, 3, orphan.ShardIndex)

	worker, _ := reg.Get("w1")
	assert.Equal(t, domfleet.WorkerIdle, worker.Status)
	assert.Empty(t, worker.RunID)
}

func TestRegistry_FirstRegistrationHasNoOrphan(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)

	_, orphan := reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})

	assert.Empty(t, orphan.RunID)
}

func TestRegisterWorker_UnknownRunIsIgnored(t *testing.T) {
	// A worker rejoining after its run already finished must not panic or
	// resurrect state.
	c, _ := newTestCoordinator(t, 1, 0.1)
	c.Registry().Assign("a", "long-gone-run", 1)

	assert.NotPanics(t, func() {
		c.RegisterWorker(domfleet.RegisterRequest{WorkerID: "a", Address: "http://x"})
	})
}

// --- duplicate and late reports ----------------------------------------------

func TestSubmitResult_DuplicateDeliveryIsIdempotent(t *testing.T) {
	// The worker retries the final result, so the master can legitimately see
	// it twice. Counting it twice would double the run's totals.
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 60)
	require.NoError(t, err)
	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		Routes: []domexec.RouteResult{{Method: "GET", Path: "/x", Requests: 50}},
	})

	payload := domfleet.ShardResult{
		WorkerID: "a", RunID: "run-1", ShardIndex: 1, Status: domfleet.ShardCompleted,
		ResultJSON: mustJSON(t, domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{Method: "GET", Path: "/x", Requests: 50}},
		}),
	}
	require.NoError(t, c.SubmitResult(payload))
	require.NoError(t, c.SubmitResult(payload))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	merged, _, err := handle.Wait(ctx)

	require.NoError(t, err)
	require.Len(t, merged.Routes, 1)
	assert.Equal(t, 100, merged.Routes[0].Requests, "not 150")
}

func TestSubmitDigest_AfterRunForgottenIsRejectedNotPanicking(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 60)
	require.NoError(t, err)
	handle.Release()

	err = c.SubmitDigest(domfleet.Digest{RunID: "run-1", ShardIndex: 1, Requests: 5})

	assert.ErrorIs(t, err, domfleet.ErrShardUnknown)
}

func TestForget_IsSafeToCallTwice(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)
	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 60)
	require.NoError(t, err)

	assert.NotPanics(t, func() {
		handle.Release()
		handle.Release()
	})
}

// --- worker-side refusal -----------------------------------------------------

func TestAgent_RefusesASecondDifferentShard(t *testing.T) {
	// One shard per worker is the invariant the whole port budget rests on.
	agent := NewAgent(nil, stubRegistry{&recordingRunner{block: make(chan struct{})}},
		stubSnapshots{}, nil,
		AgentConfig{WorkerID: "a", Heartbeat: time.Second, Timeout: time.Minute})

	first := domfleet.ShardAssignment{
		RunID: "run-1", ShardIndex: 0, DeadlineSec: 60,
		PlanJSON: mustJSON(t, domexec.Plan{Kind: domexec.KindHTTP, LoadValue: 10}),
	}
	require.True(t, agent.AcceptAssignment(first))

	second := domfleet.ShardAssignment{
		RunID: "run-2", ShardIndex: 0, DeadlineSec: 60,
		PlanJSON: mustJSON(t, domexec.Plan{Kind: domexec.KindHTTP, LoadValue: 10}),
	}
	assert.False(t, agent.AcceptAssignment(second), "a different run must be refused")

	// A repeat of the SAME assignment is a benign retry, not a conflict.
	assert.True(t, agent.AcceptAssignment(first))
}

func TestForget_ClearsQueuedCancellations(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)
	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 60)
	require.NoError(t, err)
	require.NotNil(t, handle)

	c.Cancel("run-1")
	assert.Equal(t, "run-1", c.TakeCancel("a"), "the cancel is queued for the assigned worker")

	// Queue a second one and forget the run: nothing may survive to leak onto
	// the worker's next heartbeat.
	c.Cancel("run-1")
	handle.Release()

	assert.Empty(t, c.TakeCancel("a"), "a forgotten run must not leave stale cancellations behind")
}

func TestAgent_RefusesAssignmentsAfterStop(t *testing.T) {
	agent := NewAgent(nil, stubRegistry{&recordingRunner{block: make(chan struct{})}},
		stubSnapshots{}, nil,
		AgentConfig{WorkerID: "a", Heartbeat: time.Second, Timeout: time.Minute})

	agent.Stop()

	assignment := domfleet.ShardAssignment{
		RunID: "run-1", ShardIndex: 0, DeadlineSec: 60,
		PlanJSON: mustJSON(t, domexec.Plan{Kind: domexec.KindHTTP, LoadValue: 10}),
	}
	assert.False(t, agent.AcceptAssignment(assignment),
		"no shard may start once shutdown has begun")
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.Marshal(v)
	require.NoError(t, err)
	return out
}
