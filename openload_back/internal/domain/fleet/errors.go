package fleet

import "errors"

var (
	// ErrWorkerUnknown — the worker is not in the registry. Returned to a
	// worker that heartbeats after the master restarted and lost its in-memory
	// registry; the worker responds by re-registering.
	ErrWorkerUnknown = errors.New("worker not registered")

	// ErrNoCapacity — no worker was available to take a shard.
	ErrNoCapacity = errors.New("no workers available")

	// ErrShardUnknown — a digest or result arrived for a run/shard the master
	// is not tracking, e.g. a straggler from a run that already ended.
	ErrShardUnknown = errors.New("unknown shard")

	// ErrRunNotDistributed — an operation that only makes sense for a fleet run
	// was attempted on a single-process run.
	ErrRunNotDistributed = errors.New("run is not distributed")
)
