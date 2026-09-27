package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitValue_SharesSumToTotal(t *testing.T) {
	// The property that matters: a run asked for N connections must dial
	// exactly N across the fleet, never N-1 or N+shards.
	for _, tc := range []struct{ total, count int }{
		{25000, 4}, {25000, 3}, {7, 4}, {1, 4}, {0, 4}, {100, 1}, {99991, 7},
	} {
		sum := 0
		for i := 0; i < tc.count; i++ {
			sum += SplitValue(tc.total, i, tc.count)
		}
		assert.Equalf(t, tc.total, sum, "total=%d count=%d", tc.total, tc.count)
	}
}

func TestSplitValue_RemainderGoesToLowestShards(t *testing.T) {
	assert.Equal(t, 3, SplitValue(10, 0, 4))
	assert.Equal(t, 3, SplitValue(10, 1, 4))
	assert.Equal(t, 2, SplitValue(10, 2, 4))
	assert.Equal(t, 2, SplitValue(10, 3, 4))
}

func TestSplitValue_SharesDifferByAtMostOne(t *testing.T) {
	const total, count = 25000, 6
	minShare, maxShare := SplitValue(total, 0, count), SplitValue(total, 0, count)
	for i := 1; i < count; i++ {
		v := SplitValue(total, i, count)
		if v < minShare {
			minShare = v
		}
		if v > maxShare {
			maxShare = v
		}
	}
	assert.LessOrEqual(t, maxShare-minShare, 1)
}

func TestSplitValue_OutOfRangeIndexGetsNothing(t *testing.T) {
	assert.Equal(t, 0, SplitValue(100, 4, 4))
	assert.Equal(t, 0, SplitValue(100, -1, 4))
}

func TestApplyShard_UnshardedPlanIsUntouched(t *testing.T) {
	plan := Plan{LoadValue: 1000, MaxConcurrency: 300}

	assert.Equal(t, plan, ApplyShard(plan, Shard{}))
	assert.Equal(t, plan, ApplyShard(plan, Shard{Index: 0, Count: 1}))
}

func TestApplyShard_DividesEveryLoadDimension(t *testing.T) {
	plan := Plan{
		LoadValue:      1000,
		MaxConcurrency: 300,
		WarmupRPS:      50,
		WarmupWorkers:  20,
	}

	got := ApplyShard(plan, Shard{Index: 0, Count: 4})

	assert.Equal(t, 250, got.LoadValue)
	assert.Equal(t, 75, got.MaxConcurrency)
	assert.Equal(t, 13, got.WarmupRPS)
	assert.Equal(t, 5, got.WarmupWorkers)
}

func TestApplyShard_KeepsTimingUndivided(t *testing.T) {
	// Each shard ramps its slice over the FULL window from the shared start, so
	// the shards superimpose into the requested ramp. Dividing the ramp would
	// produce N staggered mini-ramps instead.
	plan := Plan{LoadValue: 1000, RampUpSeconds: 60, DurationSeconds: 600}

	got := ApplyShard(plan, Shard{Index: 2, Count: 4})

	assert.Equal(t, 60, got.RampUpSeconds)
	assert.Equal(t, 600, got.DurationSeconds)
}

func TestApplyShard_DividesSubRunsAndKeepsStartOffsets(t *testing.T) {
	plan := Plan{
		Kind: KindComposite,
		SubRuns: []SubRun{
			{Name: "ws", LoadValue: 24500, StartAfterSeconds: 20},
			{Name: "reads", LoadValue: 268, MaxConcurrency: 804, StartAfterSeconds: 150},
		},
	}

	got := ApplyShard(plan, Shard{Index: 0, Count: 4})

	require.Len(t, got.SubRuns, 2)
	assert.Equal(t, 6125, got.SubRuns[0].LoadValue)
	assert.Equal(t, 20, got.SubRuns[0].StartAfterSeconds)
	assert.Equal(t, 67, got.SubRuns[1].LoadValue)
	assert.Equal(t, 201, got.SubRuns[1].MaxConcurrency)
	assert.Equal(t, 150, got.SubRuns[1].StartAfterSeconds)
}

func TestApplyShard_DoesNotMutateInputPlan(t *testing.T) {
	// The coordinator shards one plan N times; aliasing the SubRuns slice would
	// make each pass divide the already-divided values of the previous one.
	plan := Plan{
		Kind:      KindComposite,
		LoadValue: 1000,
		SubRuns:   []SubRun{{Name: "a", LoadValue: 800}},
	}

	for i := 0; i < 4; i++ {
		_ = ApplyShard(plan, Shard{Index: i, Count: 4})
	}

	assert.Equal(t, 1000, plan.LoadValue)
	assert.Equal(t, 800, plan.SubRuns[0].LoadValue)
}

func TestApplyShard_EverySubRunShareSumsToRequested(t *testing.T) {
	plan := Plan{
		Kind:    KindComposite,
		SubRuns: []SubRun{{Name: "ws", LoadValue: 24500}, {Name: "typing", LoadValue: 7}},
	}

	sums := make([]int, 2)
	for i := 0; i < 4; i++ {
		got := ApplyShard(plan, Shard{Index: i, Count: 4})
		sums[0] += got.SubRuns[0].LoadValue
		sums[1] += got.SubRuns[1].LoadValue
	}

	assert.Equal(t, 24500, sums[0])
	assert.Equal(t, 7, sums[1])
}

func TestApplyShard_RecordsShardIdentity(t *testing.T) {
	got := ApplyShard(Plan{LoadValue: 100}, Shard{Index: 2, Count: 4, WorkerID: "w-7"})

	assert.Equal(t, 2, got.Shard.Index)
	assert.Equal(t, 4, got.Shard.Count)
	assert.Equal(t, "w-7", got.Shard.WorkerID)
	assert.True(t, got.Shard.IsSharded())
}

func TestStripGlobalHooks_DropsHooksButCarriesVars(t *testing.T) {
	plan := Plan{
		GlobalPreHook:  &GlobalHook{Kind: KindHTTP},
		GlobalPostHook: &GlobalHook{Kind: KindHTTP},
	}

	got := StripGlobalHooks(plan, PreHookResult{"chat_ids": []any{"a", "b"}})

	assert.Nil(t, got.GlobalPreHook)
	assert.Nil(t, got.GlobalPostHook)
	assert.Equal(t, PreHookResult{"chat_ids": []any{"a", "b"}}, got.PreHookVars)
	assert.NotNil(t, plan.GlobalPreHook, "input plan untouched")
}

func TestStripGlobalHooks_NilVarsKeepExisting(t *testing.T) {
	plan := Plan{PreHookVars: PreHookResult{"x": "1"}, GlobalPreHook: &GlobalHook{}}

	got := StripGlobalHooks(plan, nil)

	assert.Equal(t, PreHookResult{"x": "1"}, got.PreHookVars)
}

func TestMaxShardsFor_BoundIsTheLargestDimension(t *testing.T) {
	// A shard is idle only when its index is beyond EVERY dimension, so the
	// bound is the maximum, not the minimum.
	assert.Equal(t, 3, MaxShardsFor(Plan{LoadValue: 3}))
	assert.Equal(t, 1, MaxShardsFor(Plan{LoadValue: 0}))
	// Top-level LoadValue counts too — it is just another dimension.
	assert.Equal(t, 100, MaxShardsFor(Plan{
		Kind:      KindComposite,
		LoadValue: 100,
		SubRuns:   []SubRun{{LoadValue: 0}, {LoadValue: 40}},
	}))
	// A composite carries load in its arms, so the biggest arm wins there.
	assert.Equal(t, 40, MaxShardsFor(Plan{
		Kind:      KindComposite,
		LoadValue: 1,
		SubRuns:   []SubRun{{LoadValue: 0}, {LoadValue: 40}},
	}))
}

func TestMaxShardsFor_TinySubRunDoesNotCollapseTheFleet(t *testing.T) {
	// The bug this pins: a composite whose biggest arm is 24 500 VUs but which
	// also contains a 1-rps read collapsed to ONE shard, putting the whole run
	// on a single pod. Small arms are meant to land on a subset of shards.
	plan := Plan{
		Kind:    KindComposite,
		SubRuns: []SubRun{{LoadValue: 24500}, {LoadValue: 1}, {LoadValue: 2}},
	}

	assert.Equal(t, 24500, MaxShardsFor(plan))

	// And the tiny arm still sums to exactly what was asked, across 3 shards.
	total := 0
	for i := 0; i < 3; i++ {
		total += ApplyShard(plan, Shard{Index: i, Count: 3}).SubRuns[1].LoadValue
	}
	assert.Equal(t, 1, total)
}

func TestPartitionPreHookVars_SplitsArraysWithoutOverlap(t *testing.T) {
	// The property that matters: every value lands on exactly one shard, so no
	// two processes rotate through the same chat/user id.
	vars := PreHookResult{
		"chat_ids": []any{"a", "b", "c", "d", "e"},
		"token":    "shared-token",
		"retries":  float64(3),
		"enabled":  true,
		"empty":    []any{},
	}
	const count = 3

	seen := map[any]string{}
	sizes := make([]int, count)
	for i := 0; i < count; i++ {
		got := PartitionPreHookVars(vars, Shard{Index: i, Count: count})

		assert.Equal(t, "shared-token", got["token"], "scalars are copied to every shard")
		assert.Equal(t, float64(3), got["retries"])
		assert.Equal(t, true, got["enabled"])
		assert.Equal(t, []any{}, got["empty"])

		part, ok := got["chat_ids"].([]any)
		require.True(t, ok, "arrays stay arrays")
		require.NotEmpty(t, part, "every shard gets a share when there are enough values")
		sizes[i] = len(part)
		for _, v := range part {
			assert.NotContains(t, seen, v, "value %v handed to two shards", v)
			seen[v] = "taken"
		}
	}

	assert.Len(t, seen, 5, "the shares cover the array exactly")
	assert.Equal(t, []int{2, 2, 1}, sizes, "remainder goes to the lowest shards")
}

func TestPartitionPreHookVars_DoesNotAliasOrMutateInput(t *testing.T) {
	original := []any{"a", "b"}
	vars := PreHookResult{"chat_ids": original}

	got := PartitionPreHookVars(vars, Shard{Index: 0, Count: 2})
	part := got["chat_ids"].([]any)

	// Mutating a shard's share must not leak into the source array the other
	// shards were partitioned from (and vice versa).
	part[0] = "mutated"
	assert.Equal(t, []any{"a", "b"}, original)
	assert.Equal(t, []any{"a", "b"}, vars["chat_ids"])
}

func TestPartitionPreHookVars_UnshardedPlanIsUntouched(t *testing.T) {
	vars := PreHookResult{"chat_ids": []any{"a", "b"}}

	assert.Equal(t, vars, PartitionPreHookVars(vars, Shard{}))
	assert.Equal(t, vars, PartitionPreHookVars(vars, Shard{Index: 0, Count: 1}))
	assert.Nil(t, PartitionPreHookVars(nil, Shard{Index: 0, Count: 3}))
}

func TestPartitionPreHookVars_MoreShardsThanValuesKeepsThemResolvable(t *testing.T) {
	// There is no non-overlapping split of 2 values across 3 shards that gives
	// every shard something. An unresolved variable breaks templates, so the
	// splits that would be empty keep the whole array instead.
	vars := PreHookResult{"ids": []any{"a", "b"}}

	for i := 0; i < 3; i++ {
		got := PartitionPreHookVars(vars, Shard{Index: i, Count: 3})
		assert.NotEmpty(t, got["ids"], "shard %d must still be able to resolve {{ids}}", i)
	}

	// The shards that do have values never share them.
	first := PartitionPreHookVars(vars, Shard{Index: 0, Count: 3})["ids"].([]any)
	second := PartitionPreHookVars(vars, Shard{Index: 1, Count: 3})["ids"].([]any)
	assert.Equal(t, []any{"a"}, first)
	assert.Equal(t, []any{"b"}, second)
}
