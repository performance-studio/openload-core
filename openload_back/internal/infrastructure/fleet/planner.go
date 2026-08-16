package fleet

import (
	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

// ShardPlan is the decided distribution of one run across the fleet.
type ShardPlan struct {
	// MasterShare is the master's own shard index, or -1 when the master is
	// sitting this run out (under pressure, or configured to 0 share).
	MasterShardIndex int
	ShardCount       int
	Workers          []domfleet.Worker // one per non-master shard, in shard order
}

// MasterRuns reports whether the master generates load for this run.
func (p ShardPlan) MasterRuns() bool { return p.MasterShardIndex >= 0 }

// PlanShards decides how to spread a plan across the master and idle workers.
//
// Three constraints, applied in order:
//
//  1. The master takes at most `share` of the fleet, and none at all once its
//     own pressure reaches `ceiling`. It is the API server and the only DB
//     writer; a master that spends its last core generating traffic stops
//     answering the UI that reports on the traffic.
//  2. No shard may end up with zero load (MaxShardsFor) — an empty shard
//     reports as a dead pod.
//  3. Workers are taken in registry order, so repeated planning of the same
//     fleet is deterministic.
//
// Returns ErrNoCapacity only when there is nowhere at all to run: no workers
// and a master that has excluded itself. A run with no workers and a healthy
// master is not an error — it is exactly the single-process behaviour that
// predates the fleet.
func PlanShards(plan domexec.Plan, workers []domfleet.Worker, share, pressure, ceiling float64) (ShardPlan, error) {
	masterEligible := share > 0 && pressure < ceiling

	if len(workers) == 0 {
		if !masterEligible {
			return ShardPlan{}, domfleet.ErrNoCapacity
		}
		// Lone master: one shard, which ApplyShard leaves untouched.
		return ShardPlan{MasterShardIndex: 0, ShardCount: 1}, nil
	}

	maxShards := domexec.MaxShardsFor(plan)

	// Shares are equal per shard, so "master takes at most `share` of the load"
	// becomes "the master is at most `share` of the shards". With the default
	// 0.5 the master needs at least as many workers as itself, i.e. it declines
	// to participate below 1 worker per master-share.
	total := len(workers) + 1
	if masterEligible {
		if masterFraction := 1.0 / float64(total); masterFraction > share {
			masterEligible = false
		}
	}
	if !masterEligible {
		total = len(workers)
	}

	if total > maxShards {
		total = maxShards
	}
	if total < 1 {
		total = 1
	}

	out := ShardPlan{ShardCount: total, MasterShardIndex: -1}

	workerSlots := total
	if masterEligible {
		out.MasterShardIndex = 0
		workerSlots = total - 1
	}
	if workerSlots > len(workers) {
		workerSlots = len(workers)
	}
	out.Workers = workers[:workerSlots]

	// Recompute in case the maxShards cap left fewer slots than planned; the
	// count must equal the number of shards actually dispatched, or ApplyShard
	// would divide the load by more shards than exist and the run would
	// generate less than requested.
	out.ShardCount = workerSlots
	if masterEligible {
		out.ShardCount++
	}
	if out.ShardCount < 1 {
		return ShardPlan{}, domfleet.ErrNoCapacity
	}

	return out, nil
}

// ShardIndexFor returns the shard index for the nth worker in the plan.
// Worker shards follow the master's when it participates.
func (p ShardPlan) ShardIndexFor(workerPos int) int {
	if p.MasterRuns() {
		return workerPos + 1
	}
	return workerPos
}
