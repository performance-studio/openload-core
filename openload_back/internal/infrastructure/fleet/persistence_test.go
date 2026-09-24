package fleet

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

// fakeShards is an in-memory ShardRepository keyed the same way the real table
// is, so the upsert-on-retry behaviour is exercised rather than assumed.
type fakeShards struct {
	mu      sync.Mutex
	records map[string]domfleet.ShardRecord // "runID/shardIndex"
	failAll error
}

func newFakeShards() *fakeShards {
	return &fakeShards{records: map[string]domfleet.ShardRecord{}}
}

func key(runID string, idx int) string { return runID + "/" + string(rune('0'+idx)) }

func (f *fakeShards) RecordShard(rec domfleet.ShardRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAll != nil {
		return f.failAll
	}
	f.records[key(rec.RunID, rec.ShardIndex)] = rec
	return nil
}

func (f *fakeShards) MarkShardStatus(runID string, shardIndex int, status string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.records[key(runID, shardIndex)]
	if !ok {
		return nil
	}
	rec.Status = status
	f.records[key(runID, shardIndex)] = rec
	return nil
}

func (f *fakeShards) RecordShardOutcome(runID string, shardIndex int, out domfleet.ShardOutcome) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.records[key(runID, shardIndex)]
	if !ok {
		return nil
	}
	rec.Status = out.Status
	rec.Requests = out.Requests
	rec.Failures = out.Failures
	rec.P50MS, rec.P95MS, rec.P99MS = out.P50MS, out.P95MS, out.P99MS
	rec.Error = out.Error
	f.records[key(runID, shardIndex)] = rec
	return nil
}

func (f *fakeShards) UnfinishedRunIDs(now time.Time) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[string]bool{}
	var out []string
	for _, rec := range f.records {
		if rec.Status == domfleet.ShardRunning && rec.DeadlineAt.Before(now) && !seen[rec.RunID] {
			seen[rec.RunID] = true
			out = append(out, rec.RunID)
		}
	}
	return out, nil
}

func (f *fakeShards) DeleteShards(runID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, rec := range f.records {
		if rec.RunID == runID {
			delete(f.records, k)
		}
	}
	return nil
}

func (f *fakeShards) ShardsForRun(runID string) ([]domfleet.ShardRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domfleet.ShardRecord
	for _, rec := range f.records {
		if rec.RunID == runID {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (f *fakeShards) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.records)
}

func newCoordinatorWithShards(t *testing.T, workers int, shards domfleet.ShardRepository) *Coordinator {
	t.Helper()
	reg := NewWorkerRegistry(30 * time.Second)
	for i := 0; i < workers; i++ {
		reg.Register(domfleet.RegisterRequest{WorkerID: string(rune('a' + i)), Address: "http://w"})
	}
	return NewCoordinator(reg, &fakeDispatcher{}, fixedPressure(0.1), CoordinatorConfig{
		LoadShare: 0.5, PressureCeiling: 0.95,
		MasterTimeout: 30 * time.Second, Heartbeat: time.Second,
		Shards: shards,
	})
}

func TestDistribute_PersistsEveryDispatchedShard(t *testing.T) {
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 2, shards)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.NotNil(t, handle)

	recs, err := shards.ShardsForRun("run-1")
	require.NoError(t, err)
	assert.Len(t, recs, 2, "one record per worker shard")
	for _, rec := range recs {
		assert.Equal(t, domfleet.ShardRunning, rec.Status)
		assert.False(t, rec.DeadlineAt.IsZero())
		assert.True(t, rec.DeadlineAt.After(rec.DispatchedAt))
	}
}

func TestSubmitResult_MarksTheShardRecordTerminal(t *testing.T) {
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 1, shards)

	_, _, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)

	require.NoError(t, c.SubmitResult(domfleet.ShardResult{
		WorkerID: "a", RunID: "run-1", ShardIndex: 1, Status: domfleet.ShardCompleted,
	}))

	recs, _ := shards.ShardsForRun("run-1")
	require.Len(t, recs, 1)
	assert.Equal(t, domfleet.ShardCompleted, recs[0].Status)
}

func TestForget_KeepsRecordsButClosesOutUnreportedShards(t *testing.T) {
	// Records are NOT deleted on completion — they double as the run's
	// per-shard analytics and outlive its execution. But a shard still marked
	// running never reported, and leaving it that way would make the boot
	// reaper mistake this finished run for an abandoned one.
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 2, shards)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.Equal(t, 2, shards.count())

	handle.Release()

	assert.Equal(t, 2, shards.count(), "kept as analytics")
	recs, err := shards.ShardsForRun("run-1")
	require.NoError(t, err)
	for _, rec := range recs {
		assert.Equal(t, domfleet.ShardFailed, rec.Status,
			"a shard that never reported is not left as running")
	}

	// The closed-out run must not look reapable to a future boot.
	orphans, err := shards.UnfinishedRunIDs(time.Now().Add(24 * time.Hour))
	require.NoError(t, err)
	assert.Empty(t, orphans)
}

func TestForget_LeavesReportedShardOutcomesIntact(t *testing.T) {
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 1, shards)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)

	// 95 fast samples and 5 slow: enough for p99 to land in the slow tail under
	// the ceiling-rank convention infraexec.Percentile uses. With a handful of
	// samples p99 cannot differ from p50 at all, so a smaller fixture would
	// assert nothing.
	times := make([]float64, 95)
	for i := range times {
		times[i] = 10
	}
	for i := 0; i < 5; i++ {
		times = append(times, 900)
	}

	require.NoError(t, c.SubmitResult(domfleet.ShardResult{
		WorkerID: "a", RunID: "run-1", ShardIndex: 1, Status: domfleet.ShardCompleted,
		ResultJSON: mustJSON(t, domexec.Result{
			Routes: []domexec.RouteResult{{
				Method: "GET", Path: "/x", Requests: 40, Failures: 2,
				ResponseTimesMS: times,
			}},
		}),
	}))
	handle.Release()

	recs, err := shards.ShardsForRun("run-1")
	require.NoError(t, err)
	require.Len(t, recs, 1)
	assert.Equal(t, domfleet.ShardCompleted, recs[0].Status, "not overwritten by close-out")
	assert.Equal(t, 40, recs[0].Requests)
	assert.Equal(t, 2, recs[0].Failures)
	assert.Equal(t, 10.0, recs[0].P50MS)
	assert.Equal(t, 900.0, recs[0].P99MS, "the slow tail is what makes a pod findable")
}

func TestRecordOutcome_SummarisesAcrossRoutes(t *testing.T) {
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 1, shards)

	_, _, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)

	require.NoError(t, c.SubmitResult(domfleet.ShardResult{
		WorkerID: "a", RunID: "run-1", ShardIndex: 1, Status: domfleet.ShardCompleted,
		ResultJSON: mustJSON(t, domexec.Result{
			Routes: []domexec.RouteResult{
				{Method: "GET", Path: "/a", Requests: 10, Failures: 1, ResponseTimesMS: []float64{5}},
				{Method: "GET", Path: "/b", Requests: 20, Failures: 3, ResponseTimesMS: []float64{15}},
			},
		}),
	}))

	recs, _ := shards.ShardsForRun("run-1")
	require.Len(t, recs, 1)
	assert.Equal(t, 30, recs[0].Requests)
	assert.Equal(t, 4, recs[0].Failures)
}

func TestRecordOutcome_PrefersMessageLatencyForWebSocket(t *testing.T) {
	// For WebSocket the message times are the real application latency;
	// response times are mostly handshakes and would misreport the shard.
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 1, shards)
	_, _, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)

	require.NoError(t, c.SubmitResult(domfleet.ShardResult{
		WorkerID: "a", RunID: "run-1", ShardIndex: 1, Status: domfleet.ShardCompleted,
		ResultJSON: mustJSON(t, domexec.Result{
			Routes: []domexec.RouteResult{{
				Method: "GET", Path: "/ws", Requests: 3,
				ResponseTimesMS: []float64{1000, 1000, 1000},
				MessageTimesMS:  []float64{7, 7, 7},
			}},
		}),
	}))

	recs, _ := shards.ShardsForRun("run-1")
	require.Len(t, recs, 1)
	assert.Equal(t, 7.0, recs[0].P50MS)
}

func TestRecordMasterResult_RecordsTheMastersOwnShard(t *testing.T) {
	// Otherwise the per-shard view shows a gap where shard 0 should be.
	shards := newFakeShards()
	c := newCoordinatorWithShards(t, 2, shards)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.True(t, handle.MasterRuns())

	handle.RecordMasterResult(domfleet.ShardCompleted, domexec.Result{
		Routes: []domexec.RouteResult{{Method: "GET", Path: "/x", Requests: 33}},
	})

	recs, err := shards.ShardsForRun("run-1")
	require.NoError(t, err)
	assert.Len(t, recs, 3, "master shard plus two worker shards")

	var master *domfleet.ShardRecord
	for i := range recs {
		if recs[i].IsMaster() {
			master = &recs[i]
		}
	}
	require.NotNil(t, master, "the master's shard must be recorded")
	assert.Equal(t, 33, master.Requests)
}

func TestReapOrphanedRuns_OnlyReapsPastDeadline(t *testing.T) {
	// A run still inside its deadline may legitimately be in flight; reaping it
	// would kill a healthy run that merely outlived a master restart.
	shards := newFakeShards()
	now := time.Now()
	require.NoError(t, shards.RecordShard(domfleet.ShardRecord{
		RunID: "expired", ShardIndex: 0, Status: domfleet.ShardRunning,
		DispatchedAt: now.Add(-2 * time.Hour), DeadlineAt: now.Add(-time.Hour),
	}))
	require.NoError(t, shards.RecordShard(domfleet.ShardRecord{
		RunID: "in-flight", ShardIndex: 0, Status: domfleet.ShardRunning,
		DispatchedAt: now, DeadlineAt: now.Add(time.Hour),
	}))

	c := newCoordinatorWithShards(t, 0, shards)

	var reaped []string
	c.ReapOrphanedRuns(func(runID string) error {
		reaped = append(reaped, runID)
		return nil
	})

	assert.Equal(t, []string{"expired"}, reaped)
}

func TestReapOrphanedRuns_IgnoresFinishedShards(t *testing.T) {
	shards := newFakeShards()
	now := time.Now()
	require.NoError(t, shards.RecordShard(domfleet.ShardRecord{
		RunID: "done", ShardIndex: 0, Status: domfleet.ShardCompleted,
		DeadlineAt: now.Add(-time.Hour),
	}))

	c := newCoordinatorWithShards(t, 0, shards)

	var reaped []string
	c.ReapOrphanedRuns(func(runID string) error {
		reaped = append(reaped, runID)
		return nil
	})

	assert.Empty(t, reaped)
}

func TestReapOrphanedRuns_ClearsRecordsAfterSuccess(t *testing.T) {
	shards := newFakeShards()
	now := time.Now()
	require.NoError(t, shards.RecordShard(domfleet.ShardRecord{
		RunID: "expired", ShardIndex: 0, Status: domfleet.ShardRunning,
		DeadlineAt: now.Add(-time.Hour),
	}))
	c := newCoordinatorWithShards(t, 0, shards)

	c.ReapOrphanedRuns(func(string) error { return nil })

	assert.Zero(t, shards.count())
}

func TestReapOrphanedRuns_KeepsRecordsWhenCleanupFails(t *testing.T) {
	// A failed cleanup must stay reapable on the next boot rather than being
	// forgotten with the run still stuck at RUNNING.
	shards := newFakeShards()
	now := time.Now()
	require.NoError(t, shards.RecordShard(domfleet.ShardRecord{
		RunID: "expired", ShardIndex: 0, Status: domfleet.ShardRunning,
		DeadlineAt: now.Add(-time.Hour),
	}))
	c := newCoordinatorWithShards(t, 0, shards)

	c.ReapOrphanedRuns(func(string) error { return assert.AnError })

	assert.Equal(t, 1, shards.count())
}

func TestCoordinator_WorksWithoutAShardRepository(t *testing.T) {
	// Persistence is optional: a fleet with no repo stays fully in-memory.
	c, _ := newTestCoordinator(t, 2, 0.1)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)

	require.NoError(t, err)
	require.NotNil(t, handle)
	assert.NotPanics(t, func() {
		handle.Release()
		c.ReapOrphanedRuns(func(string) error { return nil })
	})
}

func TestDistribute_SurvivesShardPersistenceFailure(t *testing.T) {
	// Losing the record costs reapability; aborting the dispatch would cost the
	// run. The cheaper failure has to win.
	shards := newFakeShards()
	shards.failAll = assert.AnError
	c := newCoordinatorWithShards(t, 2, shards)

	_, handle, err := c.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", LoadValue: 100}, 600)

	require.NoError(t, err)
	require.NotNil(t, handle)
	assert.Equal(t, 3, handle.ShardCount())
}
