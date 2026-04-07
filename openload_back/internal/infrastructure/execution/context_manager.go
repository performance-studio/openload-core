package execution

import (
	"context"
	"sync"
)

// RunContextManager provides cancellation support for long-running load tests.
// Callers can cancel a test mid-execution via Cancel(runID), triggering graceful shutdown
// of the execution goroutine. Contexts are cleaned up via Delete after the run completes.
type RunContextManager struct {
	mu       sync.Mutex
	contexts map[string]context.CancelFunc
}

// NewRunContextManager creates a new RunContextManager.
func NewRunContextManager() *RunContextManager {
	return &RunContextManager{
		contexts: make(map[string]context.CancelFunc),
	}
}

// Store stores a cancel function for a given run ID.
func (rcm *RunContextManager) Store(runID string, cancel context.CancelFunc) {
	rcm.mu.Lock()
	defer rcm.mu.Unlock()
	rcm.contexts[runID] = cancel
}

// Cancel calls the cancel function for a given run ID if it exists.
// Returns true if the run was found and cancelled, false otherwise.
func (rcm *RunContextManager) Cancel(runID string) bool {
	rcm.mu.Lock()
	defer rcm.mu.Unlock()

	cancel, ok := rcm.contexts[runID]
	if !ok {
		return false
	}

	cancel()
	return true
}

// Delete removes a run ID from the context manager.
func (rcm *RunContextManager) Delete(runID string) {
	rcm.mu.Lock()
	defer rcm.mu.Unlock()
	delete(rcm.contexts, runID)
}
