package fleet

import (
	"slices"
	"sync"
	"time"

	domfleet "openload-backend/internal/domain/fleet"
)

// WorkerRegistry tracks the live worker fleet on the master.
//
// In-memory by design, mirroring ProgressRegistry and RunContextManager. Worker
// membership is not durable state: workers re-register at boot and after any
// master restart, so persisting it would only add a way for the database to
// disagree with reality.
type WorkerRegistry struct {
	mu      sync.RWMutex
	workers map[string]*domfleet.Worker
	timeout time.Duration
	now     func() time.Time // injectable for tests
}

func NewWorkerRegistry(timeout time.Duration) *WorkerRegistry {
	return &WorkerRegistry{
		workers: make(map[string]*domfleet.Worker),
		timeout: timeout,
		now:     time.Now,
	}
}

// Register adds or refreshes a worker. Re-registration of a known ID updates
// the address in place rather than creating a duplicate: a restarted pod keeps
// its identity but usually lands on a new IP, and treating it as a second
// worker would over-count fleet capacity.
func (r *WorkerRegistry) Register(req domfleet.RegisterRequest) *domfleet.Worker {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	if existing, ok := r.workers[req.WorkerID]; ok {
		existing.Address = req.Address
		existing.Hostname = req.Hostname
		existing.LastHeartbeat = now
		if existing.Status == domfleet.WorkerLost {
			existing.Status = domfleet.WorkerIdle
			// A worker that comes back has no shard: whatever it was running
			// was aborted on its side when the master went quiet.
			existing.RunID = ""
		}
		clone := *existing
		return &clone
	}

	worker := &domfleet.Worker{
		ID:            req.WorkerID,
		Address:       req.Address,
		Hostname:      req.Hostname,
		Status:        domfleet.WorkerIdle,
		RegisteredAt:  now,
		LastHeartbeat: now,
	}
	r.workers[req.WorkerID] = worker
	clone := *worker
	return &clone
}

// Heartbeat records a worker's liveness and self-reported load.
// Returns ErrWorkerUnknown when the master has never seen this worker, which
// tells the worker to re-register — the path taken after a master restart.
func (r *WorkerRegistry) Heartbeat(req domfleet.HeartbeatRequest) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	worker, ok := r.workers[req.WorkerID]
	if !ok {
		return domfleet.ErrWorkerUnknown
	}

	worker.LastHeartbeat = r.now()
	worker.Pressure = req.Pressure
	worker.VUCount = req.VUCount
	worker.Requests = req.Requests
	worker.Failures = req.Failures
	if req.Status != "" {
		worker.Status = req.Status
	}
	if req.RunID != "" {
		worker.RunID = req.RunID
	}
	return nil
}

// Assign marks a worker busy on a run's shard.
func (r *WorkerRegistry) Assign(workerID, runID string, shardIndex int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if worker, ok := r.workers[workerID]; ok {
		worker.Status = domfleet.WorkerBusy
		worker.RunID = runID
		worker.ShardIndex = shardIndex
	}
}

// Release returns a worker to the idle pool and clears its per-shard counters,
// so the fleet table does not keep showing a finished run's numbers.
func (r *WorkerRegistry) Release(workerID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if worker, ok := r.workers[workerID]; ok {
		if worker.Status != domfleet.WorkerLost {
			worker.Status = domfleet.WorkerIdle
		}
		worker.RunID = ""
		worker.ShardIndex = 0
		worker.VUCount = 0
		worker.Requests = 0
		worker.Failures = 0
	}
}

// ExpireStale marks workers that stopped heartbeating as lost and returns them.
//
// Lost workers are kept, not deleted: a run that lost a pod must be able to
// report which one and why, and a deleted worker would just look like a shard
// that never reported. They are dropped only once they have been lost long
// enough to be certainly gone (see Prune).
func (r *WorkerRegistry) ExpireStale() []domfleet.Worker {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	var expired []domfleet.Worker
	for _, worker := range r.workers {
		if worker.Status == domfleet.WorkerLost || !worker.Stale(now, r.timeout) {
			continue
		}
		worker.Status = domfleet.WorkerLost
		expired = append(expired, *worker)
	}
	slices.SortFunc(expired, func(a, b domfleet.Worker) int { return compareString(a.ID, b.ID) })
	return expired
}

// Prune drops workers lost for longer than retention, keeping the fleet table
// from accumulating pods that k8s deleted hours ago.
func (r *WorkerRegistry) Prune(retention time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	for id, worker := range r.workers {
		if worker.Status == domfleet.WorkerLost && worker.Stale(now, retention) {
			delete(r.workers, id)
		}
	}
}

// Available returns idle, live workers, ordered by ID so shard assignment is
// deterministic across planning passes.
func (r *WorkerRegistry) Available() []domfleet.Worker {
	r.mu.RLock()
	defer r.mu.RUnlock()

	now := r.now()
	out := make([]domfleet.Worker, 0, len(r.workers))
	for _, worker := range r.workers {
		if worker.Status == domfleet.WorkerIdle && !worker.Stale(now, r.timeout) {
			out = append(out, *worker)
		}
	}
	slices.SortFunc(out, func(a, b domfleet.Worker) int { return compareString(a.ID, b.ID) })
	return out
}

// List returns every known worker, newest registration last.
func (r *WorkerRegistry) List() []domfleet.Worker {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]domfleet.Worker, 0, len(r.workers))
	for _, worker := range r.workers {
		out = append(out, *worker)
	}
	slices.SortFunc(out, func(a, b domfleet.Worker) int { return compareString(a.ID, b.ID) })
	return out
}

// Get returns one worker by ID.
func (r *WorkerRegistry) Get(workerID string) (domfleet.Worker, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	worker, ok := r.workers[workerID]
	if !ok {
		return domfleet.Worker{}, false
	}
	return *worker, true
}

// WorkersForRun returns the workers currently assigned to a run.
func (r *WorkerRegistry) WorkersForRun(runID string) []domfleet.Worker {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]domfleet.Worker, 0, len(r.workers))
	for _, worker := range r.workers {
		if worker.RunID == runID {
			out = append(out, *worker)
		}
	}
	slices.SortFunc(out, func(a, b domfleet.Worker) int { return a.ShardIndex - b.ShardIndex })
	return out
}

// Count returns how many workers are live (registered and heartbeating).
func (r *WorkerRegistry) Count() (live, busy int) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	now := r.now()
	for _, worker := range r.workers {
		if worker.Status == domfleet.WorkerLost || worker.Stale(now, r.timeout) {
			continue
		}
		live++
		if worker.Status == domfleet.WorkerBusy {
			busy++
		}
	}
	return live, busy
}
