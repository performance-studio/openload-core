package scheduler

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3/log"

	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"
	domscheduled "openload-backend/internal/domain/scheduled"

	"github.com/robfig/cron/v3"
)

const retentionInterval = 24 * time.Hour

// Scheduler executes scheduled runs based on their cron expression and
// optionally runs daily retention and purge passes for S3 archival.
type Scheduler struct {
	scheduledRepo domscheduled.Repository
	scheduledUC   *appscheduled.UseCase
	analyticsUC   *appanalytics.Usecase
	ticker        *time.Ticker
	done          chan struct{}
	stopOnce      sync.Once
	cronParser    cron.Parser

	retentionDays int
	retentionMu   sync.Mutex
	lastRetention time.Time

	purgeMaxDays int
	purgeMu      sync.Mutex
	lastPurge    time.Time
}

// NewScheduler creates a new scheduler.
// retentionDays=0 disables auto-archival; purgeMaxDays=0 disables S3 purge.
func NewScheduler(
	scheduledRepo domscheduled.Repository,
	scheduledUC *appscheduled.UseCase,
	analyticsUC *appanalytics.Usecase,
	retentionDays int,
	purgeMaxDays int,
) *Scheduler {
	return &Scheduler{
		scheduledRepo: scheduledRepo,
		scheduledUC:   scheduledUC,
		analyticsUC:   analyticsUC,
		done:          make(chan struct{}),
		cronParser:    cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow),
		retentionDays: retentionDays,
		purgeMaxDays:  purgeMaxDays,
	}
}

// Start launches the scheduler in a background goroutine.
func (s *Scheduler) Start() {
	s.ticker = time.NewTicker(60 * time.Second)
	go func() {
		// Run immediately on startup
		s.tick(context.Background())
		// Then run on each tick
		for {
			select {
			case <-s.ticker.C:
				s.tick(context.Background())
			case <-s.done:
				return
			}
		}
	}()
	log.Infow("scheduler started", "interval_sec", 60)
}

// Stop halts the scheduler. Safe to call before Start or multiple times.
func (s *Scheduler) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	s.stopOnce.Do(func() { close(s.done) })
}

// maybeRunRetention runs the retention archival pass at most once per 24 h.
// It is a no-op when retentionDays == 0.
func (s *Scheduler) maybeRunRetention(ctx context.Context) {
	if s.retentionDays <= 0 {
		return
	}
	s.retentionMu.Lock()
	if time.Since(s.lastRetention) < retentionInterval {
		s.retentionMu.Unlock()
		return
	}
	s.lastRetention = time.Now()
	s.retentionMu.Unlock()

	cutoff := time.Now().AddDate(0, 0, -s.retentionDays)
	archived, failed, err := s.analyticsUC.RunRetentionArchival(ctx, cutoff)
	if err != nil {
		log.Errorw("retention archival error", "error", err)
		return
	}
	if archived > 0 || failed > 0 {
		log.Infow("retention archival completed",
			"archived", archived, "failed", failed, "retention_days", s.retentionDays)
	}
}

// maybeRunPurge permanently deletes S3 objects and postgres records for archived
// runs that exceed the max-retention window. Runs at most once per 24 h.
func (s *Scheduler) maybeRunPurge(ctx context.Context) {
	if s.purgeMaxDays <= 0 {
		return
	}
	s.purgeMu.Lock()
	if time.Since(s.lastPurge) < retentionInterval {
		s.purgeMu.Unlock()
		return
	}
	s.lastPurge = time.Now()
	s.purgeMu.Unlock()

	cutoff := time.Now().AddDate(0, 0, -s.purgeMaxDays)
	purged, failed, err := s.analyticsUC.PurgeArchivedRuns(ctx, cutoff)
	if err != nil {
		log.Errorw("purge archival error", "error", err)
		return
	}
	if purged > 0 || failed > 0 {
		log.Infow("purge archival completed",
			"purged", purged, "failed", failed, "max_retention_days", s.purgeMaxDays)
	}
}

// tick checks and executes scheduled runs whose cron expression matches current time.
func (s *Scheduler) tick(ctx context.Context) {
	s.maybeRunRetention(ctx)
	s.maybeRunPurge(ctx)

	// Fetch all active scheduled runs
	runs, err := s.scheduledRepo.ListActive(ctx)
	if err != nil {
		log.Errorw("scheduler fetch active runs", "error", err)
		return
	}

	now := time.Now()

	for _, run := range runs {
		// Parse cron expression
		schedule, err := s.cronParser.Parse(run.CronExpression)
		if err != nil {
			log.Warnw("scheduler invalid cron expression", "expression", run.CronExpression, "run_id", run.ScheduledRunID, "error", err)
			continue
		}

		// Check if we should execute: if last_run_at is before the next scheduled time
		// or if last_run_at is nil (never run) and next_run_at has passed
		shouldExecute := false
		if run.LastRunAt == nil {
			// Never run before: execute if current time >= next_run_at
			if run.NextRunAt != nil && (now.After(*run.NextRunAt) || now.Equal(*run.NextRunAt)) {
				shouldExecute = true
			}
		} else {
			// Has run before: execute if we've entered a new execution window
			nextRun := schedule.Next(*run.LastRunAt)
			if now.After(nextRun) || now.Equal(nextRun) {
				shouldExecute = true
			}
		}

		if shouldExecute {
			s.executeRun(ctx, &run, schedule, now)
		}
	}
}

// SchedulerStats is a snapshot of the scheduler's retention and purge state.
type SchedulerStats struct {
	RetentionEnabled    bool       `json:"retention_enabled"`
	RetentionDays       int        `json:"retention_days"`
	LastRetention       *time.Time `json:"last_retention,omitempty"`
	MaxRetentionEnabled bool       `json:"max_retention_enabled"`
	MaxRetentionDays    int        `json:"max_retention_days"`
	LastPurge           *time.Time `json:"last_purge,omitempty"`
}

// Stats returns a point-in-time snapshot of the scheduler's retention/purge state.
func (s *Scheduler) Stats() SchedulerStats {
	s.retentionMu.Lock()
	lastRet := s.lastRetention
	s.retentionMu.Unlock()

	s.purgeMu.Lock()
	lastPurge := s.lastPurge
	s.purgeMu.Unlock()

	var lastRetPtr, lastPurgePtr *time.Time
	if !lastRet.IsZero() {
		t := lastRet
		lastRetPtr = &t
	}
	if !lastPurge.IsZero() {
		t := lastPurge
		lastPurgePtr = &t
	}

	return SchedulerStats{
		RetentionEnabled:    s.retentionDays > 0,
		RetentionDays:       s.retentionDays,
		LastRetention:       lastRetPtr,
		MaxRetentionEnabled: s.purgeMaxDays > 0,
		MaxRetentionDays:    s.purgeMaxDays,
		LastPurge:           lastPurgePtr,
	}
}

// executeRun executes a scheduled run and updates timestamps.
func (s *Scheduler) executeRun(ctx context.Context, sr *domscheduled.ScheduledRun, schedule cron.Schedule, now time.Time) {
	// Build analytics run request from scheduled run config
	var createReq appanalytics.CreateRunRequest
	if sr.ConfigJSON != "" {
		if err := json.Unmarshal([]byte(sr.ConfigJSON), &createReq); err != nil {
			log.Errorw("scheduler unmarshal config", "run_id", sr.ScheduledRunID, "error", err)
			return
		}
	} else {
		// Fallback: build minimal request
		createReq = appanalytics.CreateRunRequest{
			Name:        sr.Name,
			Kind:        sr.Kind,
			TargetURL:   sr.TargetURL,
			LoadProfile: sr.LoadProfile,
			LoadMode:    sr.LoadMode,
			LoadShape: appanalytics.LoadShapeRequest{
				LoadValue:       sr.LoadValue,
				RampUpSeconds:   sr.RampUpSeconds,
				DurationSeconds: sr.DurationSeconds,
			},
		}
	}

	// Always ensure ProjectID and ServiceID are set from scheduled run
	// (ConfigJSON doesn't include them due to json:"-" tags)
	createReq.ProjectID = sr.ProjectID
	createReq.ServiceID = sr.ServiceID
	// Tag the stored config_json with scheduling metadata so the analytics
	// run detail page can show run_type and cron_expression in Planned Payload.
	createReq.RunType = "scheduled"
	createReq.CronExpression = sr.CronExpression

	// Legacy runs created before duration_seconds validation may have stored 0 in ConfigJSON
	// but have a valid value in the dedicated DB column. Reconcile here.
	if createReq.LoadShape.DurationSeconds == 0 && sr.DurationSeconds > 0 {
		createReq.LoadShape.DurationSeconds = sr.DurationSeconds
	}
	if createReq.LoadShape.DurationSeconds <= 0 {
		log.Errorw("scheduler skipping misconfigured run: duration_seconds is 0; edit the scheduled run to fix it",
			"run_id", sr.ScheduledRunID)
		return
	}

	// Create run draft with scheduled run ID
	scheduledRunIDStr := sr.ScheduledRunID
	run, err := s.analyticsUC.CreateRunDraft(createReq, &scheduledRunIDStr)
	if err != nil {
		log.Errorw("scheduler create run draft", "run_id", sr.ScheduledRunID, "error", err)
		return
	}

	// Start execution (non-blocking)
	s.analyticsUC.StartRunExecution(run, createReq)

	// Update last_run_at and next_run_at — targeted update only, avoids overwriting
	// other fields and correctly handles zero-value bools in GORM struct updates.
	nextRun := schedule.Next(now)
	if err := s.scheduledRepo.UpdateTimestamps(ctx, sr.ID, now, nextRun); err != nil {
		log.Errorw("scheduler update run timestamps", "run_id", sr.ScheduledRunID, "error", err)
		return
	}

	log.Infow("scheduled run executed", "run_id", sr.ScheduledRunID, "next_at", nextRun.Format(time.RFC3339))
}
