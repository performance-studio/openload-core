package autoscale

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCPU drives the sampler from a scripted sequence of cumulative readings.
type fakeCPU struct {
	values []float64
	pos    int
	ok     bool
}

func (f *fakeCPU) read() (float64, bool) {
	if !f.ok {
		return 0, false
	}
	v := f.values[min(f.pos, len(f.values)-1)]
	f.pos++
	return v, true
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestCPUSampler_NoQuotaReportsNoPressure(t *testing.T) {
	// An unknown limit must not read as a breached one, or the master would
	// permanently refuse load on a perfectly idle machine.
	s := &CPUSampler{quotaCores: 0, read: (&fakeCPU{values: []float64{0, 100}, ok: true}).read}

	assert.Zero(t, s.Pressure())
}

func TestCPUSampler_FirstSampleIsNeutral(t *testing.T) {
	// Nothing to difference against yet; claiming pressure would have the
	// master decline the first run after every boot.
	s := &CPUSampler{quotaCores: 2, read: (&fakeCPU{values: []float64{5}, ok: true}).read}

	assert.Zero(t, s.Pressure())
}

func TestCPUSampler_FullQuotaUsageIsOnePressure(t *testing.T) {
	fake := &fakeCPU{values: []float64{0, 0}, ok: true}
	s := &CPUSampler{quotaCores: 2, read: fake.read}

	require.Zero(t, s.Pressure()) // prime

	// Simulate 2 CPU-seconds consumed over 1 wall second against a 2-core quota.
	s.mu.Lock()
	s.prevAt = time.Now().Add(-time.Second)
	s.prevUsage = 0
	s.mu.Unlock()
	fake.values = []float64{2}
	fake.pos = 0

	assert.InDelta(t, 1.0, s.Pressure(), 0.05)
}

func TestCPUSampler_HalfQuotaUsageIsHalfPressure(t *testing.T) {
	fake := &fakeCPU{values: []float64{0}, ok: true}
	s := &CPUSampler{quotaCores: 4, read: fake.read}
	require.Zero(t, s.Pressure())

	s.mu.Lock()
	s.prevAt = time.Now().Add(-time.Second)
	s.prevUsage = 0
	s.mu.Unlock()
	fake.values = []float64{2}
	fake.pos = 0

	assert.InDelta(t, 0.5, s.Pressure(), 0.05)
}

func TestCPUSampler_UnreadableCgroupIsNeutral(t *testing.T) {
	s := &CPUSampler{quotaCores: 2, read: (&fakeCPU{ok: false}).read}

	assert.Zero(t, s.Pressure())
}

func TestCPUSampler_CounterResetDoesNotReportNonsense(t *testing.T) {
	fake := &fakeCPU{values: []float64{100}, ok: true}
	s := &CPUSampler{quotaCores: 2, read: fake.read}
	require.Zero(t, s.Pressure())

	// Cumulative counter goes backwards (cgroup replaced under us).
	fake.values = []float64{1}
	fake.pos = 0

	assert.Zero(t, s.Pressure())
}

func TestCombinedSampler_ReportsWorstSignal(t *testing.T) {
	// Max, not mean: a process out of CPU is in trouble whether or not its
	// heap is healthy, and averaging would let the healthy dimension mask it.
	combined := NewCombinedSampler(constSampler(0.2), constSampler(0.97), constSampler(0.5))

	assert.Equal(t, 0.97, combined.Pressure())
}

func TestCombinedSampler_SkipsNilAndEmpty(t *testing.T) {
	assert.Zero(t, NewCombinedSampler().Pressure())
	assert.Equal(t, 0.3, NewCombinedSampler(nil, constSampler(0.3)).Pressure())
}

type constSampler float64

func (c constSampler) Pressure() float64 { return float64(c) }

func TestNewResourceSampler_IsUsableOnAnyHost(t *testing.T) {
	// Must not panic or block on hosts with no cgroup files (developer laptops,
	// macOS CI). Pressure is whatever the memory signal reports.
	s := NewResourceSampler()

	assert.GreaterOrEqual(t, s.Pressure(), 0.0)
}

func TestDetectCPUQuota_NeverReportsNegative(t *testing.T) {
	quota, ok := DetectCPUQuota()

	if ok {
		assert.Greater(t, quota, 0.0)
	} else {
		assert.Zero(t, quota)
	}
}
