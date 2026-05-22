package execution

import (
	"math"
	"slices"
	"sync"
	"testing"

	domexec "openload-backend/internal/domain/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreferredLatencyTimes_MessageFirst(t *testing.T) {
	t.Parallel()
	msg := []float64{1, 2, 3}
	hs := []float64{4, 5, 6}
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(msg, hs, resp)
	assert.True(t, len(got) > 0 && &got[0] == &msg[0], "expected message slice to be returned when non-empty")
}

func TestPreferredLatencyTimes_HandshakeFallback(t *testing.T) {
	t.Parallel()
	hs := []float64{4, 5, 6}
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(nil, hs, resp)
	assert.True(t, len(got) > 0 && &got[0] == &hs[0], "expected handshake slice when message is empty")
}

func TestPreferredLatencyTimes_ResponseFallback(t *testing.T) {
	t.Parallel()
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(nil, nil, resp)
	assert.True(t, len(got) > 0 && &got[0] == &resp[0], "expected response slice when message and handshake are empty")
}

func TestPreferredLatencyTimes_AllEmpty(t *testing.T) {
	t.Parallel()
	assert.Nil(t, PreferredLatencyTimes(nil, nil, nil))
}

func TestPreferredLatencyTimes_EmptyMessageSkipped(t *testing.T) {
	t.Parallel()
	msg := []float64{}
	hs := []float64{10}
	got := PreferredLatencyTimes(msg, hs, nil)
	assert.Equal(t, []float64{10}, got, "empty message should fall through to handshake")
}

func TestPreferredLatencyTimes_EmptyHandshakeSkipped(t *testing.T) {
	t.Parallel()
	resp := []float64{42}
	got := PreferredLatencyTimes(nil, []float64{}, resp)
	assert.Equal(t, []float64{42}, got, "empty handshake should fall through to response")
}

func TestReservoir_FillPhase(t *testing.T) {
	t.Parallel()
	r := NewReservoir(5)
	for i := 1; i <= 5; i++ {
		r.Add(float64(i))
	}
	buf := r.Data()
	require.Len(t, buf, 5)
	for i, v := range buf {
		assert.Equalf(t, float64(i+1), v, "buf[%d]", i)
	}
}

func TestReservoir_DoesNotExceedMaxSize(t *testing.T) {
	t.Parallel()
	const max = 100
	r := NewReservoir(max)
	for i := 1; i <= 10_000; i++ {
		r.Add(float64(i))
	}
	assert.Len(t, r.Data(), max)
}

func TestReservoir_AllValuesInRange(t *testing.T) {
	t.Parallel()
	const max = 50
	r := NewReservoir(max)
	for i := 1; i <= 1000; i++ {
		r.Add(float64(i))
	}
	for _, v := range r.Data() {
		assert.GreaterOrEqual(t, v, float64(1))
		assert.LessOrEqual(t, v, float64(1000))
	}
}

func TestReservoir_ApproximateUniformDistribution(t *testing.T) {
	t.Parallel()
	const N = 10_000
	const max = 1_000
	r := NewReservoir(max)
	for i := 1; i <= N; i++ {
		r.Add(float64(i))
	}
	buf := r.Data()
	sum := 0.0
	for _, v := range buf {
		sum += v
	}
	mean := sum / float64(len(buf))
	expected := float64(N+1) / 2
	assert.InDelta(t, expected, mean, expected*0.10, "reservoir mean deviates >10%% from expected")
}

func TestReservoir_SingleElement(t *testing.T) {
	t.Parallel()
	r := NewReservoir(10)
	r.Add(99.9)
	buf := r.Data()
	assert.Equal(t, []float64{99.9}, buf)
}

func TestReservoir_MaxSizeOne(t *testing.T) {
	t.Parallel()
	r := NewReservoir(1)
	for i := 1; i <= 100; i++ {
		r.Add(float64(i))
	}
	assert.Len(t, r.Data(), 1)
}

func TestPercentile_Empty(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(0), Percentile(nil, 99))
}

func TestPercentile_Single(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(42), Percentile([]float64{42}, 99))
}

func TestPercentile_P50(t *testing.T) {
	t.Parallel()
	data := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	p50 := Percentile(data, 50)
	assert.GreaterOrEqual(t, p50, float64(4))
	assert.LessOrEqual(t, p50, float64(6))
}

func TestPercentile_P100(t *testing.T) {
	t.Parallel()
	data := []float64{3, 1, 4, 1, 5, 9, 2, 6}
	sorted := append([]float64(nil), data...)
	slices.Sort(sorted)
	assert.Equal(t, sorted[len(sorted)-1], Percentile(data, 100))
}

func TestBuildSnapshot_EmptyInputs(t *testing.T) {
	t.Parallel()
	snap := BuildSnapshot(0, 0, nil, nil)
	assert.EqualValues(t, 0, snap.TotalRequests)
	assert.EqualValues(t, 0, snap.TotalFailures)
	assert.Empty(t, snap.Routes)
	assert.Empty(t, snap.History)
}

func TestBuildSnapshot_RouteP99_UsesPreferredTimes(t *testing.T) {
	t.Parallel()
	routes := []RouteSnapshotInput{
		{
			Method:          "WS",
			Path:            "/ws",
			Requests:        10,
			Failures:        1,
			ResponseTimesMS: []float64{500, 600, 700},
			MessageTimesMS:  []float64{10, 20, 30},
		},
	}
	snap := BuildSnapshot(5, 60, routes, nil)
	require.Len(t, snap.Routes, 1)
	assert.LessOrEqual(t, snap.Routes[0].P99, float64(100), "P99 should use message times (~30ms)")
	assert.EqualValues(t, 0, snap.Routes[0].HandshakeCount)
	assert.EqualValues(t, 3, snap.Routes[0].MessageCount)
}

func TestBuildSnapshot_RouteP99_HandshakeTimesExposed(t *testing.T) {
	t.Parallel()
	routes := []RouteSnapshotInput{
		{
			Method:           "WS",
			Path:             "/ws",
			Requests:         5,
			HandshakeTimesMS: []float64{100, 200, 300},
		},
	}
	snap := BuildSnapshot(5, 60, routes, nil)
	assert.NotZero(t, snap.Routes[0].HandshakeP99, "HandshakeP99 should be non-zero when handshake times are present")
	assert.EqualValues(t, 3, snap.Routes[0].HandshakeCount)
}

func TestBuildSnapshot_TotalsAccumulate(t *testing.T) {
	t.Parallel()
	routes := []RouteSnapshotInput{
		{Method: "GET", Path: "/a", Requests: 100, Failures: 5},
		{Method: "GET", Path: "/b", Requests: 200, Failures: 10},
	}
	snap := BuildSnapshot(10, 60, routes, nil)
	assert.EqualValues(t, 300, snap.TotalRequests)
	assert.EqualValues(t, 15, snap.TotalFailures)
}

func TestBuildSnapshot_HistoryBucket_PreferredTimesUsed(t *testing.T) {
	t.Parallel()
	buckets := map[int]*HistoryBucketInput{
		1: {
			Requests:        10,
			Failures:        1,
			ResponseTimesMS: []float64{500},
			MessageTimesMS:  []float64{50},
		},
	}
	snap := BuildSnapshot(0, 60, nil, buckets)
	require.Len(t, snap.History, 1)
	assert.LessOrEqual(t, snap.History[0].P99, float64(200), "history P99 should use message times (~50ms)")
}

func TestBuildSnapshot_HistoryBucket_HandshakePercentilesSet(t *testing.T) {
	t.Parallel()
	buckets := map[int]*HistoryBucketInput{
		1: {
			Requests:         5,
			HandshakeTimesMS: []float64{100, 200, 300, 400, 500},
		},
	}
	snap := BuildSnapshot(0, 60, nil, buckets)
	h := snap.History[0]
	assert.NotZero(t, h.HandshakeP99)
	assert.NotZero(t, h.HandshakeP50)
}

func TestBuildSnapshot_RouteHTTP_FallsBackToResponseTimes(t *testing.T) {
	t.Parallel()
	routes := []RouteSnapshotInput{
		{
			Method:          "GET",
			Path:            "/api",
			Requests:        3,
			ResponseTimesMS: []float64{100, 200, 300},
		},
	}
	snap := BuildSnapshot(5, 60, routes, nil)
	assert.GreaterOrEqual(t, snap.Routes[0].P99, float64(250), "HTTP P99 should use response times (~300ms)")
}

func TestBuildSnapshot_DoesNotMutateInputSlices(t *testing.T) {
	t.Parallel()
	times := []float64{30, 10, 20}
	original := append([]float64(nil), times...)
	routes := []RouteSnapshotInput{
		{Method: "GET", Path: "/", Requests: 3, ResponseTimesMS: times},
	}
	BuildSnapshot(1, 60, routes, nil)
	assert.Equal(t, original, times, "input slice mutated")
}

func TestReservoir_MutexGuardedConcurrency(t *testing.T) {
	t.Parallel()
	const goroutines = 50
	const addsPerGoroutine = 200
	const maxSize = 100

	r := NewReservoir(maxSize)
	var mu sync.Mutex
	var wg sync.WaitGroup

	wg.Add(goroutines)
	for i := range goroutines {
		go func(base int) {
			defer wg.Done()
			for j := range addsPerGoroutine {
				mu.Lock()
				r.Add(float64(base*addsPerGoroutine + j))
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()

	assert.Len(t, r.Data(), maxSize)
	for _, v := range r.Data() {
		assert.GreaterOrEqual(t, v, float64(0))
		assert.Less(t, v, float64(goroutines*addsPerGoroutine))
	}
}

// Ensure domexec import is used for RouteResult type in cross-package compilation check.
var _ domexec.RouteResult

// Ensure math import is used.
var _ = math.Abs
