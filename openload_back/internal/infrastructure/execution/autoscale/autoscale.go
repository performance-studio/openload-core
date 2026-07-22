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
	"runtime"
	"runtime/debug"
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

// defaultMemoryLimitBytes is the soft heap limit assumed when GOMEMLIMIT is
// unset, so memory pressure remains a meaningful ratio.
const defaultMemoryLimitBytes uint64 = 4 << 30 // 4 GiB

type memReadout struct {
	heapAlloc     uint64
	gcCPUFraction float64
}

// MemorySampler reports pressure as the greater of two portable signals: live
// heap relative to a soft limit, and GC CPU fraction relative to a saturation
// threshold. Both come from runtime.MemStats, so it works on every platform
// without cgo or /proc access.
type MemorySampler struct {
	limitBytes uint64
	read       func() memReadout
}

// NewMemorySampler returns a MemorySampler measuring heap usage against
// limitBytes. A limitBytes of 0 disables the heap-ratio signal (leaving only the
// GC-CPU signal).
func NewMemorySampler(limitBytes uint64) *MemorySampler {
	return &MemorySampler{limitBytes: limitBytes, read: readRuntimeMem}
}

// Pressure returns max(heapAlloc/limit, gcCPUFraction/saturation).
func (m *MemorySampler) Pressure() float64 {
	r := m.read()
	var memRatio float64
	if m.limitBytes > 0 {
		memRatio = float64(r.heapAlloc) / float64(m.limitBytes)
	}
	cpuRatio := r.gcCPUFraction / gcCPUFractionFullPressure
	return math.Max(memRatio, cpuRatio)
}

func readRuntimeMem() memReadout {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return memReadout{heapAlloc: ms.HeapAlloc, gcCPUFraction: ms.GCCPUFraction}
}

// DetectMemoryLimit returns the process soft memory limit from GOMEMLIMIT /
// debug.SetMemoryLimit when one is configured, or defaultMemoryLimitBytes when
// no limit is set (Go reports an unset limit as math.MaxInt64).
func DetectMemoryLimit() uint64 {
	lim := debug.SetMemoryLimit(-1)
	if lim > 0 && lim < math.MaxInt64 {
		return uint64(lim)
	}
	return defaultMemoryLimitBytes
}
