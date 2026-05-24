package ramp

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	domexec "openload-backend/internal/domain/execution"
)

// ── WorkerStartDelay ──────────────────────────────────────────────────────────

func TestWorkerStartDelay_SingleWorker_Zero(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), WorkerStartDelay(0, 1, 10))
}

func TestWorkerStartDelay_NoRampUp_Zero(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), WorkerStartDelay(1, 5, 1))
}

func TestWorkerStartDelay_Staggered(t *testing.T) {
	t.Parallel()
	d := WorkerStartDelay(2, 4, 8) // step = 2s per worker
	assert.Equal(t, 4*time.Second, d)
}

// ── UsersAtSecond ─────────────────────────────────────────────────────────────

func TestUsersAtSecond_NoRamp_ReturnsWorkers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5, UsersAtSecond(1, 5, 1))
}

func TestUsersAtSecond_Ramp_CeilsUp(t *testing.T) {
	t.Parallel()
	// 10 workers, 10s ramp: at second 1 → ceil(1*10/10)=1, at second 5 → 5
	assert.Equal(t, 1, UsersAtSecond(1, 10, 10))
	assert.Equal(t, 5, UsersAtSecond(5, 10, 10))
	assert.Equal(t, 10, UsersAtSecond(10, 10, 10))
}

func TestUsersAtSecond_Clamped_ToWorkers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5, UsersAtSecond(100, 5, 3))
}

func TestUsersAtSecond_AtLeastOne(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 1, UsersAtSecond(0, 10, 30))
}

// ── WeightedRouteChooser ──────────────────────────────────────────────────────

func TestWeightedRouteChooser_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	c := NewWeightedRouteChooser(nil)
	got := c.Next()
	assert.Equal(t, domexec.RouteDefinition{}, got)
}

func TestWeightedRouteChooser_Single_AlwaysReturnsIt(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{{Method: "GET", Path: "/only"}}
	c := NewWeightedRouteChooser(routes)
	for range 10 {
		assert.Equal(t, routes[0], c.Next())
	}
}

func TestWeightedRouteChooser_MultipleRoutes_AllReachable(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/a", Weight: 1},
		{Method: "GET", Path: "/b", Weight: 1},
		{Method: "GET", Path: "/c", Weight: 1},
	}
	c := NewWeightedRouteChooser(routes)
	seen := make(map[string]bool)
	for range 300 {
		got := c.Next()
		seen[got.Path] = true
	}
	assert.True(t, seen["/a"], "route /a should be reachable")
	assert.True(t, seen["/b"], "route /b should be reachable")
	assert.True(t, seen["/c"], "route /c should be reachable")
}

func TestWeightedRouteChooser_ZeroWeight_TreatedAsOne(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/z", Weight: 0},
	}
	c := NewWeightedRouteChooser(routes)
	assert.Equal(t, routes[0], c.Next())
}

func TestWeightedRouteChooser_HigherWeightSelectedMoreOften(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/rare", Weight: 1},
		{Method: "GET", Path: "/common", Weight: 9},
	}
	c := NewWeightedRouteChooser(routes)
	counts := make(map[string]int)
	for range 1000 {
		counts[c.Next().Path]++
	}
	// /common should be selected ~9x more often; assert it exceeds 2x as a loose bound
	assert.Greater(t, counts["/common"], counts["/rare"]*2)
}
