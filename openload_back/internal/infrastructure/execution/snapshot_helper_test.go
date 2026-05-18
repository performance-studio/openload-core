package execution

import (
	"math"
	"sort"
	"testing"

	domexec "openload-backend/internal/domain/execution"
)

// ── PreferredLatencyTimes ─────────────────────────────────────────────────────

func TestPreferredLatencyTimes_MessageFirst(t *testing.T) {
	msg := []float64{1, 2, 3}
	hs := []float64{4, 5, 6}
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(msg, hs, resp)
	if &got[0] != &msg[0] {
		t.Error("expected message slice to be returned when non-empty")
	}
}

func TestPreferredLatencyTimes_HandshakeFallback(t *testing.T) {
	hs := []float64{4, 5, 6}
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(nil, hs, resp)
	if &got[0] != &hs[0] {
		t.Error("expected handshake slice when message is empty")
	}
}

func TestPreferredLatencyTimes_ResponseFallback(t *testing.T) {
	resp := []float64{7, 8, 9}
	got := PreferredLatencyTimes(nil, nil, resp)
	if &got[0] != &resp[0] {
		t.Error("expected response slice when message and handshake are empty")
	}
}

func TestPreferredLatencyTimes_AllEmpty(t *testing.T) {
	got := PreferredLatencyTimes(nil, nil, nil)
	if got != nil {
		t.Errorf("all empty: want nil, got %v", got)
	}
}

func TestPreferredLatencyTimes_EmptyMessageSkipped(t *testing.T) {
	msg := []float64{}
	hs := []float64{10}
	got := PreferredLatencyTimes(msg, hs, nil)
	if len(got) != 1 || got[0] != 10 {
		t.Errorf("empty message should fall through to handshake, got %v", got)
	}
}

func TestPreferredLatencyTimes_EmptyHandshakeSkipped(t *testing.T) {
	resp := []float64{42}
	got := PreferredLatencyTimes(nil, []float64{}, resp)
	if len(got) != 1 || got[0] != 42 {
		t.Errorf("empty handshake should fall through to response, got %v", got)
	}
}

// ── ReservoirSample ───────────────────────────────────────────────────────────

func TestReservoirSample_FillPhase(t *testing.T) {
	var buf []float64
	for i := 1; i <= 5; i++ {
		buf = ReservoirSample(buf, float64(i), i, 5)
	}
	if len(buf) != 5 {
		t.Errorf("fill phase: want len 5, got %d", len(buf))
	}
	for i, v := range buf {
		if v != float64(i+1) {
			t.Errorf("fill phase buf[%d] = %v, want %v", i, v, float64(i+1))
		}
	}
}

func TestReservoirSample_DoesNotExceedMaxSize(t *testing.T) {
	const max = 100
	var buf []float64
	for i := 1; i <= 10_000; i++ {
		buf = ReservoirSample(buf, float64(i), i, max)
	}
	if len(buf) != max {
		t.Errorf("reservoir exceeded max: want %d, got %d", max, len(buf))
	}
}

func TestReservoirSample_AllValuesInRange(t *testing.T) {
	const max = 50
	var buf []float64
	for i := 1; i <= 1000; i++ {
		buf = ReservoirSample(buf, float64(i), i, max)
	}
	for _, v := range buf {
		if v < 1 || v > 1000 {
			t.Errorf("reservoir contains out-of-range value %v", v)
		}
	}
}

func TestReservoirSample_ApproximateUniformDistribution(t *testing.T) {
	// With N=10000 inputs and reservoir size 1000, the mean of sampled values
	// should be close to 5000.5 (midpoint). Allow 10% relative error.
	const N = 10_000
	const max = 1_000
	var buf []float64
	for i := 1; i <= N; i++ {
		buf = ReservoirSample(buf, float64(i), i, max)
	}

	sum := 0.0
	for _, v := range buf {
		sum += v
	}
	mean := sum / float64(len(buf))
	expected := float64(N+1) / 2
	tolerance := expected * 0.10

	if math.Abs(mean-expected) > tolerance {
		t.Errorf("reservoir mean %v deviates >10%% from expected %v", mean, expected)
	}
}

func TestReservoirSample_SingleElement(t *testing.T) {
	buf := ReservoirSample(nil, 99.9, 1, 10)
	if len(buf) != 1 || buf[0] != 99.9 {
		t.Errorf("single sample: want [99.9], got %v", buf)
	}
}

func TestReservoirSample_MaxSizeOne(t *testing.T) {
	var buf []float64
	for i := 1; i <= 100; i++ {
		buf = ReservoirSample(buf, float64(i), i, 1)
	}
	if len(buf) != 1 {
		t.Errorf("max=1 reservoir should always have exactly 1 element, got %d", len(buf))
	}
}

// ── Percentile (regression guard) ────────────────────────────────────────────

func TestPercentile_Empty(t *testing.T) {
	if v := Percentile(nil, 99); v != 0 {
		t.Errorf("empty: want 0, got %v", v)
	}
}

func TestPercentile_Single(t *testing.T) {
	if v := Percentile([]float64{42}, 99); v != 42 {
		t.Errorf("single: want 42, got %v", v)
	}
}

func TestPercentile_P50(t *testing.T) {
	data := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	p50 := Percentile(data, 50)
	if p50 < 4 || p50 > 6 {
		t.Errorf("P50 of 1-10 want ~5, got %v", p50)
	}
}

func TestPercentile_P100(t *testing.T) {
	data := []float64{3, 1, 4, 1, 5, 9, 2, 6}
	sorted := append([]float64(nil), data...)
	sort.Float64s(sorted)
	p100 := Percentile(data, 100)
	if p100 != sorted[len(sorted)-1] {
		t.Errorf("P100 want %v, got %v", sorted[len(sorted)-1], p100)
	}
}

// ── BuildSnapshot ─────────────────────────────────────────────────────────────

func TestBuildSnapshot_EmptyInputs(t *testing.T) {
	// elapsed=0, durationSec=0 → maxTS=0, so no history points are generated.
	snap := BuildSnapshot(0, 0, nil, nil)
	if snap.TotalRequests != 0 || snap.TotalFailures != 0 {
		t.Errorf("empty snapshot: want 0 requests/failures, got %d/%d", snap.TotalRequests, snap.TotalFailures)
	}
	if len(snap.Routes) != 0 || len(snap.History) != 0 {
		t.Errorf("empty snapshot: expected no routes or history, got routes=%d history=%d", len(snap.Routes), len(snap.History))
	}
}

func TestBuildSnapshot_RouteP99_UsesPreferredTimes(t *testing.T) {
	// Message times should be preferred over response times for the live P99.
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
	if len(snap.Routes) != 1 {
		t.Fatalf("expected 1 route, got %d", len(snap.Routes))
	}
	// P99 should reflect message times (~30ms), not response times (~700ms)
	if snap.Routes[0].P99 > 100 {
		t.Errorf("P99 should use message times (~30ms), got %.1f", snap.Routes[0].P99)
	}
	if snap.Routes[0].HandshakeCount != 0 {
		t.Errorf("handshake count should be 0 when no handshake times, got %d", snap.Routes[0].HandshakeCount)
	}
	if snap.Routes[0].MessageCount != 3 {
		t.Errorf("message count want 3, got %d", snap.Routes[0].MessageCount)
	}
}

func TestBuildSnapshot_RouteP99_HandshakeTimesExposed(t *testing.T) {
	routes := []RouteSnapshotInput{
		{
			Method:           "WS",
			Path:             "/ws",
			Requests:         5,
			HandshakeTimesMS: []float64{100, 200, 300},
		},
	}
	snap := BuildSnapshot(5, 60, routes, nil)
	if snap.Routes[0].HandshakeP99 == 0 {
		t.Error("HandshakeP99 should be non-zero when handshake times are present")
	}
	if snap.Routes[0].HandshakeCount != 3 {
		t.Errorf("HandshakeCount want 3, got %d", snap.Routes[0].HandshakeCount)
	}
}

func TestBuildSnapshot_TotalsAccumulate(t *testing.T) {
	routes := []RouteSnapshotInput{
		{Method: "GET", Path: "/a", Requests: 100, Failures: 5},
		{Method: "GET", Path: "/b", Requests: 200, Failures: 10},
	}
	snap := BuildSnapshot(10, 60, routes, nil)
	if snap.TotalRequests != 300 {
		t.Errorf("TotalRequests want 300, got %d", snap.TotalRequests)
	}
	if snap.TotalFailures != 15 {
		t.Errorf("TotalFailures want 15, got %d", snap.TotalFailures)
	}
}

func TestBuildSnapshot_HistoryBucket_PreferredTimesUsed(t *testing.T) {
	// elapsed=0 → maxTS=min(1,60)=1, so only bucket[1] is emitted.
	buckets := map[int]*HistoryBucketInput{
		1: {
			Requests:        10,
			Failures:        1,
			ResponseTimesMS: []float64{500},
			MessageTimesMS:  []float64{50},
		},
	}
	snap := BuildSnapshot(0, 60, nil, buckets)
	if len(snap.History) != 1 {
		t.Fatalf("expected 1 history point, got %d", len(snap.History))
	}
	h := snap.History[0]
	// P99 should be from message times (~50ms), not response times (~500ms)
	if h.P99 > 200 {
		t.Errorf("history P99 should use message times (~50ms), got %.1f", h.P99)
	}
}

func TestBuildSnapshot_HistoryBucket_HandshakePercentilesSet(t *testing.T) {
	buckets := map[int]*HistoryBucketInput{
		1: {
			Requests:         5,
			HandshakeTimesMS: []float64{100, 200, 300, 400, 500},
		},
	}
	snap := BuildSnapshot(0, 60, nil, buckets)
	h := snap.History[0]
	if h.HandshakeP99 == 0 {
		t.Error("HandshakeP99 should be non-zero")
	}
	if h.HandshakeP50 == 0 {
		t.Error("HandshakeP50 should be non-zero")
	}
}

func TestBuildSnapshot_RouteHTTP_FallsBackToResponseTimes(t *testing.T) {
	// HTTP routes have no message/handshake times; response times must be used.
	routes := []RouteSnapshotInput{
		{
			Method:          "GET",
			Path:            "/api",
			Requests:        3,
			ResponseTimesMS: []float64{100, 200, 300},
		},
	}
	snap := BuildSnapshot(5, 60, routes, nil)
	if snap.Routes[0].P99 < 250 {
		t.Errorf("HTTP P99 should use response times (~300ms), got %.1f", snap.Routes[0].P99)
	}
}

// Verify BuildSnapshot does not mutate the caller's slices (Percentile copies internally).
func TestBuildSnapshot_DoesNotMutateInputSlices(t *testing.T) {
	times := []float64{30, 10, 20}
	original := append([]float64(nil), times...)
	routes := []RouteSnapshotInput{
		{Method: "GET", Path: "/", Requests: 3, ResponseTimesMS: times},
	}
	BuildSnapshot(1, 60, routes, nil)
	for i, v := range times {
		if v != original[i] {
			t.Errorf("input slice mutated at index %d: want %v, got %v", i, original[i], v)
		}
	}
}

// Ensure domexec import is used for RouteResult type in cross-package compilation check.
var _ domexec.RouteResult
