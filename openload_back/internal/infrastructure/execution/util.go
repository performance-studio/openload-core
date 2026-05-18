package execution

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"time"

	"github.com/PaesslerAG/jsonpath"
	domexec "openload-backend/internal/domain/execution"
)

// Percentile calculates the Nth percentile of a slice of float64 values.
// Uses ceiling-based position calculation (consistent with existing code).
func Percentile(values []float64, percent float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	position := int(math.Ceil((percent/100)*float64(len(sorted)))) - 1
	if position < 0 {
		position = 0
	}
	if position >= len(sorted) {
		position = len(sorted) - 1
	}
	return sorted[position]
}

// ValidateResponse checks whether body satisfies all validators on the route.
// Returns true when there are no validators.
func ValidateResponse(route domexec.RouteDefinition, body []byte) bool {
	if len(route.Validators) == 0 {
		return true
	}
	responseStr := string(body)
	for _, v := range route.Validators {
		switch v.Type {
		case domexec.ValidatorTypeExact:
			if responseStr != v.Rule {
				return false
			}
		case domexec.ValidatorTypeRegex:
			re, err := regexp.Compile(v.Rule)
			if err != nil || !re.MatchString(responseStr) {
				return false
			}
		case domexec.ValidatorTypeJSONPath:
			var jsonData interface{}
			if err := json.Unmarshal(body, &jsonData); err != nil {
				return false
			}
			result, err := jsonpath.Get(v.Rule, jsonData)
			if err != nil || result == nil {
				return false
			}
		}
	}
	return true
}

// MaxInt returns the larger of two integers.
func MaxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

// CalculateRequestTimeout returns the timeout for an individual request based on the parent context's deadline
// and optional per-route timeout.
// Parameters:
//   - ctx: parent context with potential deadline
//   - routeTimeoutMS: per-route timeout in milliseconds (0 = use default)
//
// Logic:
// 1. If route has explicit timeout, use it (capped at 30s to prevent hung requests)
// 2. Otherwise, use remaining time until deadline (ensuring requests can complete even near test end)
// 3. Default minimum is 10 seconds to allow reasonable requests to complete
func CalculateRequestTimeout(ctx context.Context, routeTimeoutMS int) time.Duration {
	const defaultTimeout = 10 * time.Second
	const maxTimeout = 30 * time.Second

	// If route has explicit timeout, use it (with sanity caps)
	if routeTimeoutMS > 0 {
		routeTimeout := time.Duration(routeTimeoutMS) * time.Millisecond
		if routeTimeout > maxTimeout {
			return maxTimeout
		}
		return routeTimeout
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		return maxTimeout
	}

	remaining := time.Until(deadline)

	// Use remaining time minus small buffer, but ensure minimum timeout
	if remaining > 2*time.Second {
		return remaining - 2*time.Second
	}

	return defaultTimeout
}

// CalculateMaxRouteTimeoutSec finds the maximum timeout across all routes (including scenarios).
// Returns the timeout in seconds, rounded up. If no explicit timeout is set, returns 10 seconds (default).
func CalculateMaxRouteTimeoutSec(plan domexec.Plan) int {
	maxTimeoutMS := 0

	// Check main routes — prefer ReadTimeoutMS (WS) over TimeoutMS (HTTP/gRPC)
	for _, route := range plan.Routes {
		t := route.TimeoutMS
		if route.ReadTimeoutMS > t {
			t = route.ReadTimeoutMS
		}
		if t > maxTimeoutMS {
			maxTimeoutMS = t
		}
	}

	// Check scenario routes (pre/post)
	for _, scenario := range plan.Scenarios {
		for _, route := range scenario.Routes {
			t := route.TimeoutMS
			if route.ReadTimeoutMS > t {
				t = route.ReadTimeoutMS
			}
			if t > maxTimeoutMS {
				maxTimeoutMS = t
			}
		}
	}

	// Convert to seconds, rounding up
	if maxTimeoutMS == 0 {
		return 10 // Default 10s if no explicit timeout set (covers default request timeout)
	}
	return (maxTimeoutMS + 999) / 1000 // Round up
}
