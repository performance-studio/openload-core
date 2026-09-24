package fleet

import (
	"context"

	domexec "openload-backend/internal/domain/execution"
)

// Ports for the worker fleet.
//
// The implementation is internal/infrastructure/fleet.Coordinator, wired once
// in cmd/main. The analytics use case depends on these two interfaces only, so
// a run can be spread across workers, kept inside a single process, or handed
// to a remote engine without the application layer changing.

// Coordinator spreads one logical run across the worker fleet.
type Coordinator interface {
	// Distribute splits plan into shards, dispatches them, and returns the plan
	// the master itself should execute together with a handle for collecting
	// the workers' share.
	//
	// A nil handle means nothing was distributed: execute the returned plan
	// in-process.
	Distribute(ctx context.Context, plan domexec.Plan, deadlineSec int) (domexec.Plan, RunHandle, error)

	// Cancel tells any worker running runID to stop generating.
	Cancel(runID string)

	// SnapshotFor returns the merged live progress across all shards.
	SnapshotFor(runID string) (domexec.RunSnapshot, bool)

	// ShardsForRun returns the per-shard breakdown of a distributed run.
	ShardsForRun(runID string) ([]ShardRecord, error)

	// DeleteShardsForRun removes the shard records of a finished run.
	DeleteShardsForRun(runID string) error

	// ReapOrphanedRuns reports runs left behind by a previous master process so
	// the caller can mark them failed.
	ReapOrphanedRuns(onOrphan func(runID string) error)
}

// RunHandle is the master's view of one in-flight distributed run.
type RunHandle interface {
	// MasterRuns reports whether the master generates load for this run.
	MasterRuns() bool
	// ShardCount is the number of shards the run was split into.
	ShardCount() int
	// Snapshot returns the merged live progress across all shards.
	Snapshot() domexec.RunSnapshot
	// RecordMasterResult files the master's own shard result.
	RecordMasterResult(status string, result domexec.Result)
	// RecordMasterSnapshot files the master's own live snapshot so the merged
	// progress view includes its share rather than only the workers'.
	RecordMasterSnapshot(snap domexec.RunSnapshot)
	// RunPostHook runs the run's global post-hooks — once, on the master.
	RunPostHook(ctx context.Context, plan domexec.Plan)
	// Wait blocks until every shard has reported or ctx ends, then returns the
	// merged result plus the indexes of any shards that did not report.
	Wait(ctx context.Context) (domexec.Result, []int, error)
	// Release returns this run's workers to the idle pool.
	Release()
}
