// Package autoscale provides an adaptive, closed-loop worker-count controller
// for RPS load tests.
//
// RPS mode is closed-loop: a fixed ceiling of workers each park on a rate
// limiter and then issue a blocking request. Sizing that ceiling to the target
// RPS lets the run reach its target as long as latency stays low, but a large
// user-requested ceiling (MaxConcurrency) can drive the load generator itself
// into memory/CPU exhaustion — at which point measurements become meaningless.
//
// Rather than hard-capping the ceiling, the controller here seeks the requested
// ceiling but backs off (additive-increase / multiplicative-decrease) whenever
// a Sampler reports resource pressure, then slowly probes back up once pressure
// subsides. The generator therefore chases the user's target when it can and
// self-throttles when it cannot, instead of thrashing or OOM-ing.
package autoscale

import (
	"context"
	"math"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sampler reports current resource pressure in [0, 1+], where 0 is idle and a
// value >= 1.0 means a configured limit has been reached or exceeded.
// Implementations must be safe for concurrent use.
type Sampler interface {
	Pressure() float64
}

// Controller implements additive-increase / multiplicative-decrease (AIMD)
// control of a worker count. It seeks Target workers but halves toward Floor
// whenever the sampler reports pressure at or above ScaleDownAt, then — after a
// Cooldown — probes back upward by Step per interval while pressure stays below
// ScaleUpBelow.
//
// A Controller starts at Target on first use (optimistic: try to honor the
// user's request, then retreat only under real pressure). It is not safe for
// concurrent Next calls; drive it from a single goroutine (see Run).
type Controller struct {
	Target       int     // desired ceiling (user-requested)
	Floor        int     // never scale below this (>= 1)
	ScaleUpBelow float64 // probe upward only when pressure < this
	ScaleDownAt  float64 // back off when pressure >= this
	Step         int     // additive increase per interval (>= 1)
	Cooldown     int     // intervals to hold after a scale-down before probing up

	current     int
	cooldown    int
	initialized bool
}

// NewController returns a Controller seeded with sensible defaults for the given
// target ceiling: a Floor of ~10% (min 1), a Step of ~10% (min 1), scale-down at
// 90% pressure, upward probing below 75%, and a 5-interval cooldown after a
// back-off.
func NewController(target int) *Controller {
	c := &Controller{Target: target, Cooldown: 5}
	c.ensureInit()
	return c
}

func (c *Controller) ensureInit() {
	if c.initialized {
		return
	}
	if c.Target < 1 {
		c.Target = 1
	}
	if c.Floor < 1 {
		c.Floor = c.Target / 10
		if c.Floor < 1 {
			c.Floor = 1
		}
	}
	if c.Floor > c.Target {
		c.Floor = c.Target
	}
	if c.ScaleDownAt <= 0 {
		c.ScaleDownAt = 0.90
	}
	if c.ScaleUpBelow <= 0 {
		c.ScaleUpBelow = 0.75
	}
	if c.Step < 1 {
		c.Step = c.Target / 10
		if c.Step < 1 {
			c.Step = 1
		}
	}
	if c.Cooldown < 0 {
		c.Cooldown = 0
	}
	c.current = c.Target
	c.initialized = true
}

// Current returns the worker count the controller last decided (its Target
// before the first Next call).
func (c *Controller) Current() int {
	c.ensureInit()
	return c.current
}

// Next folds one pressure reading into the controller and returns the new
// desired worker count. Pressure at or above ScaleDownAt always triggers a
// back-off (even during cooldown); otherwise the controller holds while cooling
// down, then probes upward toward Target while pressure is below ScaleUpBelow.
func (c *Controller) Next(pressure float64) int {
	c.ensureInit()
	switch {
	case pressure >= c.ScaleDownAt && c.current > c.Floor:
		c.current /= 2
		if c.current < c.Floor {
			c.current = c.Floor
		}
		c.cooldown = c.Cooldown
	case c.cooldown > 0:
		c.cooldown--
	case pressure < c.ScaleUpBelow && c.current < c.Target:
		c.current += c.Step
		if c.current > c.Target {
			c.current = c.Target
		}
	}
	return c.current
}

// Run drives ctrl on a fixed interval, sampling pressure each tick and reporting
// the newly decided worker count via apply. It blocks until ctx is done. An
// interval <= 0 defaults to one second. apply is called synchronously on the
// loop goroutine, so it must not block for long.
func Run(ctx context.Context, ctrl *Controller, sampler Sampler, interval time.Duration, apply func(workers int)) {
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			apply(ctrl.Next(sampler.Pressure()))
		}
	}
}

// gcCPUFractionFullPressure is the fraction of total CPU time spent in GC that
// the sampler treats as full (1.0) pressure. Sustained GC above ~50% CPU means
// the generator is memory-thrashing and cannot produce trustworthy load.
const gcCPUFractionFullPressure = 0.5

// defaultMemoryLimitBytes is the last-resort soft heap limit, used only when
// neither GOMEMLIMIT nor a cgroup memory limit can be read.
const defaultMemoryLimitBytes uint64 = 4 << 30 // 4 GiB

// cgroupHeapFraction is the share of a detected container memory limit treated
// as the heap budget. The remainder covers goroutine stacks, the runtime's own
// bookkeeping and non-Go allocations, none of which the heap-ratio signal sees.
const cgroupHeapFraction = 3.0 / 4.0

// Metrics read every sampling interval. These come from runtime/metrics rather
// than runtime.ReadMemStats, which stops the world — an unacceptable cost once
// per interval on a generator carrying a multi-GB heap and tens of thousands of
// goroutines.
const (
	heapObjectsMetric = "/memory/classes/heap/objects:bytes"
	gcCPUMetric       = "/cpu/classes/gc/total:cpu-seconds"
	totalCPUMetric    = "/cpu/classes/total:cpu-seconds"
)

type memReadout struct {
	heapAlloc uint64
	// Cumulative process-lifetime CPU seconds. Pressure differentiates these
	// between calls; it never uses their absolute values.
	gcCPUSecs    float64
	totalCPUSecs float64
}

// MemorySampler reports pressure as the greater of two portable signals: live
// heap relative to a soft limit, and the GC's share of CPU over the last
// sampling interval relative to a saturation threshold. Both come from
// runtime/metrics, so it works on every platform without cgo.
//
// The GC signal is deliberately a *windowed rate*. It previously used
// runtime.MemStats.GCCPUFraction, which is cumulative over the whole process
// lifetime: on a long-lived generator that has already served hundreds of runs,
// any current burst of GC activity is averaged into insignificance and the
// signal reads ~0 no matter how hard the process is thrashing.
type MemorySampler struct {
	limitBytes uint64
	read       func() memReadout

	mu           sync.Mutex
	prevGCSecs   float64
	prevTotalSec float64
	primed       bool
}

// NewMemorySampler returns a MemorySampler measuring heap usage against
// limitBytes. A limitBytes of 0 disables the heap-ratio signal (leaving only the
// GC-CPU signal).
func NewMemorySampler(limitBytes uint64) *MemorySampler {
	return &MemorySampler{limitBytes: limitBytes, read: readRuntimeMem}
}

// Pressure returns max(heapAlloc/limit, intervalGCCPUFraction/saturation).
//
// The GC term is zero on the first call, which has no previous sample to
// difference against.
func (m *MemorySampler) Pressure() float64 {
	// The sample is taken under the lock so that concurrent callers cannot
	// interleave a read with another's counter update and difference against the
	// wrong baseline. metrics.Read costs microseconds and runs once per interval.
	m.mu.Lock()
	r := m.read()
	deltaGC := r.gcCPUSecs - m.prevGCSecs
	deltaTotal := r.totalCPUSecs - m.prevTotalSec
	primed := m.primed
	m.prevGCSecs = r.gcCPUSecs
	m.prevTotalSec = r.totalCPUSecs
	m.primed = true
	m.mu.Unlock()

	var memRatio float64
	if m.limitBytes > 0 {
		memRatio = float64(r.heapAlloc) / float64(m.limitBytes)
	}

	var cpuRatio float64
	if primed && deltaTotal > 0 && deltaGC > 0 {
		cpuRatio = (deltaGC / deltaTotal) / gcCPUFractionFullPressure
	}

	return math.Max(memRatio, cpuRatio)
}

func readRuntimeMem() memReadout {
	samples := []metrics.Sample{
		{Name: heapObjectsMetric},
		{Name: gcCPUMetric},
		{Name: totalCPUMetric},
	}
	metrics.Read(samples)

	var out memReadout
	if samples[0].Value.Kind() == metrics.KindUint64 {
		out.heapAlloc = samples[0].Value.Uint64()
	}
	if samples[1].Value.Kind() == metrics.KindFloat64 {
		out.gcCPUSecs = samples[1].Value.Float64()
	}
	if samples[2].Value.Kind() == metrics.KindFloat64 {
		out.totalCPUSecs = samples[2].Value.Float64()
	}
	return out
}

// DetectMemoryLimit returns the heap budget to measure pressure against, in
// descending order of authority:
//
//  1. GOMEMLIMIT / debug.SetMemoryLimit, when one is configured;
//  2. cgroupHeapFraction of the container's cgroup memory limit;
//  3. defaultMemoryLimitBytes.
//
// The cgroup step matters: relying on GOMEMLIMIT alone means an operator who
// never sets it gets a hardcoded 4 GiB regardless of the container's real limit.
// An 8 GiB pod then reports 0.75 pressure at a perfectly healthy 3 GB heap and
// the controller throttles the load it was asked to generate.
func DetectMemoryLimit() uint64 {
	if lim := debug.SetMemoryLimit(-1); lim > 0 && lim < math.MaxInt64 {
		return uint64(lim)
	}
	if lim, ok := cgroupMemoryLimit(); ok {
		return uint64(float64(lim) * cgroupHeapFraction)
	}
	return defaultMemoryLimitBytes
}

// cgroupMemoryLimitPaths lists the cgroup v2 and v1 memory-limit files, in that
// order. Both report "no limit" in their own way: v2 with the literal "max",
// v1 with a sentinel close to MaxInt64.
var cgroupMemoryLimitPaths = []string{
	"/sys/fs/cgroup/memory.max",
	"/sys/fs/cgroup/memory/memory.limit_in_bytes",
}

// cgroupMemoryLimit reads the container's memory limit in bytes. It returns
// false when no limit is configured or the files are unreadable (non-Linux
// hosts, cgroup namespace not mounted).
func cgroupMemoryLimit() (uint64, bool) {
	for _, path := range cgroupMemoryLimitPaths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(raw))
		if text == "" || text == "max" {
			continue
		}
		lim, err := strconv.ParseUint(text, 10, 64)
		if err != nil || lim == 0 {
			continue
		}
		// v1 encodes "unlimited" as a huge sentinel (typically PageSize-aligned
		// MaxInt64). Anything at or above 2^60 is not a real container budget.
		if lim >= 1<<60 {
			continue
		}
		return lim, true
	}
	return 0, false
}
