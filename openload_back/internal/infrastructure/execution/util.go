package execution

import (
	"math"
	"sort"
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
