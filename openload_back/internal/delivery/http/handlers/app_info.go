package handlers

import (
	"errors"
	"math"
	"runtime"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"openload-backend/config"
	domanalytics "openload-backend/internal/domain/analytics"
	domscheduled "openload-backend/internal/domain/scheduled"
	infraapimetrics "openload-backend/internal/infrastructure/apimetrics"
	infrafleet "openload-backend/internal/infrastructure/fleet"
	infrascheduler "openload-backend/internal/infrastructure/scheduler"
)

// AppInfoHandler serves the GET /api/v1/app-info endpoint.
type AppInfoHandler struct {
	pgDB          *gorm.DB
	chDB          *gorm.DB
	analyticsRepo domanalytics.Repository
	scheduledRepo domscheduled.Repository
	archiver      domanalytics.RunArchiver
	scheduler     *infrascheduler.Scheduler
	collector     *infraapimetrics.Collector
	coordinator   *infrafleet.Coordinator
	cfg           config.Config
	startedAt     time.Time
}

// AppInfoDeps groups the dependencies required by AppInfoHandler so the
// constructor doesn't have an unwieldy positional parameter list.
type AppInfoDeps struct {
	PGDB          *gorm.DB
	CHDB          *gorm.DB
	AnalyticsRepo domanalytics.Repository
	ScheduledRepo domscheduled.Repository
	Archiver      domanalytics.RunArchiver
	Scheduler     *infrascheduler.Scheduler
	Cfg           config.Config
	Collector     *infraapimetrics.Collector
	Coordinator   *infrafleet.Coordinator
}

func NewAppInfoHandler(d AppInfoDeps) *AppInfoHandler {
	return &AppInfoHandler{
		pgDB:          d.PGDB,
		chDB:          d.CHDB,
		analyticsRepo: d.AnalyticsRepo,
		scheduledRepo: d.ScheduledRepo,
		archiver:      d.Archiver,
		scheduler:     d.Scheduler,
		collector:     d.Collector,
		coordinator:   d.Coordinator,
		cfg:           d.Cfg,
		startedAt:     time.Now(),
	}
}

// fleetWorkerInfo is one row of the worker-fleet table.
type fleetWorkerInfo struct {
	ID              string  `json:"id"`
	Hostname        string  `json:"hostname"`
	Address         string  `json:"address"`
	Status          string  `json:"status"`
	RunID           string  `json:"run_id,omitempty"`
	ShardIndex      int     `json:"shard_index"`
	VUCount         int     `json:"vu_count"`
	Requests        int     `json:"requests"`
	Failures        int     `json:"failures"`
	Pressure        float64 `json:"pressure"`
	HeartbeatAgeSec float64 `json:"heartbeat_age_sec"`
}

// fleetInfo is the worker-fleet section of /app-info.
//
// Enabled distinguishes "coordinating a fleet that has no workers yet" from
// "not a distributed deployment at all" — two states that look identical if you
// only count workers.
type fleetInfo struct {
	Enabled        bool              `json:"enabled"`
	Role           string            `json:"role"`
	LiveWorkers    int               `json:"live_workers"`
	BusyWorkers    int               `json:"busy_workers"`
	MasterPressure float64           `json:"master_pressure"`
	MasterShare    float64           `json:"master_load_share"`
	ActiveRuns     []string          `json:"active_runs"`
	Workers        []fleetWorkerInfo `json:"workers"`
}

func (h *AppInfoHandler) collectFleet() fleetInfo {
	out := fleetInfo{Role: h.cfg.Role, Workers: []fleetWorkerInfo{}, ActiveRuns: []string{}}
	if h.coordinator == nil {
		return out
	}

	live, busy := h.coordinator.Registry().Count()
	out.Enabled = true
	out.LiveWorkers = live
	out.BusyWorkers = busy
	out.MasterPressure = r2(h.coordinator.Pressure())
	out.MasterShare = h.cfg.MasterLoadShare
	out.ActiveRuns = h.coordinator.ActiveRuns()

	now := time.Now()
	for _, w := range h.coordinator.Registry().List() {
		out.Workers = append(out.Workers, fleetWorkerInfo{
			ID:         w.ID,
			Hostname:   w.Hostname,
			Address:    w.Address,
			Status:     w.Status,
			RunID:      w.RunID,
			ShardIndex: w.ShardIndex,
			VUCount:    w.VUCount,
			Requests:   w.Requests,
			Failures:   w.Failures,
			Pressure:   r2(w.Pressure),
			// Heartbeat age rather than the raw timestamp: "12s ago" is what
			// tells you a pod is in trouble, and it needs no clock-skew
			// reasoning from whoever reads it.
			HeartbeatAgeSec: r2(now.Sub(w.LastHeartbeat).Seconds()),
		})
	}
	return out
}

type serviceStatus struct {
	Name      string `json:"name"`
	Status    string `json:"status"` // "ok" | "degraded" | "disabled"
	LatencyMs int64  `json:"latency_ms"`
	Detail    string `json:"detail,omitempty"`
}

type appConfig struct {
	Host                string `json:"host"`
	Port                string `json:"port"`
	S3Enabled           bool   `json:"s3_enabled"`
	S3Endpoint          string `json:"s3_endpoint,omitempty"`
	S3Bucket            string `json:"s3_bucket,omitempty"`
	RetentionEnabled    bool   `json:"retention_enabled"`
	RetentionDays       int    `json:"retention_days,omitempty"`
	MaxRetentionEnabled bool   `json:"max_retention_enabled"`
	MaxRetentionDays    int    `json:"max_retention_days,omitempty"`
}

type runStats struct {
	Total           int64 `json:"total"`
	Running         int64 `json:"running"`
	Queued          int64 `json:"queued"`
	ActiveScheduled int64 `json:"active_scheduled"`
	TotalScheduled  int64 `json:"total_scheduled"`
	Projects        int64 `json:"projects"`
	Services        int64 `json:"services"`
}

type processMetrics struct {
	HeapAllocMB float64 `json:"heap_alloc_mb"`
	HeapInUseMB float64 `json:"heap_in_use_mb"`
	SysMB       float64 `json:"sys_mb"`
	HeapPct     float64 `json:"heap_pct"`
	Goroutines  int     `json:"goroutines"`
	NumGC       uint32  `json:"num_gc"`
	UptimeSec   int64   `json:"uptime_sec"`
	PgOpen      int     `json:"pg_open"`
	PgInUse     int     `json:"pg_in_use"`
	PgIdle      int     `json:"pg_idle"`
	PgMaxOpen   int     `json:"pg_max_open"`
	ChOpen      int     `json:"ch_open"`
	ChInUse     int     `json:"ch_in_use"`
	ChIdle      int     `json:"ch_idle"`
	ChMaxOpen   int     `json:"ch_max_open"`
	S3Active    bool    `json:"s3_active"`
	S3LatencyMs int64   `json:"s3_latency_ms"`
}

type appInfoResponse struct {
	Services      []serviceStatus                  `json:"services"`
	Config        appConfig                        `json:"config"`
	RunStats      runStats                         `json:"run_stats"`
	Scheduler     infrascheduler.SchedulerStats    `json:"scheduler"`
	Process       processMetrics                   `json:"process"`
	APIHistory    []infraapimetrics.DailyAPIStats  `json:"api_history"`
	APIErrorCodes []infraapimetrics.ErrorCodeCount `json:"api_error_codes"`
	Fleet         fleetInfo                        `json:"fleet"`
}

func r2(f float64) float64 { return math.Round(f*100) / 100 }

func (h *AppInfoHandler) collectProcess() processMetrics {
	const mb = 1024 * 1024
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	heapPct := 0.0
	if ms.Sys > 0 {
		heapPct = float64(ms.HeapInuse) / float64(ms.Sys) * 100
	}

	m := processMetrics{
		HeapAllocMB: r2(float64(ms.HeapAlloc) / mb),
		HeapInUseMB: r2(float64(ms.HeapInuse) / mb),
		SysMB:       r2(float64(ms.Sys) / mb),
		HeapPct:     r2(heapPct),
		Goroutines:  runtime.NumGoroutine(),
		NumGC:       ms.NumGC,
		UptimeSec:   int64(time.Since(h.startedAt).Seconds()),
	}

	if sqlDB, err := h.pgDB.DB(); err == nil {
		s := sqlDB.Stats()
		m.PgOpen = s.OpenConnections
		m.PgInUse = s.InUse
		m.PgIdle = s.Idle
		m.PgMaxOpen = s.MaxOpenConnections
	}
	if sqlDB, err := h.chDB.DB(); err == nil {
		s := sqlDB.Stats()
		m.ChOpen = s.OpenConnections
		m.ChInUse = s.InUse
		m.ChIdle = s.Idle
		m.ChMaxOpen = s.MaxOpenConnections
	}
	return m
}

func (h *AppInfoHandler) GetAppInfo(c fiber.Ctx) error {
	ctx := c.Context()

	services := make([]serviceStatus, 0, 3)

	// PostgreSQL health
	start := time.Now()
	if err := h.pgDB.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		services = append(services, serviceStatus{Name: "PostgreSQL", Status: "degraded", Detail: err.Error()})
	} else {
		services = append(services, serviceStatus{Name: "PostgreSQL", Status: "ok", LatencyMs: time.Since(start).Milliseconds()})
	}

	// ClickHouse health
	start = time.Now()
	if err := h.chDB.WithContext(ctx).Exec("SELECT 1").Error; err != nil {
		services = append(services, serviceStatus{Name: "ClickHouse", Status: "degraded", Detail: err.Error()})
	} else {
		services = append(services, serviceStatus{Name: "ClickHouse", Status: "ok", LatencyMs: time.Since(start).Milliseconds()})
	}

	// S3 health — Exists on a sentinel key acts as HeadObject probe
	start = time.Now()
	_, s3Err := h.archiver.Exists(ctx, "__app_info_health_check__")
	s3LatencyMs := time.Since(start).Milliseconds()
	switch {
	case errors.Is(s3Err, domanalytics.ErrArchiverNotConfigured):
		services = append(services, serviceStatus{Name: "S3 Storage", Status: "disabled"})
	case s3Err != nil:
		services = append(services, serviceStatus{Name: "S3 Storage", Status: "degraded", Detail: s3Err.Error()})
	default:
		services = append(services, serviceStatus{Name: "S3 Storage", Status: "ok", LatencyMs: s3LatencyMs})
	}

	// Run counts — ignore individual errors; 0 is a safe default
	total, _ := h.analyticsRepo.CountRuns()
	running, _ := h.analyticsRepo.CountRunsByStatus(domanalytics.RunStatusRunning)
	queuedStatus, _ := h.analyticsRepo.CountRunsByStatus(domanalytics.RunStatusQueued)
	activeScheduled, _ := h.scheduledRepo.CountScheduledRuns(true)
	totalScheduled, _ := h.scheduledRepo.CountScheduledRuns(false)
	// Each active scheduled run has a pending next execution
	queued := queuedStatus + activeScheduled

	// Project and service counts — direct table counts, no domain interface changes needed
	var projectCount, serviceCount int64
	h.pgDB.Table("projects").Count(&projectCount)
	h.pgDB.Table("services").Count(&serviceCount)

	// 7-day API activity from the metrics collector
	apiHistory, apiErrorCodes := h.collector.Last7DaysStats()

	return c.JSON(appInfoResponse{
		Services: services,
		Config: appConfig{
			Host:                h.cfg.Host,
			Port:                h.cfg.Port,
			S3Enabled:           h.cfg.S3Enabled(),
			S3Endpoint:          h.cfg.S3Endpoint,
			S3Bucket:            h.cfg.S3Bucket,
			RetentionEnabled:    h.cfg.RetentionEnabled(),
			RetentionDays:       h.cfg.RetentionDays,
			MaxRetentionEnabled: h.cfg.MaxRetentionEnabled(),
			MaxRetentionDays:    h.cfg.MaxRetentionDays,
		},
		RunStats: runStats{
			Total:           total,
			Running:         running,
			Queued:          queued,
			ActiveScheduled: activeScheduled,
			TotalScheduled:  totalScheduled,
			Projects:        projectCount,
			Services:        serviceCount,
		},
		Scheduler:     h.scheduler.Stats(),
		APIHistory:    apiHistory,
		APIErrorCodes: apiErrorCodes,
		Fleet:         h.collectFleet(),
		Process: func() processMetrics {
			p := h.collectProcess()
			if s3Err == nil {
				p.S3Active = true
				p.S3LatencyMs = s3LatencyMs
			}
			return p
		}(),
	})
}
