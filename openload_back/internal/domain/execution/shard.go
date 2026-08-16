package execution

// Shard identifies one slice of a distributed run.
//
// Sharding is deliberately **plan-level**: the coordinator rewrites the load
// numbers in a copy of the Plan and hands the result to an ordinary Runner. No
// runner is shard-aware, so HTTP, gRPC, WebSocket and composite all distribute
// without protocol-specific code — and a protocol added later distributes for
// free.
//
// The alternative (teaching every runner to divide its own VU count) was
// rejected: it would put the same arithmetic in four places, and any runner
// that forgot it would silently generate the full load on every pod.
type Shard struct {
	Index    int    // 0-based position within the run
	Count    int    // total shards, including the master's own
	WorkerID string // empty for the master's own shard
}

// IsSharded reports whether the plan is one slice of a distributed run.
// A zero Shard (Count 0 or 1) means the plan runs whole on one process, which
// is exactly the single-pod behaviour that predates the fleet.
func (s Shard) IsSharded() bool { return s.Count > 1 }

// splitValue returns shard index's share of total, distributing the remainder
// to the lowest-numbered shards so the shares sum to exactly total.
//
// Exactness matters more than evenness: a run asked for 25 000 connections has
// to dial 25 000, not 24 999 (floor) or 25 004 (ceil). The lopsidedness is at
// most one unit per shard.
func splitValue(total, index, count int) int {
	if count <= 1 || total <= 0 {
		return total
	}
	if index < 0 || index >= count {
		return 0
	}
	base := total / count
	if index < total%count {
		return base + 1
	}
	return base
}

// SplitValue exposes the shard-share arithmetic for planners and tests.
func SplitValue(total, index, count int) int { return splitValue(total, index, count) }

// ApplyShard returns a copy of the plan carrying only shard's slice of the load.
//
// Divided: LoadValue (VUs in workers mode, target RPS in RPS mode),
// MaxConcurrency, and the warmup counterparts — every number that describes
// "how much traffic", per sub-run as well as at the top level.
//
// NOT divided: RampUpSeconds, DurationSeconds, StartAfterSeconds and every
// route definition. Each shard ramps its own slice over the *full* ramp window
// from the shared run start, so the shards superimpose into exactly the
// requested linear ramp rather than N staggered mini-ramps.
//
// Note that only the slices are shrunk, never the plan's structure: every shard
// keeps all routes and all sub-runs. Splitting by sub-run instead would change
// what is being tested — one pod's failure would silently remove a whole arm of
// the composite scenario rather than a fraction of its load.
func ApplyShard(plan Plan, shard Shard) Plan {
	if !shard.IsSharded() {
		return plan
	}

	out := plan
	out.Shard = shard
	out.LoadValue = splitValue(plan.LoadValue, shard.Index, shard.Count)
	out.MaxConcurrency = splitValue(plan.MaxConcurrency, shard.Index, shard.Count)
	out.WarmupRPS = splitValue(plan.WarmupRPS, shard.Index, shard.Count)
	out.WarmupWorkers = splitValue(plan.WarmupWorkers, shard.Index, shard.Count)

	if len(plan.SubRuns) > 0 {
		subs := make([]SubRun, len(plan.SubRuns))
		copy(subs, plan.SubRuns)
		for i := range subs {
			subs[i].LoadValue = splitValue(subs[i].LoadValue, shard.Index, shard.Count)
			subs[i].MaxConcurrency = splitValue(subs[i].MaxConcurrency, shard.Index, shard.Count)
			subs[i].WarmupRPS = splitValue(subs[i].WarmupRPS, shard.Index, shard.Count)
			subs[i].WarmupWorkers = splitValue(subs[i].WarmupWorkers, shard.Index, shard.Count)
		}
		out.SubRuns = subs
	}

	return out
}

// GlobalHooksForShard reports whether this shard should run the plan's global
// pre/post hooks.
//
// Only shard 0 does. Hooks are one-shot setup and teardown for the run as a
// whole ("seed the database", "drop the fixtures"); running them once per pod
// would re-seed N times concurrently and, worse, let one pod's post-hook tear
// down fixtures the others are still using.
//
// The consequence is that PreHookVars must reach the other shards over the
// wire, since they no longer extract those variables themselves.
func GlobalHooksForShard(shard Shard) bool {
	return !shard.IsSharded() || shard.Index == 0
}

// StripGlobalHooks returns a copy of the plan with global hooks removed,
// preserving the variables an earlier hook run extracted. Applied to every
// shard except the one that owns the hooks.
func StripGlobalHooks(plan Plan, vars PreHookResult) Plan {
	out := plan
	out.GlobalPreHook = nil
	out.GlobalPostHook = nil
	if vars != nil {
		out.PreHookVars = vars
	}
	return out
}

// MaxShardsFor caps shard count so that no shard ends up with zero load.
//
// A shard with nothing to do is worse than useless: it still registers, still
// heartbeats, and still reports a Result that merges in as a zero-request arm,
// making the run look like it had a dead pod. Below one unit of load per shard
// the fleet simply uses fewer shards.
func MaxShardsFor(plan Plan) int {
	smallest := plan.LoadValue
	for _, sub := range plan.SubRuns {
		if sub.LoadValue > 0 && (smallest <= 0 || sub.LoadValue < smallest) {
			smallest = sub.LoadValue
		}
	}
	if smallest < 1 {
		return 1
	}
	return smallest
}
