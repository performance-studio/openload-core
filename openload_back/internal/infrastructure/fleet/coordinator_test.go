package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

type fakeDispatcher struct {
	mu       sync.Mutex
	sent     []domfleet.ShardAssignment
	cancels  []string
	failWith error
}

func (f *fakeDispatcher) StartShard(_ context.Context, _ domfleet.Worker, a domfleet.ShardAssignment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failWith != nil {
		return f.failWith
	}
	f.sent = append(f.sent, a)
	return nil
}

func (f *fakeDispatcher) CancelShard(_ context.Context, _ domfleet.Worker, runID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancels = append(f.cancels, runID)
	return nil
}

func (f *fakeDispatcher) sentAssignments() []domfleet.ShardAssignment {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domfleet.ShardAssignment(nil), f.sent...)
}

type fixedPressure float64

func (p fixedPressure) Pressure() float64 { return float64(p) }

func newTestCoordinator(t *testing.T, workers int, pressure float64) (*Coordinator, *fakeDispatcher) {
	t.Helper()
	reg := NewWorkerRegistry(30 * time.Second)
	for i := 0; i < workers; i++ {
		reg.Register(domfleet.RegisterRequest{
			WorkerID: string(rune('a' + i)),
			Address:  "http://worker",
		})
	}
	dispatch := &fakeDispatcher{}
	c := NewCoordinator(reg, dispatch, fixedPressure(pressure), CoordinatorConfig{
		LoadShare:       0.5,
		PressureCeiling: 0.95,
		MasterTimeout:   30 * time.Second,
		Heartbeat:       2 * time.Second,
	})
	return c, dispatch
}

func TestDistribute_LoneMasterSkipsTheFleetEntirely(t *testing.T) {
	c, dispatch := newTestCoordinator(t, 0, 0.1)

	plan := domexec.Plan{RunID: "r1", LoadValue: 1000}
	masterPlan, handle, err := c.Distribute(context.Background(), plan, 600)

	require.NoError(t, err)
	assert.Nil(t, handle, "no handle means the caller runs the plan as before")
	assert.Equal(t, 1000, masterPlan.LoadValue, "load is not divided")
	assert.Empty(t, dispatch.sentAssignments())
}

func TestDistribute_SplitsLoadAcrossMasterAndWorkers(t *testing.T) {
	c, dispatch := newTestCoordinator(t, 3, 0.1)

	plan := domexec.Plan{RunID: "r1", LoadValue: 1000}
	masterPlan, handle, err := c.Distribute(context.Background(), plan, 600)

	require.NoError(t, err)
	require.NotNil(t, handle)
	assert.Equal(t, 4, handle.ShardCount())
	assert.True(t, handle.MasterRuns())
	assert.Equal(t, 250, masterPlan.LoadValue)

	sent := dispatch.sentAssignments()
	require.Len(t, sent, 3)

	total := masterPlan.LoadValue
	for _, a := range sent {
		var slice domexec.Plan
		require.NoError(t, json.Unmarshal(a.PlanJSON, &slice))
		total += slice.LoadValue
		assert.Equal(t, 4, a.ShardCount)
	}
	assert.Equal(t, 1000, total, "the fleet must generate exactly the requested load")
}

func TestDistribute_SharesOneStartTimeSoRampsSuperimpose(t *testing.T) {
	c, dispatch := newTestCoordinator(t, 2, 0.1)

	_, _, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)

	sent := dispatch.sentAssignments()
	require.Len(t, sent, 2)
	assert.Equal(t, sent[0].StartedAt, sent[1].StartedAt)
	assert.False(t, sent[0].StartedAt.IsZero())
}

func TestDistribute_HooksRunOnceOnMasterAndVarsReachEveryShard(t *testing.T) {
	// The bug this pins: all shards are dispatched in one pass, so delegating
	// hooks to "shard 0" means shard 0 has not run them at dispatch time and
	// PreHookVars is still empty — shards 1..N would get no variables and every
	// `from: pre_hook` reference in the scenario would fail to resolve.
	//
	// The coordinator therefore runs hooks itself, before dispatch, and strips
	// them from every shard while injecting what it extracted.
	c, dispatch := newTestCoordinator(t, 2, 0.1)

	plan := domexec.Plan{
		RunID:          "r1",
		LoadValue:      100,
		GlobalPreHook:  &domexec.GlobalHook{Kind: domexec.KindHTTP},
		GlobalPostHook: &domexec.GlobalHook{Kind: domexec.KindHTTP},
		PreHookVars:    domexec.PreHookResult{"chat_ids": "abc"},
	}
	masterPlan, _, err := c.Distribute(context.Background(), plan, 600)
	require.NoError(t, err)

	// Not even the master re-runs them: leaving the hook on its own shard would
	// seed a second time underneath shards already generating.
	assert.Nil(t, masterPlan.GlobalPreHook, "master shard must not re-seed either")
	assert.Nil(t, masterPlan.GlobalPostHook)
	assert.Equal(t, domexec.PreHookResult{"chat_ids": "abc"}, masterPlan.PreHookVars)

	sent := dispatch.sentAssignments()
	require.Len(t, sent, 2)
	for _, a := range sent {
		var slice domexec.Plan
		require.NoError(t, json.Unmarshal(a.PlanJSON, &slice))
		assert.Nil(t, slice.GlobalPreHook, "worker shards must not re-seed")
		assert.Nil(t, slice.GlobalPostHook)
		assert.Equal(t, domexec.PreHookResult{"chat_ids": "abc"}, slice.PreHookVars,
			"without these, every from:pre_hook path param resolves to nothing")
	}
}

func TestDistribute_PartitionsArrayVarsAcrossShards(t *testing.T) {
	// Handing every shard the full list of extracted ids would make N pods
	// rotate through the same chat/user ids in lockstep — the per-key load
	// profile grows N-fold while the totals look normal. Each shard must get a
	// disjoint slice, and together they must cover the extracted list exactly.
	c, dispatch := newTestCoordinator(t, 2, 0.1)

	ids := []any{"id-1", "id-2", "id-3", "id-4", "id-5"}
	plan := domexec.Plan{
		RunID:       "r1",
		LoadValue:   100,
		PreHookVars: domexec.PreHookResult{"chat_ids": ids, "token": "shared"},
	}
	masterPlan, handle, err := c.Distribute(context.Background(), plan, 600)
	require.NoError(t, err)
	require.NotNil(t, handle)
	defer handle.Release()

	shares := [][]any{masterPlan.PreHookVars["chat_ids"].([]any)}
	assert.Equal(t, "shared", masterPlan.PreHookVars["token"], "scalars reach every shard")

	sent := dispatch.sentAssignments()
	require.Len(t, sent, 2)
	for _, a := range sent {
		var slice domexec.Plan
		require.NoError(t, json.Unmarshal(a.PlanJSON, &slice))
		assert.Equal(t, "shared", slice.PreHookVars["token"])
		shares = append(shares, slice.PreHookVars["chat_ids"].([]any))
	}

	require.Len(t, shares, 3, "master + two workers")
	seen := map[any]bool{}
	for _, share := range shares {
		require.NotEmpty(t, share, "5 ids across 3 shards leaves none without work")
		for _, id := range share {
			assert.False(t, seen[id], "%v handed to two shards", id)
			seen[id] = true
		}
	}
	assert.Len(t, seen, len(ids), "the slices cover the extracted ids exactly")
}

func TestDistribute_AbortOnFailurePreHookStopsTheRun(t *testing.T) {
	// A pre-hook that seeds the fixtures is load-bearing: dispatching shards
	// after it failed would measure a run against data that does not exist.
	c, dispatch := newTestCoordinator(t, 2, 0.1)

	plan := domexec.Plan{
		RunID:     "r1",
		LoadValue: 100,
		GlobalPreHook: &domexec.GlobalHook{
			Kind:           domexec.KindHTTP,
			TargetURL:      "http://127.0.0.1:1", // nothing listening
			TimeoutSeconds: 1,
			AbortOnFailure: true,
			Routes:         []domexec.RouteDefinition{{Method: "POST", Path: "/seed"}},
		},
	}

	_, _, err := c.Distribute(context.Background(), plan, 600)

	require.Error(t, err)
	assert.Empty(t, dispatch.sentAssignments(), "nothing dispatched against missing fixtures")
}

func TestDistribute_UnreachableWorkerFailsItsShardImmediately(t *testing.T) {
	// Better a run that reports failed than one that hangs to its deadline and
	// then reports numbers from a fraction of the requested load.
	c, dispatch := newTestCoordinator(t, 2, 0.1)
	dispatch.failWith = errors.New("connection refused")

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.NotNil(t, handle)

	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{
		Status: domanalytics.RunStatusCompleted,
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Empty(t, missing)
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
}

func TestWait_MergesEveryShardResult(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.NotNil(t, handle)

	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		Routes: []domexec.RouteResult{{Method: "GET", Path: "/x", Requests: 60}},
	})
	resultJSON, err := json.Marshal(domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		Routes: []domexec.RouteResult{{Method: "GET", Path: "/x", Requests: 40}},
	})
	require.NoError(t, err)
	require.NoError(t, c.SubmitResult(domfleet.ShardResult{
		WorkerID: "a", RunID: "r1", ShardIndex: 1,
		Status: domfleet.ShardCompleted, ResultJSON: resultJSON,
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Empty(t, missing)
	require.Len(t, merged.Routes, 1)
	assert.Equal(t, 100, merged.Routes[0].Requests)
	assert.Equal(t, domanalytics.RunStatusCompleted, merged.Status)
}

func TestWait_MissingShardMakesTheRunFailButKeepsTheData(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)

	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		Routes: []domexec.RouteResult{{Method: "GET", Path: "/x", Requests: 60}},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Equal(t, []int{1}, missing)
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
	require.Len(t, merged.Routes, 1, "partial data is still stored")
	assert.Equal(t, 60, merged.Routes[0].Requests)
}

func TestSubmitResult_FailedShardMarksRunFailed(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)

	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{Status: domanalytics.RunStatusCompleted})
	require.NoError(t, c.SubmitResult(domfleet.ShardResult{
		WorkerID: "a", RunID: "r1", ShardIndex: 1, Status: domfleet.ShardAborted,
	}))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	merged, _, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
}

func TestSubmitResult_UnknownRunIsRejected(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	err := c.SubmitResult(domfleet.ShardResult{RunID: "ghost", ShardIndex: 0})

	assert.ErrorIs(t, err, domfleet.ErrShardUnknown)
}

func TestSubmitDigest_FeedsMergedLiveProgress(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)

	handle.RecordMasterSnapshot(domexec.RunSnapshot{ElapsedSec: 5, TotalRequests: 30})
	snapJSON, err := json.Marshal(domexec.RunSnapshot{ElapsedSec: 5})
	require.NoError(t, err)
	require.NoError(t, c.SubmitDigest(domfleet.Digest{
		WorkerID: "a", RunID: "r1", ShardIndex: 1,
		ElapsedSec: 5, Requests: 12, Failures: 2, SnapshotJSON: snapJSON,
	}))

	merged, ok := c.SnapshotFor("r1")

	require.True(t, ok)
	assert.Equal(t, 42, merged.TotalRequests)
	assert.Equal(t, 2, merged.TotalFailures)
	assert.Equal(t, 5, merged.ElapsedSec)
	assert.Equal(t, merged, handle.Snapshot())
}

func TestSubmitDigest_UnknownRunIsRejected(t *testing.T) {
	c, _ := newTestCoordinator(t, 1, 0.1)

	err := c.SubmitDigest(domfleet.Digest{RunID: "ghost"})

	assert.ErrorIs(t, err, domfleet.ErrShardUnknown)
}

func TestCancel_QueuesStopForEveryWorkerOnTheRun(t *testing.T) {
	// The master keeps no open channel to workers, so a stop has to ride the
	// next heartbeat.
	c, _ := newTestCoordinator(t, 2, 0.1)

	_, _, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)

	c.Cancel("r1")

	assert.Equal(t, "r1", c.TakeCancel("a"))
	assert.Equal(t, "r1", c.TakeCancel("b"))
	assert.Empty(t, c.TakeCancel("a"), "cancellation is delivered once")
}

func TestReap_LostWorkerUnblocksTheRunItWasHolding(t *testing.T) {
	// Without this the master waits for a result that can never arrive, all the
	// way to the run deadline.
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "a", Address: "http://worker"})
	dispatch := &fakeDispatcher{}
	c := NewCoordinator(reg, dispatch, fixedPressure(0.1), CoordinatorConfig{
		LoadShare: 0.5, PressureCeiling: 0.95,
		MasterTimeout: 30 * time.Second, Heartbeat: 2 * time.Second,
	})

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)
	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{Status: domanalytics.RunStatusCompleted})

	// Jump the clock past the heartbeat timeout, then reap.
	future := time.Now().Add(time.Hour)
	reg.now = func() time.Time { return future }
	c.reap()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Empty(t, missing, "the lost shard was recorded, not left outstanding")
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
}

func TestForget_ReleasesWorkersBackToIdle(t *testing.T) {
	c, _ := newTestCoordinator(t, 2, 0.1)

	_, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)
	require.NoError(t, err)
	assert.Empty(t, c.Registry().Available(), "both workers busy")

	handle.Release()

	assert.Len(t, c.Registry().Available(), 2)
	assert.Empty(t, c.ActiveRuns())
}

func TestDistribute_PressuredMasterCoordinatesOnly(t *testing.T) {
	c, dispatch := newTestCoordinator(t, 2, 0.99)

	masterPlan, handle, err := c.Distribute(context.Background(), domexec.Plan{RunID: "r1", LoadValue: 100}, 600)

	require.NoError(t, err)
	require.NotNil(t, handle)
	assert.False(t, handle.MasterRuns())
	assert.Zero(t, masterPlan.LoadValue, "master generates nothing")
	assert.Len(t, dispatch.sentAssignments(), 2)
}
