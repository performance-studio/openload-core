package execution

import (
	domexec "openload-backend/internal/domain/execution"
)

// RouteSnapshotInput holds a copy of route metrics for snapshot computation.
// Callers copy slices out of their mutex before populating this struct.
type RouteSnapshotInput struct {
	Method          string
	Path            string
	Requests        int
	Failures        int
	ResponseTimesMS []float64
}

// HistoryBucketInput holds a copy of a 1-second time bucket.
type HistoryBucketInput struct {
	UserCount       int
	Requests        int
	Failures        int
	ResponseTimesMS []float64
}

// BuildSnapshot builds a RunSnapshot from pre-copied accumulator data.
// All sorting and percentile computation happens here, outside any lock.
func BuildSnapshot(elapsed, durationSec int, routes []RouteSnapshotInput, historyBuckets map[int]*HistoryBucketInput) domexec.RunSnapshot {
	totalRequests := 0
	totalFailures := 0

	routeStats := make([]domexec.RouteSnapshotStat, 0, len(routes))
	for _, r := range routes {
		totalRequests += r.Requests
		totalFailures += r.Failures
		p99 := 0.0
		if len(r.ResponseTimesMS) > 0 {
			p99 = Percentile(r.ResponseTimesMS, 99)
		}
		routeStats = append(routeStats, domexec.RouteSnapshotStat{
			Method:   r.Method,
			Path:     r.Path,
			Requests: r.Requests,
			Failures: r.Failures,
			P99:      p99,
		})
	}

	maxTS := elapsed + 1
	if maxTS > durationSec {
		maxTS = durationSec
	}
	history := make([]domexec.HistorySnapshotPoint, 0, maxTS)
	for i := 1; i <= maxTS; i++ {
		bucket, ok := historyBuckets[i]
		if !ok {
			bucket = &HistoryBucketInput{}
		}
		reqPerSec := 0.0
		failPerSec := 0.0
		if bucket.Requests > 0 {
			reqPerSec = float64(bucket.Requests)
			failPerSec = float64(bucket.Failures)
		}
		p50, p75, p95, p99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.ResponseTimesMS) > 0 {
			p50 = Percentile(bucket.ResponseTimesMS, 50)
			p75 = Percentile(bucket.ResponseTimesMS, 75)
			p95 = Percentile(bucket.ResponseTimesMS, 95)
			p99 = Percentile(bucket.ResponseTimesMS, 99)
		}
		history = append(history, domexec.HistorySnapshotPoint{
			Timestamp:      i,
			UserCount:      bucket.UserCount,
			ReqPerSec:      reqPerSec,
			FailuresPerSec: failPerSec,
			P50:            p50,
			P75:            p75,
			P95:            p95,
			P99:            p99,
		})
	}

	return domexec.RunSnapshot{
		ElapsedSec:    elapsed,
		DurationSec:   durationSec,
		TotalRequests: totalRequests,
		TotalFailures: totalFailures,
		History:       history,
		Routes:        routeStats,
	}
}
