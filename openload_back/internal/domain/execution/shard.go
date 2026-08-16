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

// StripGlobalHooks returns a copy of the plan with global hooks removed,
// preserving the variables an earlier hook run extracted.
//
// Applied to EVERY shard of a distributed run. Hooks are one-shot setup and
// teardown for the run as a whole ("seed the database", "drop the fixtures"),
// so the coordinator runs them once on the master before dispatching and hands
// the extracted variables to every shard through this function.
//
// Delegating them to shard 0 instead does not work: all shards are dispatched
// in one pass, so at dispatch time shard 0 has not run the hook yet and the
// variables do not exist — the other shards would receive an empty
// PreHookResult and every `from: pre_hook` reference would fail to resolve.
func StripGlobalHooks(plan Plan, vars PreHookResult) Plan {
	out := plan
	out.GlobalPreHook = nil
	out.GlobalPostHook = nil
	if vars != nil {
		out.PreHookVars = vars
	}
	return out
}

// MaxShardsFor caps shard count so that no shard ends up completely idle.
//
// The bound is the LARGEST load dimension in the plan, not the smallest.
//
// splitValue hands the remainder to the lowest-numbered shards, so shard i
// receives at least 1 from a dimension exactly when i < that dimension's value.
// A shard is therefore idle only when i is beyond *every* dimension — i.e. when
// the count exceeds the maximum.
//
// Using the smallest instead (the original, wrong version) let one trivial
// sub-run dictate the whole fleet: a composite whose biggest arm is 24 500 VUs
// but which also contains a 1-rps read collapsed to a single shard, and the
// entire run landed on one pod. Small sub-runs are meant to end up on a subset
// of shards with the rest getting 0 for that arm, which is exactly what
// splitValue already does.
func MaxShardsFor(plan Plan) int {
	largest := plan.LoadValue
	for _, sub := range plan.SubRuns {
		if sub.LoadValue > largest {
			largest = sub.LoadValue
		}
	}
	if largest < 1 {
		return 1
	}
	return largest
}
