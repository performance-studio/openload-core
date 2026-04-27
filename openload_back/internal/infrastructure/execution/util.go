package execution

import (
	"context"
	"math"
	"sort"
	"time"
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

// MaxInt returns the larger of two integers.
func MaxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

// CalculateRequestTimeout returns the timeout for an individual request based on the parent context's deadline.
// For tests shorter than minTimeout, uses minTimeout (allows edge-case delayed tests to complete naturally).
// For longer tests, uses remaining time until deadline (preventing arbitrary short timeouts on hour-long tests).
// This prevents: (1) DeadlineExceeded errors from context deadline collision, (2) premature kills of edge tests.
func CalculateRequestTimeout(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 30 * time.Second
	}

	remaining := time.Until(deadline)
	minTimeout := 30 * time.Second

	if remaining < minTimeout {
		return minTimeout
	}

	if remaining > 2*time.Second {
		return remaining - 2*time.Second
	}

	return minTimeout
}
