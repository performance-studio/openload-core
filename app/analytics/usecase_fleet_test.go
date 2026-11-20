package analytics

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	infraexec "openload-backend/adapters/execution"
	infrafleet "openload-backend/adapters/fleet"
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"
	domfleet "openload-backend/core/fleet"
)

// noopDispatcher accepts every push; nothing is really dispatched in this test.
type noopDispatcher struct{}

func (noopDispatcher) StartShard(_ context.Context, _ domfleet.Worker, _ domfleet.ShardAssignment) error {
	return nil
}

func (noopDispatcher) CancelShard(_ context.Context, _ domfleet.Worker, _ string) error {
	return nil
}

type fixedPressure float64

func (p fixedPressure) Pressure() float64 { return float64(p) }

// A distributed composite run must report the per-sub-run live breakdown just
// like an in-process one: the merged snapshot has to carry SubRunSnapshots and
// GetRunProgress has to map them into SubRunProgress. Regression test for the
// gap where MergeSnapshots dropped the field and the distributed branch never
// built the items.
func TestGetRunProgress_DistributedComposite_ReportsSubRunProgress(t *testing.T) {
	reg := infrafleet.NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "a", Address: "http://worker"})
	coord := infrafleet.NewCoordinator(reg, noopDispatcher{}, fixedPressure(0.1), infrafleet.CoordinatorConfig{
		LoadShare:       0.5,
		PressureCeiling: 0.95,
		MasterTimeout:   30 * time.Second,
		Heartbeat:       2 * time.Second,
	})

	// The distributed branch of GetRunProgress answers from the coordinator
	// alone, so the repositories are never touched and can be nil.
	uc := New(nil, nil, infraexec.NewRegistry(), infraexec.NewRunContextManager(),
		infraexec.NewProgressRegistry(), nil, nil).WithCoordinator(coord)

	_, handle, err := coord.Distribute(context.Background(),
		domexec.Plan{RunID: "dist-run", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.NotNil(t, handle)
	require.True(t, handle.MasterRuns())
	defer handle.Release()

	handle.RecordMasterSnapshot(domexec.RunSnapshot{
		ElapsedSec: 5, DurationSec: 60, TotalRequests: 10,
		SubRunSnapshots: []domexec.SubRunSnapshot{{
			Name: "history", ElapsedSec: 5, DurationSec: 60,
			TotalRequests: 10, TotalFailures: 1,
		}},
	})

	snapJSON, err := json.Marshal(domexec.RunSnapshot{
		ElapsedSec: 4, DurationSec: 60, TotalRequests: 5,
		SubRunSnapshots: []domexec.SubRunSnapshot{{
			Name: "history", ElapsedSec: 4, DurationSec: 60,
			TotalRequests: 5, TotalFailures: 0,
		}},
	})
	require.NoError(t, err)
	require.NoError(t, coord.SubmitDigest(domfleet.Digest{
		RunID: "dist-run", ShardIndex: 1, Requests: 5, Failures: 0, SnapshotJSON: snapJSON,
	}))

	resp, err := uc.GetRunProgress("dist-run")
	require.NoError(t, err)
	require.Len(t, resp.SubRunProgress, 1)
	sub := resp.SubRunProgress[0]
	assert.Equal(t, "history", sub.Name)
	assert.Equal(t, 15, sub.TotalRequests, "per-sub-run counts merge across shards")
	assert.Equal(t, 1, sub.TotalFailures)
	assert.Equal(t, 15, resp.TotalRequests, "the merged run totals are unaffected")
}

// lateWorkerDispatcher plays a worker that finishes its shard on schedule and
// reports a little after the nominal end, as a real worker does: its runner
// starts the clock after setup, and the result then crosses the network.
type lateWorkerDispatcher struct {
	coord       *infrafleet.Coordinator
	reportAfter time.Duration

	mu          sync.Mutex
	assignments []domfleet.ShardAssignment
}

func (d *lateWorkerDispatcher) StartShard(_ context.Context, worker domfleet.Worker, a domfleet.ShardAssignment) error {
	d.mu.Lock()
	d.assignments = append(d.assignments, a)
	d.mu.Unlock()

	go func() {
		time.Sleep(d.reportAfter)
		resultJSON, _ := json.Marshal(domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{
				Method: "GET", Path: "/x", Requests: 5, ResponseTimesMS: []float64{1, 2, 3, 4, 5},
			}},
		})
		_ = d.coord.SubmitResult(domfleet.ShardResult{
			WorkerID: worker.ID, RunID: a.RunID, ShardIndex: a.ShardIndex,
			Status: domfleet.ShardCompleted, ResultJSON: resultJSON,
		})
	}()
	return nil
}

func (d *lateWorkerDispatcher) CancelShard(_ context.Context, _ domfleet.Worker, _ string) error {
	return nil
}

// A distributed run whose shards all finish normally must complete, even though
// the worker's result arrives after the nominal duration. Regression test for
// the run context expiring exactly at the nominal duration: the master stopped
// waiting before the worker could report, and the worker received a deadline
// that ended before its own schedule did, so a clean run was recorded FAILED.
func TestExecuteRun_DistributedRunCompletesWhenWorkerReportsAfterNominalEnd(t *testing.T) {
	const durationSec = 1

	reg := infrafleet.NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "http://worker"})
	dispatcher := &lateWorkerDispatcher{reportAfter: durationSec*time.Second + 300*time.Millisecond}
	coord := infrafleet.NewCoordinator(reg, dispatcher, fixedPressure(0.1), infrafleet.CoordinatorConfig{
		LoadShare:       0.5,
		PressureCeiling: 0.95,
		MasterTimeout:   30 * time.Second,
		Heartbeat:       2 * time.Second,
	})
	dispatcher.coord = coord

	// The master's own shard behaves like the HTTP runner: a little setup, then
	// the full requested duration, regardless of how much context is left.
	runners := infraexec.NewRegistry()
	runners.Register("http", stubRunnerFunc(func(_ context.Context, plan domexec.Plan) (domexec.Result, error) {
		time.Sleep(50*time.Millisecond + time.Duration(plan.DurationSeconds)*time.Second)
		return domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{
				Method: "GET", Path: "/x", Requests: 5, ResponseTimesMS: []float64{1, 2, 3, 4, 5},
			}},
		}, nil
	}))

	uc := New(&analyticsRepoStub{}, &timeSeriesRepoStub{}, runners, infraexec.NewRunContextManager(),
		infraexec.NewProgressRegistry(), nil, domanalytics.NoopArchiver{}).WithCoordinator(coord)

	run := &domanalytics.Run{RunID: "dist-late-worker", Status: domanalytics.RunStatusQueued}
	uc.executeRun(run, CreateRunRequest{
		Kind:      "http",
		LoadShape: LoadShapeRequest{LoadValue: 10, DurationSeconds: durationSec},
		Routes:    []RouteDefinitionRequest{{Method: "GET", Path: "/x", Weight: 1}},
	})

	dispatcher.mu.Lock()
	assignments := append([]domfleet.ShardAssignment(nil), dispatcher.assignments...)
	dispatcher.mu.Unlock()
	require.Len(t, assignments, 1, "the run must be split across the master and one worker")
	assert.Greater(t, assignments[0].DeadlineSec, durationSec,
		"a worker deadline equal to the duration aborts a shard that finishes on schedule")
	assert.Equal(t, domanalytics.RunStatusCompleted, run.Status)
	assert.Equal(t, 10, run.TotalRequests, "both shards' requests are merged")
}
