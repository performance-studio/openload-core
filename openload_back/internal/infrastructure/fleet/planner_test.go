package fleet

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

func makeWorkers(n int) []domfleet.Worker {
	out := make([]domfleet.Worker, n)
	for i := range out {
		out[i] = domfleet.Worker{ID: string(rune('a' + i)), Status: domfleet.WorkerIdle}
	}
	return out
}

func TestPlanShards_LoneMasterRunsWholePlan(t *testing.T) {
	// No workers and a healthy master is not a degraded state — it is the
	// single-process behaviour that predates the fleet.
	got, err := PlanShards(domexec.Plan{LoadValue: 1000}, nil, 0, 0.5, 0.1, 0.95)

	require.NoError(t, err)
	assert.Equal(t, 1, got.ShardCount)
	assert.True(t, got.MasterRuns())
	assert.Empty(t, got.Workers)
}

func TestPlanShards_NoWorkersAndPressuredMasterIsAnError(t *testing.T) {
	_, err := PlanShards(domexec.Plan{LoadValue: 1000}, nil, 0, 0.5, 0.99, 0.95)

	assert.ErrorIs(t, err, domfleet.ErrNoCapacity)
}

func TestPlanShards_MasterJoinsWhenItsShareFits(t *testing.T) {
	// 1 master + 3 workers = 4 shards, master takes 1/4 = 0.25 <= 0.5.
	got, err := PlanShards(domexec.Plan{LoadValue: 1000}, makeWorkers(3), 3, 0.5, 0.1, 0.95)

	require.NoError(t, err)
	assert.True(t, got.MasterRuns())
	assert.Equal(t, 4, got.ShardCount)
	assert.Len(t, got.Workers, 3)
}

func TestPlanShards_MasterStepsAsideWhenItWouldExceedItsShare(t *testing.T) {
	// 1 master + 1 worker would put half the load on the master. At share=0.4
	// that is too much, so the master coordinates only.
	got, err := PlanShards(domexec.Plan{LoadValue: 1000}, makeWorkers(1), 1, 0.4, 0.1, 0.95)

	require.NoError(t, err)
	assert.False(t, got.MasterRuns())
	assert.Equal(t, 1, got.ShardCount)
	assert.Len(t, got.Workers, 1)
}

func TestPlanShards_MasterStepsAsideUnderPressure(t *testing.T) {
	got, err := PlanShards(domexec.Plan{LoadValue: 1000}, makeWorkers(4), 4, 0.5, 0.96, 0.95)

	require.NoError(t, err)
	assert.False(t, got.MasterRuns(), "a saturated master must keep serving the API")
	assert.Equal(t, 4, got.ShardCount)
}

func TestPlanShards_ZeroShareKeepsMasterOut(t *testing.T) {
	got, err := PlanShards(domexec.Plan{LoadValue: 1000}, makeWorkers(2), 2, 0, 0.1, 0.95)

	require.NoError(t, err)
	assert.False(t, got.MasterRuns())
	assert.Equal(t, 2, got.ShardCount)
}

func TestPlanShards_NeverCreatesEmptyShards(t *testing.T) {
	// 8 workers but only 3 units of load: 5 shards would report as dead pods.
	got, err := PlanShards(domexec.Plan{LoadValue: 3}, makeWorkers(8), 8, 0.5, 0.1, 0.95)

	require.NoError(t, err)
	assert.Equal(t, 3, got.ShardCount)
	assert.LessOrEqual(t, len(got.Workers), 3)
}

func TestPlanShards_TinySubRunDoesNotCollapseTheFleet(t *testing.T) {
	// A composite whose biggest arm is 24 500 VUs must spread across the whole
	// fleet even though it also contains a 2-VU arm. Bounding by the SMALLEST
	// arm put the entire run on one pod — observed on the first real dispatch.
	plan := domexec.Plan{
		Kind:    domexec.KindComposite,
		SubRuns: []domexec.SubRun{{LoadValue: 24500}, {LoadValue: 2}},
	}

	got, err := PlanShards(plan, makeWorkers(8), 8, 0.5, 0.1, 0.95)

	require.NoError(t, err)
	assert.Equal(t, 9, got.ShardCount, "master + 8 workers, not capped by the 2-VU arm")
}

func TestPlanShards_ShardCountMatchesDispatchedShards(t *testing.T) {
	// If ShardCount exceeded the shards actually dispatched, ApplyShard would
	// divide the load by more shards than exist and the run would silently
	// generate less than requested.
	for _, workerCount := range []int{0, 1, 2, 3, 7} {
		for _, load := range []int{1, 2, 5, 1000} {
			plan := domexec.Plan{LoadValue: load}
			got, err := PlanShards(plan, makeWorkers(workerCount), workerCount, 0.5, 0.1, 0.95)
			if err != nil {
				continue
			}
			dispatched := len(got.Workers)
			if got.MasterRuns() {
				dispatched++
			}
			assert.Equalf(t, dispatched, got.ShardCount,
				"workers=%d load=%d", workerCount, load)
		}
	}
}

func TestPlanShards_SharesSumToRequestedLoad(t *testing.T) {
	// End-to-end property: whatever the planner decides, applying it to every
	// shard must reproduce the requested load exactly.
	plan := domexec.Plan{LoadValue: 24500, MaxConcurrency: 800}
	got, err := PlanShards(plan, makeWorkers(5), 5, 0.5, 0.1, 0.95)
	require.NoError(t, err)

	totalLoad, totalConc := 0, 0
	for i := 0; i < got.ShardCount; i++ {
		sharded := domexec.ApplyShard(plan, domexec.Shard{Index: i, Count: got.ShardCount})
		totalLoad += sharded.LoadValue
		totalConc += sharded.MaxConcurrency
	}

	assert.Equal(t, 24500, totalLoad)
	assert.Equal(t, 800, totalConc)
}

func TestShardIndexFor_WorkerShardsFollowMaster(t *testing.T) {
	withMaster := ShardPlan{MasterShardIndex: 0, ShardCount: 3}
	assert.Equal(t, 1, withMaster.ShardIndexFor(0))
	assert.Equal(t, 2, withMaster.ShardIndexFor(1))

	workersOnly := ShardPlan{MasterShardIndex: -1, ShardCount: 2}
	assert.Equal(t, 0, workersOnly.ShardIndexFor(0))
	assert.Equal(t, 1, workersOnly.ShardIndexFor(1))
}
