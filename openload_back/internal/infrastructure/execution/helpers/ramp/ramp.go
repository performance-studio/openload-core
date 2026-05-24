// Package ramp provides helpers for worker ramp-up scheduling and weighted
// route selection during load-test execution.
package ramp

import (
	"math"
	"math/rand"
	"time"

	domexec "openload-backend/internal/domain/execution"
)

// WorkerStartDelay returns the staggered startup delay for worker at index i
// across a ramp-up window of rampUpSec seconds.
func WorkerStartDelay(index, workers, rampUpSec int) time.Duration {
	if workers <= 1 || rampUpSec <= 1 {
		return 0
	}
	step := float64(rampUpSec) / float64(workers)
	return time.Duration(step * float64(index) * float64(time.Second))
}

// UsersAtSecond calculates how many workers should be active at the given second
// within a ramp-up window.
func UsersAtSecond(second, workers, rampUpSec int) int {
	if workers <= 1 || rampUpSec <= 1 {
		return workers
	}
	active := int(math.Ceil(float64(second) * float64(workers) / float64(rampUpSec)))
	return max(1, min(active, workers))
}

// WeightedRouteChooser selects routes proportionally to their Weight field.
// Routes with Weight ≤ 0 are treated as Weight 1.
// Zero-value is invalid; use NewWeightedRouteChooser.
type WeightedRouteChooser struct {
	routes      []domexec.RouteDefinition
	cumulWeight []int
	totalWeight int
}

// NewWeightedRouteChooser builds a chooser from the provided routes.
func NewWeightedRouteChooser(routes []domexec.RouteDefinition) WeightedRouteChooser {
	sum := 0
	cumul := make([]int, len(routes))
	for i, r := range routes {
		w := max(r.Weight, 1)
		sum += w
		cumul[i] = sum
	}
	return WeightedRouteChooser{routes: routes, cumulWeight: cumul, totalWeight: max(sum, 1)}
}

// Next picks the next route using weighted random selection.
// Returns a zero-value RouteDefinition when the chooser has no routes.
func (c WeightedRouteChooser) Next() domexec.RouteDefinition {
	if len(c.routes) == 0 {
		return domexec.RouteDefinition{}
	}
	if len(c.routes) == 1 {
		return c.routes[0]
	}
	pick := rand.Intn(c.totalWeight)
	for i, cumul := range c.cumulWeight {
		if pick < cumul {
			return c.routes[i]
		}
	}
	return c.routes[len(c.routes)-1]
}
