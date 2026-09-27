package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolveRPSWorkers_OneWorkerPerRPS(t *testing.T) {
	t.Parallel()
	// A 1000 RPS target must be able to sustain itself at up to 1s latency,
	// which needs 1000 in-flight workers — the previous hard cap of 100 held
	// this run to 100/latency regardless of the rate limiter.
	assert.Equal(t, 1000, ResolveRPSWorkers(1000, 0))
	assert.Equal(t, 3500, ResolveRPSWorkers(3500, 0))
}

func TestResolveRPSWorkers_SmallRunsUnchanged(t *testing.T) {
	t.Parallel()
	// Below the old cap the behaviour is identical to before the change.
	assert.Equal(t, 1, ResolveRPSWorkers(1, 0))
	assert.Equal(t, 50, ResolveRPSWorkers(50, 0))
	assert.Equal(t, 100, ResolveRPSWorkers(100, 0))
}

func TestResolveRPSWorkers_AutoIsBounded(t *testing.T) {
	t.Parallel()
	assert.Equal(t, MaxRPSWorkers, ResolveRPSWorkers(100000, 0))
}

func TestResolveRPSWorkers_ExplicitOverridesAutoAndBound(t *testing.T) {
	t.Parallel()
	// Explicit MaxConcurrency wins in both directions: it may raise the pool
	// past MaxRPSWorkers, or pin it below the target RPS to cap in-flight load.
	assert.Equal(t, 8000, ResolveRPSWorkers(1000, 8000))
	assert.Equal(t, 25, ResolveRPSWorkers(1000, 25))
}

func TestResolveRPSWorkers_NeverZero(t *testing.T) {
	t.Parallel()
	// A zero/negative target must still spawn a worker rather than deadlock.
	assert.Equal(t, 1, ResolveRPSWorkers(0, 0))
	assert.Equal(t, 1, ResolveRPSWorkers(-5, 0))
}
