package autoscale

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// -- Controller ---------------------------------------------------------------

func TestNewController_Defaults(t *testing.T) {
	t.Parallel()
	c := NewController(100)
	assert.Equal(t, 100, c.Target)
	assert.Equal(t, 10, c.Floor) // 10% of target
	assert.Equal(t, 10, c.Step)  // 10% of target
	assert.Equal(t, 0.90, c.ScaleDownAt)
	assert.Equal(t, 0.75, c.ScaleUpBelow)
	assert.Equal(t, 5, c.Cooldown)
	assert.Equal(t, 100, c.Current(), "starts optimistic at target")
}

func TestNewController_SmallTarget_FloorAndStepClampToOne(t *testing.T) {
	t.Parallel()
	c := NewController(3)
	assert.Equal(t, 1, c.Floor)
	assert.Equal(t, 1, c.Step)
	assert.Equal(t, 3, c.Current())
}

func TestEnsureInit_ZeroTargetClampsToOne(t *testing.T) {
	t.Parallel()
	c := NewController(0)
	assert.Equal(t, 1, c.Target)
	assert.Equal(t, 1, c.Floor)
	assert.Equal(t, 1, c.Current())
}

func TestEnsureInit_FloorClampedToTarget(t *testing.T) {
	t.Parallel()
	c := &Controller{Target: 5, Floor: 50}
	assert.Equal(t, 5, c.Current())
	assert.Equal(t, 5, c.Floor, "floor cannot exceed target")
}

func TestEnsureInit_NegativeCooldownClampedToZero(t *testing.T) {
	t.Parallel()
	c := &Controller{Target: 10, Cooldown: -3}
	c.ensureInit()
	assert.Equal(t, 0, c.Cooldown)
}

func TestController_ScaleDownHalvesOnPressure(t *testing.T) {
	t.Parallel()
	c := &Controller{Target: 100, Floor: 1, Step: 10, ScaleDownAt: 0.9, ScaleUpBelow: 0.75}
	assert.Equal(t, 50, c.Next(0.95))
	assert.Equal(t, 25, c.Next(0.95))
}

func TestController_ScaleDownClampsToFloor(t *testing.T) {
	t.Parallel()
	c := &Controller{Target: 8, Floor: 3, Step: 1, ScaleDownAt: 0.9, ScaleUpBelow: 0.75}
	assert.Equal(t, 4, c.Next(1.0))
	assert.Equal(t, 3, c.Next(1.0), "8→4→3 clamps at floor, not 2")
	assert.Equal(t, 3, c.Next(1.0), "already at floor: no further scale-down")
}

func TestController_CooldownHoldsBeforeScaleUp(t *testing.T) {
	t.Parallel()
	c := &Controller{Target: 100, Floor: 1, Step: 10, ScaleDownAt: 0.9, ScaleUpBelow: 0.75, Cooldown: 2}
	assert.Equal(t, 50, c.Next(0.95)) // scale down, arms 2-tick cooldown
	assert.Equal(t, 50, c.Next(0.10)) // cooldown tick 1: hold
	assert.Equal(t, 50, c.Next(0.10)) // cooldown tick 2: hold
	assert.Equal(t, 60, c.Next(0.10)) // cooldown expired: probe up by Step
}

func TestController_ScaleUpClampsToTarget(t *testing.T) {
	t.Parallel()
	c := &Controller{Target: 12, Floor: 1, Step: 10, ScaleDownAt: 0.9, ScaleUpBelow: 0.75}
	assert.Equal(t, 6, c.Next(0.95)) // 12→6
	assert.Equal(t, 12, c.Next(0.10), "6+10=16 clamps to target 12")
}

func TestController_ScaleDownDuringCooldown(t *testing.T) {
	t.Parallel()
	// Pressure at/above ScaleDownAt must trigger a back-off even while cooling
	// down, because sustained pressure means the last cut was not enough.
	c := &Controller{Target: 100, Floor: 1, Step: 10, ScaleDownAt: 0.9, ScaleUpBelow: 0.75, Cooldown: 5}
	assert.Equal(t, 50, c.Next(0.95))
	assert.Equal(t, 25, c.Next(0.95), "second spike cuts again despite cooldown")
}

func TestController_HoldsInDeadband(t *testing.T) {
	t.Parallel()
	// Pressure between ScaleUpBelow and ScaleDownAt with no cooldown: hold steady.
	c := &Controller{Target: 100, Floor: 1, Step: 10, ScaleDownAt: 0.9, ScaleUpBelow: 0.75}
	assert.Equal(t, 50, c.Next(0.95)) // down to 50, cooldown 0 (unset)
	assert.Equal(t, 50, c.Next(0.80), "0.80 is in the deadband: hold")
}

// -- Run ----------------------------------------------------------------------

type fixedSampler struct{ p float64 }

func (f fixedSampler) Pressure() float64 { return f.p }

func TestRun_AppliesDecisionsThenStopsOnContextCancel(t *testing.T) {
	t.Parallel()
	ctrl := NewController(100)
	ctx, cancel := context.WithCancel(context.Background())

	var mu sync.Mutex
	var last int
	var calls int
	done := make(chan struct{})
	go func() {
		Run(ctx, ctrl, fixedSampler{p: 1.0}, time.Millisecond, func(w int) {
			mu.Lock()
			last = w
			calls++
			mu.Unlock()
		})
		close(done)
	}()

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return calls >= 3
	}, time.Second, time.Millisecond, "controller should tick under sustained pressure")

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after context cancel")
	}

	mu.Lock()
	defer mu.Unlock()
	assert.Less(t, last, 100, "sustained high pressure should have scaled below the ceiling")
	assert.GreaterOrEqual(t, last, ctrl.Floor)
}

func TestRun_DefaultsIntervalAndReturnsOnCancelledContext(t *testing.T) {
	t.Parallel()
	// interval <= 0 selects the 1s default; an already-cancelled context makes
	// Run return immediately via the ctx.Done branch without waiting a tick.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		Run(ctx, NewController(10), fixedSampler{p: 0}, 0, func(int) {})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run with cancelled context should return promptly")
	}
}

// -- MemorySampler ------------------------------------------------------------

// cpuTicker returns a read func whose cumulative CPU counters advance by
// gcDelta / totalDelta seconds on every call, so successive Pressure calls see a
// steady windowed GC fraction of gcDelta/totalDelta.
func cpuTicker(heap uint64, gcDelta, totalDelta float64) func() memReadout {
	var mu sync.Mutex
	var gc, total float64
	return func() memReadout {
		mu.Lock()
		defer mu.Unlock()
		gc += gcDelta
		total += totalDelta
		return memReadout{heapAlloc: heap, gcCPUSecs: gc, totalCPUSecs: total}
	}
}

func TestMemorySampler_HeapRatioDominates(t *testing.T) {
	t.Parallel()
	m := &MemorySampler{
		limitBytes: 1000,
		read:       cpuTicker(800, 0, 1),
	}
	m.Pressure() // prime the CPU window
	assert.InDelta(t, 0.8, m.Pressure(), 1e-9)
}

func TestMemorySampler_GCCPUFractionDominates(t *testing.T) {
	t.Parallel()
	m := &MemorySampler{
		limitBytes: 1000,
		read:       cpuTicker(100, 0.25, 1),
	}
	m.Pressure() // prime the CPU window
	// heap ratio 0.1 vs cpu ratio 0.25/0.5 = 0.5 → 0.5 wins.
	assert.InDelta(t, 0.5, m.Pressure(), 1e-9)
}

func TestMemorySampler_ZeroLimitUsesOnlyGCSignal(t *testing.T) {
	t.Parallel()
	m := &MemorySampler{
		limitBytes: 0,
		read:       cpuTicker(1<<40, 0.1, 1),
	}
	m.Pressure() // prime the CPU window
	assert.InDelta(t, 0.2, m.Pressure(), 1e-9, "huge heap ignored when limit is 0")
}

func TestMemorySampler_FirstCallHasNoGCSignal(t *testing.T) {
	t.Parallel()
	m := &MemorySampler{
		limitBytes: 1000,
		read:       cpuTicker(100, 0.5, 1),
	}
	// Nothing to difference against yet, so only the heap term contributes.
	assert.InDelta(t, 0.1, m.Pressure(), 1e-9)
}

// The regression this whole change exists for: a long-lived process whose
// cumulative GC fraction is high but whose *current* GC activity is nil must
// report no CPU pressure. The old cumulative MemStats.GCCPUFraction reported the
// lifetime average forever and could never fall back to zero.
func TestMemorySampler_IdleAfterHeavyHistoryReportsNoGCPressure(t *testing.T) {
	t.Parallel()
	gc, total := 400.0, 500.0 // 80% of all CPU ever burned was GC
	m := &MemorySampler{
		limitBytes: 1000,
		read: func() memReadout {
			total += 10 // 10s of CPU elapses, none of it GC
			return memReadout{heapAlloc: 100, gcCPUSecs: gc, totalCPUSecs: total}
		},
	}
	m.Pressure() // prime the CPU window
	assert.InDelta(t, 0.1, m.Pressure(), 1e-9, "only the heap term should remain")
}

func TestMemorySampler_PressureIsConcurrencySafe(t *testing.T) {
	t.Parallel()
	m := &MemorySampler{limitBytes: 1000, read: cpuTicker(500, 0.1, 1)}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				_ = m.Pressure()
			}
		}()
	}
	wg.Wait()
}

func TestNewMemorySampler_DefaultReadPathRuns(t *testing.T) {
	t.Parallel()
	// Exercises readRuntimeMem against the live runtime; the value is
	// non-negative and finite but otherwise environment-dependent.
	m := NewMemorySampler(1 << 30)
	p := m.Pressure()
	assert.GreaterOrEqual(t, p, 0.0)
	assert.False(t, math.IsInf(p, 1))
}

// -- DetectMemoryLimit --------------------------------------------------------

func TestDetectMemoryLimit_ReturnsConfiguredLimit(t *testing.T) {
	// Not parallel: mutates the process-wide soft memory limit.
	prev := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(prev)

	debug.SetMemoryLimit(2 << 30)
	assert.Equal(t, uint64(2<<30), DetectMemoryLimit())
}

func TestDetectMemoryLimit_UsesCgroupWhenGoLimitUnset(t *testing.T) {
	// Not parallel: mutates the process-wide soft memory limit and the
	// package-level cgroup path list.
	prev := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(prev)
	debug.SetMemoryLimit(math.MaxInt64) // "unset"

	path := filepath.Join(t.TempDir(), "memory.max")
	require.NoError(t, os.WriteFile(path, []byte("8589934592\n"), 0o600))

	prevPaths := cgroupMemoryLimitPaths
	cgroupMemoryLimitPaths = []string{path}
	defer func() { cgroupMemoryLimitPaths = prevPaths }()

	// 8 GiB container → 3/4 of it as the heap budget, not the 4 GiB default.
	assert.Equal(t, uint64(6<<30), DetectMemoryLimit())
}

func TestDetectMemoryLimit_FallsBackWhenNothingIsConfigured(t *testing.T) {
	// Not parallel: mutates the process-wide soft memory limit and the
	// package-level cgroup path list.
	prev := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(prev)
	debug.SetMemoryLimit(math.MaxInt64) // "unset"

	prevPaths := cgroupMemoryLimitPaths
	cgroupMemoryLimitPaths = []string{filepath.Join(t.TempDir(), "absent")}
	defer func() { cgroupMemoryLimitPaths = prevPaths }()

	assert.Equal(t, defaultMemoryLimitBytes, DetectMemoryLimit())
}

func TestCgroupMemoryLimit_IgnoresUnlimitedSentinels(t *testing.T) {
	// Not parallel: mutates the package-level cgroup path list.
	dir := t.TempDir()
	for name, content := range map[string]string{
		"v2-max":      "max\n",
		"v1-sentinel": "9223372036854771712\n",
		"empty":       "\n",
		"unparseable": "not-a-number\n",
		"zero":        "0\n",
	} {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		prevPaths := cgroupMemoryLimitPaths
		cgroupMemoryLimitPaths = []string{path}
		_, ok := cgroupMemoryLimit()
		cgroupMemoryLimitPaths = prevPaths

		assert.False(t, ok, "%s should not be read as a real limit", name)
	}
}
