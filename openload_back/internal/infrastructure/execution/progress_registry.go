package execution

import (
	"sync"
	"time"

	domexec "openload-backend/internal/domain/execution"
)

// snapshotCache caches a computed snapshot with its expiration time.
type snapshotCache struct {
	snapshot  domexec.RunSnapshot
	expiresAt time.Time
}

// ProgressRegistry holds live snapshot providers for running tests.
// Caches recent snapshots to reduce lock contention on high-frequency polling.
// Pattern mirrors RunContextManager in the same package.
type ProgressRegistry struct {
	mu        sync.Mutex
	providers map[string]domexec.SnapshotProvider
	cache     map[string]*snapshotCache
	cacheTTL  time.Duration
}

// NewProgressRegistry creates a new ProgressRegistry with a 500ms snapshot cache TTL.
// 500ms is chosen as a balance:
//   - Frontend polls every 2 seconds, so 500ms cache allows ~4 unique snapshots per poll cycle
//   - Long enough to reduce mutex contention during burst requests (multiple tabs, retries)
//   - Short enough that stale data is <250ms old relative to the 2s poll interval
// Note: Cache invalidation is automatic; on cache miss we re-compute from runner's live state.
func NewProgressRegistry() *ProgressRegistry {
	return &ProgressRegistry{
		providers: make(map[string]domexec.SnapshotProvider),
		cache:     make(map[string]*snapshotCache),
		cacheTTL:  500 * time.Millisecond,
	}
}

// Register stores a snapshot provider for a given run ID.
func (r *ProgressRegistry) Register(runID string, p domexec.SnapshotProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[runID] = p
}

// Deregister removes a run ID from the registry.
func (r *ProgressRegistry) Deregister(runID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.providers, runID)
}

// Get retrieves a snapshot provider for a given run ID.
// Returns (provider, ok) where ok is false if not found.
func (r *ProgressRegistry) Get(runID string) (domexec.SnapshotProvider, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.providers[runID]
	return p, ok
}

// GetSnapshot retrieves a snapshot for a given run ID, using cache if available.
// Cache TTL is 500ms to reduce lock contention on high-frequency polling.
// Returns (snapshot, ok) where ok is false if run is not active.
func (r *ProgressRegistry) GetSnapshot(runID string) (domexec.RunSnapshot, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check cache first
	if cached, ok := r.cache[runID]; ok && time.Now().Before(cached.expiresAt) {
		return cached.snapshot, true
	}

	// Cache miss or expired; compute fresh snapshot
	provider, ok := r.providers[runID]
	if !ok {
		return domexec.RunSnapshot{}, false
	}

	snapshot := provider.Snapshot()

	// Store in cache with TTL
	r.cache[runID] = &snapshotCache{
		snapshot:  snapshot,
		expiresAt: time.Now().Add(r.cacheTTL),
	}

	return snapshot, true
}
