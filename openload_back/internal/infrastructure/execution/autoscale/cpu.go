package autoscale

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CPUSampler reports pressure as the process's CPU usage over the last
// sampling interval relative to its cgroup CPU quota.
//
// Why this is needed alongside MemorySampler: the existing memory signal
// catches a generator that is thrashing the heap, but says nothing about one
// that is simply out of CPU. On the master that distinction matters — a master
// pinned at its CPU limit still has a small, healthy heap while the API it is
// supposed to serve times out. The fleet decides whether the master takes load
// on this signal, so it has to exist independently of memory.
//
// Reports 0 when no quota is configured (unlimited cgroup, non-Linux host, or
// unreadable cgroup files). That is deliberately the neutral answer: an unknown
// limit must not be mistaken for a breached one, which would make the master
// permanently refuse load on a machine that is perfectly idle.
type CPUSampler struct {
	quotaCores float64
	read       func() (usageSeconds float64, ok bool)

	mu        sync.Mutex
	prevUsage float64
	prevAt    time.Time
	primed    bool
}

// NewCPUSampler returns a sampler measuring against the container's CPU quota.
func NewCPUSampler() *CPUSampler {
	quota, _ := DetectCPUQuota()
	return &CPUSampler{quotaCores: quota, read: readCGroupCPUUsage}
}

// NewCPUSamplerWithQuota builds a sampler against an explicit core budget,
// for tests and for operators who know better than the cgroup.
func NewCPUSamplerWithQuota(cores float64) *CPUSampler {
	return &CPUSampler{quotaCores: cores, read: readCGroupCPUUsage}
}

// Pressure returns CPU seconds consumed per wall second, divided by the core
// budget: 1.0 means the process is using its entire quota.
func (c *CPUSampler) Pressure() float64 {
	if c.quotaCores <= 0 {
		return 0
	}

	usage, ok := c.read()
	if !ok {
		return 0
	}

	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.primed {
		c.prevUsage, c.prevAt, c.primed = usage, now, true
		// No previous sample to difference against; claiming pressure here
		// would have the master decline the very first run after every boot.
		return 0
	}

	wall := now.Sub(c.prevAt).Seconds()
	deltaUsage := usage - c.prevUsage
	c.prevUsage, c.prevAt = usage, now

	if wall <= 0 || deltaUsage < 0 {
		// Clock went backwards or the counter reset. Skip rather than report a
		// nonsense ratio.
		return 0
	}

	return (deltaUsage / wall) / c.quotaCores
}

// cgroup v2 exposes CPU accounting in cpu.stat (microseconds) and the quota in
// cpu.max ("<quota|max> <period>"). v1 splits them across cpuacct/cpu files.
const (
	cgroupV2UsagePath  = "/sys/fs/cgroup/cpu.stat"
	cgroupV2QuotaPath  = "/sys/fs/cgroup/cpu.max"
	cgroupV1UsagePath  = "/sys/fs/cgroup/cpuacct/cpuacct.usage"
	cgroupV1QuotaPath  = "/sys/fs/cgroup/cpu/cpu.cfs_quota_us"
	cgroupV1PeriodPath = "/sys/fs/cgroup/cpu/cpu.cfs_period_us"
)

// readCGroupCPUUsage returns cumulative CPU seconds used by this cgroup.
func readCGroupCPUUsage() (float64, bool) {
	if raw, err := os.ReadFile(cgroupV2UsagePath); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			field, value, found := strings.Cut(strings.TrimSpace(line), " ")
			if !found || field != "usage_usec" {
				continue
			}
			usec, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				break
			}
			return usec / 1e6, true
		}
	}

	if raw, err := os.ReadFile(cgroupV1UsagePath); err == nil {
		nsec, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err == nil {
			return nsec / 1e9, true
		}
	}

	return 0, false
}

// DetectCPUQuota returns the container's CPU budget in cores, and whether one
// is configured at all.
func DetectCPUQuota() (float64, bool) {
	if raw, err := os.ReadFile(cgroupV2QuotaPath); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) == 2 && fields[0] != "max" {
			quota, qErr := strconv.ParseFloat(fields[0], 64)
			period, pErr := strconv.ParseFloat(fields[1], 64)
			if qErr == nil && pErr == nil && period > 0 && quota > 0 {
				return quota / period, true
			}
		}
	}

	quotaRaw, qErr := os.ReadFile(cgroupV1QuotaPath)
	periodRaw, pErr := os.ReadFile(cgroupV1PeriodPath)
	if qErr == nil && pErr == nil {
		quota, qParse := strconv.ParseFloat(strings.TrimSpace(string(quotaRaw)), 64)
		period, pParse := strconv.ParseFloat(strings.TrimSpace(string(periodRaw)), 64)
		// v1 encodes "unlimited" as -1.
		if qParse == nil && pParse == nil && quota > 0 && period > 0 {
			return quota / period, true
		}
	}

	return 0, false
}

// CombinedSampler reports the greater of several pressure signals.
//
// Max rather than mean: the signals measure different exhaustion modes, and a
// process out of CPU is in trouble whether or not its heap is healthy.
// Averaging would let one comfortable dimension mask a breached one.
type CombinedSampler struct {
	samplers []Sampler
}

func NewCombinedSampler(samplers ...Sampler) *CombinedSampler {
	return &CombinedSampler{samplers: samplers}
}

// NewResourceSampler returns the standard CPU+memory pressure signal used by
// the master to decide whether it can afford to generate load.
func NewResourceSampler() *CombinedSampler {
	return NewCombinedSampler(
		NewMemorySampler(DetectMemoryLimit()),
		NewCPUSampler(),
	)
}

func (c *CombinedSampler) Pressure() float64 {
	var worst float64
	for _, s := range c.samplers {
		if s == nil {
			continue
		}
		if p := s.Pressure(); p > worst {
			worst = p
		}
	}
	return worst
}
