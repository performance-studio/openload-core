package execution

import (
	"math"
	"sort"
	"testing"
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
