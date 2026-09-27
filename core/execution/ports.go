package execution

import "context"

// Ports: the interfaces the application layer depends on instead of concrete
// infrastructure types.
//
// Implementations live in internal/infrastructure (execution.Registry,
// execution.RunContextManager, execution.ProgressRegistry, fleet.Coordinator)
// and are wired exactly once, in cmd/openload. A use case that depends on these can
// be run against any implementation — in-memory, distributed, or a stub in a
// test — and swapping one is a change in cmd/openload plus one new adapter.

// RunnerLookup resolves a protocol kind ("http", "grpc", "websocket",
// "sequence", "composite") to the Runner that executes plans of that kind.
//
// Implemented by infrastructure/execution.Registry.
type RunnerLookup interface {
	Get(protocol string) (Runner, bool)
}

// RunController tracks the live runs of this process so that any of them can be
// cancelled from outside its own goroutine.
//
// Implemented by infrastructure/execution.RunContextManager.
type RunController interface {
	// Store registers the cancel function of a run that is starting.
	Store(runID string, cancel context.CancelFunc)
	// Cancel stops a run. Reports false when the run is not active here.
	Cancel(runID string) bool
	// Delete forgets a finished run, releasing its cancel function.
	Delete(runID string)
}

// ProgressSource reads live progress for active runs.
//
// Implemented by infrastructure/execution.ProgressRegistry.
type ProgressSource interface {
	// GetSnapshot returns the current snapshot of a run, or false when the run
	// is not active in this process.
	GetSnapshot(runID string) (RunSnapshot, bool)
}
