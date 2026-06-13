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
		cfg:           d.Cfg,
		startedAt:     time.Now(),
	}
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
