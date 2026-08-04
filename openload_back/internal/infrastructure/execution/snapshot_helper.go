package execution

import (
	"math/rand"

	domexec "openload-backend/internal/domain/execution"
)

// Reservoir is a fixed-capacity sample that implements Algorithm R (Vitter).
// It owns its call counter so callers do not need to manage n externally.
//
// Reservoir is NOT goroutine-safe. Callers must hold an external lock (e.g.,
// runAccumulator.mu) for the full duration of each Add call. All production
// call sites in runAccumulator.recordWithKind satisfy this invariant.
type Reservoir struct {
	data    []float64
	n       int
	maxSize int
}

// NewReservoir returns a Reservoir that samples at most maxSize observations.
//
// The backing slice grows on demand rather than being reserved up front. A run
// holds one reservoir per metric per shard per history-second, so the count runs
// into the tens of thousands, and most never fill: every Fail* reservoir of a
// clean run stays empty, and a low-traffic sub-run's buckets hold a handful of
// samples each. Reserving maxSize for all of them cost hundreds of MB of heap,
// which the RPS autoscaler then read back as generator memory pressure and
// throttled the offered load for.
func NewReservoir(maxSize int) *Reservoir {
	return &Reservoir{maxSize: maxSize}
}

// Add records one observation into the reservoir.
func (r *Reservoir) Add(v float64) {
	r.n++
	if r.n <= r.maxSize {
		r.data = append(r.data, v)
		return
	}
	j := rand.Intn(r.n)
	if j < r.maxSize {
		r.data[j] = v
	}
}

// Data returns the sampled observations (length ≤ maxSize).
func (r *Reservoir) Data() []float64 {
	return r.data
}

// RouteSnapshotInput holds a copy of route metrics for snapshot computation.
// Callers copy slices out of their mutex before populating this struct.
type RouteSnapshotInput struct {
	Method           string
	Path             string
	Requests         int
	Failures         int
	ResponseTimesMS  []float64
	HandshakeTimesMS []float64
	MessageTimesMS   []float64
}

// HistoryBucketInput holds a copy of a 1-second time bucket.
type HistoryBucketInput struct {
	UserCount            int
	Requests             int
	Failures             int
	ResponseTimesMS      []float64
	PassResponseTimesMS  []float64
	FailResponseTimesMS  []float64
	HandshakeTimesMS     []float64
	PassHandshakeTimesMS []float64
	FailHandshakeTimesMS []float64
	MessageTimesMS       []float64
	PassMessageTimesMS   []float64
	FailMessageTimesMS   []float64
}

// PreferredLatencyTimes returns the most-specific latency slice available.
// For WebSocket routes: message times > handshake times > raw response times.
// For HTTP routes all three are the same slice, so fallback is always returned.
func PreferredLatencyTimes(messageTimes, handshakeTimes, fallbackTimes []float64) []float64 {
	if len(messageTimes) > 0 {
		return messageTimes
	}
	if len(handshakeTimes) > 0 {
		return handshakeTimes
	}
	return fallbackTimes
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
		selectedTimes := PreferredLatencyTimes(r.MessageTimesMS, r.HandshakeTimesMS, r.ResponseTimesMS)
		p99 := 0.0
		if len(selectedTimes) > 0 {
			p99 = Percentile(selectedTimes, 99)
		}
		handshakeP99 := 0.0
		if len(r.HandshakeTimesMS) > 0 {
			handshakeP99 = Percentile(r.HandshakeTimesMS, 99)
		}
		messageP99 := 0.0
		if len(r.MessageTimesMS) > 0 {
			messageP99 = Percentile(r.MessageTimesMS, 99)
		}
		routeStats = append(routeStats, domexec.RouteSnapshotStat{
			Method:         r.Method,
			Path:           r.Path,
			Requests:       r.Requests,
			Failures:       r.Failures,
			P99:            p99,
			HandshakeCount: len(r.HandshakeTimesMS),
			HandshakeP99:   handshakeP99,
			MessageCount:   len(r.MessageTimesMS),
			MessageP99:     messageP99,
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
		selectedTimes := PreferredLatencyTimes(bucket.MessageTimesMS, bucket.HandshakeTimesMS, bucket.ResponseTimesMS)
		selectedPassTimes := PreferredLatencyTimes(bucket.PassMessageTimesMS, bucket.PassHandshakeTimesMS, bucket.PassResponseTimesMS)
		selectedFailTimes := PreferredLatencyTimes(bucket.FailMessageTimesMS, bucket.FailHandshakeTimesMS, bucket.FailResponseTimesMS)
		p50, p75, p95, p99 := 0.0, 0.0, 0.0, 0.0
		if len(selectedTimes) > 0 {
			p50 = Percentile(selectedTimes, 50)
			p75 = Percentile(selectedTimes, 75)
			p95 = Percentile(selectedTimes, 95)
			p99 = Percentile(selectedTimes, 99)
		}
		passP50, passP75, passP95, passP99 := 0.0, 0.0, 0.0, 0.0
		if len(selectedPassTimes) > 0 {
			passP50 = Percentile(selectedPassTimes, 50)
			passP75 = Percentile(selectedPassTimes, 75)
			passP95 = Percentile(selectedPassTimes, 95)
			passP99 = Percentile(selectedPassTimes, 99)
		}
		failP50, failP75, failP95, failP99 := 0.0, 0.0, 0.0, 0.0
		if len(selectedFailTimes) > 0 {
			failP50 = Percentile(selectedFailTimes, 50)
			failP75 = Percentile(selectedFailTimes, 75)
			failP95 = Percentile(selectedFailTimes, 95)
			failP99 = Percentile(selectedFailTimes, 99)
		}
		handshakeP50, handshakeP75, handshakeP95, handshakeP99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.HandshakeTimesMS) > 0 {
			handshakeP50 = Percentile(bucket.HandshakeTimesMS, 50)
			handshakeP75 = Percentile(bucket.HandshakeTimesMS, 75)
			handshakeP95 = Percentile(bucket.HandshakeTimesMS, 95)
			handshakeP99 = Percentile(bucket.HandshakeTimesMS, 99)
		}
		handshakePassP50, handshakePassP75, handshakePassP95, handshakePassP99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.PassHandshakeTimesMS) > 0 {
			handshakePassP50 = Percentile(bucket.PassHandshakeTimesMS, 50)
			handshakePassP75 = Percentile(bucket.PassHandshakeTimesMS, 75)
			handshakePassP95 = Percentile(bucket.PassHandshakeTimesMS, 95)
			handshakePassP99 = Percentile(bucket.PassHandshakeTimesMS, 99)
		}
		handshakeFailP50, handshakeFailP75, handshakeFailP95, handshakeFailP99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.FailHandshakeTimesMS) > 0 {
			handshakeFailP50 = Percentile(bucket.FailHandshakeTimesMS, 50)
			handshakeFailP75 = Percentile(bucket.FailHandshakeTimesMS, 75)
			handshakeFailP95 = Percentile(bucket.FailHandshakeTimesMS, 95)
			handshakeFailP99 = Percentile(bucket.FailHandshakeTimesMS, 99)
		}
		messageP50, messageP75, messageP95, messageP99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.MessageTimesMS) > 0 {
			messageP50 = Percentile(bucket.MessageTimesMS, 50)
			messageP75 = Percentile(bucket.MessageTimesMS, 75)
			messageP95 = Percentile(bucket.MessageTimesMS, 95)
			messageP99 = Percentile(bucket.MessageTimesMS, 99)
		}
		messagePassP50, messagePassP75, messagePassP95, messagePassP99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.PassMessageTimesMS) > 0 {
			messagePassP50 = Percentile(bucket.PassMessageTimesMS, 50)
			messagePassP75 = Percentile(bucket.PassMessageTimesMS, 75)
			messagePassP95 = Percentile(bucket.PassMessageTimesMS, 95)
			messagePassP99 = Percentile(bucket.PassMessageTimesMS, 99)
		}
		messageFailP50, messageFailP75, messageFailP95, messageFailP99 := 0.0, 0.0, 0.0, 0.0
		if len(bucket.FailMessageTimesMS) > 0 {
			messageFailP50 = Percentile(bucket.FailMessageTimesMS, 50)
			messageFailP75 = Percentile(bucket.FailMessageTimesMS, 75)
			messageFailP95 = Percentile(bucket.FailMessageTimesMS, 95)
			messageFailP99 = Percentile(bucket.FailMessageTimesMS, 99)
		}
		history = append(history, domexec.HistorySnapshotPoint{
			Timestamp:        i,
			UserCount:        bucket.UserCount,
			ReqPerSec:        reqPerSec,
			FailuresPerSec:   failPerSec,
			P50:              p50,
			P75:              p75,
			P95:              p95,
			P99:              p99,
			PassP50:          passP50,
			PassP75:          passP75,
			PassP95:          passP95,
			PassP99:          passP99,
			FailP50:          failP50,
			FailP75:          failP75,
			FailP95:          failP95,
			FailP99:          failP99,
			HandshakeP50:     handshakeP50,
			HandshakeP75:     handshakeP75,
			HandshakeP95:     handshakeP95,
			HandshakeP99:     handshakeP99,
			HandshakePassP50: handshakePassP50,
			HandshakePassP75: handshakePassP75,
			HandshakePassP95: handshakePassP95,
			HandshakePassP99: handshakePassP99,
			HandshakeFailP50: handshakeFailP50,
			HandshakeFailP75: handshakeFailP75,
			HandshakeFailP95: handshakeFailP95,
			HandshakeFailP99: handshakeFailP99,
			MessageP50:       messageP50,
			MessageP75:       messageP75,
			MessageP95:       messageP95,
			MessageP99:       messageP99,
			MessagePassP50:   messagePassP50,
			MessagePassP75:   messagePassP75,
			MessagePassP95:   messagePassP95,
			MessagePassP99:   messagePassP99,
			MessageFailP50:   messageFailP50,
			MessageFailP75:   messageFailP75,
			MessageFailP95:   messageFailP95,
			MessageFailP99:   messageFailP99,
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
