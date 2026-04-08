package scheduler

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/robfig/cron/v3"
	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"
	domscheduled "openload-backend/internal/domain/scheduled"
)

// Scheduler executes scheduled runs based on their cron expression.
type Scheduler struct {
	scheduledRepo domscheduled.Repository
	scheduledUC   *appscheduled.UseCase
	analyticsUC   *appanalytics.Usecase
	ticker        *time.Ticker
	done          chan bool
	cronParser    cron.Parser
}

// NewScheduler creates a new scheduler.
func NewScheduler(
	scheduledRepo domscheduled.Repository,
	scheduledUC *appscheduled.UseCase,
	analyticsUC *appanalytics.Usecase,
) *Scheduler {
	return &Scheduler{
		scheduledRepo: scheduledRepo,
		scheduledUC:   scheduledUC,
		analyticsUC:   analyticsUC,
		done:          make(chan bool),
		cronParser:    cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow),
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
	log.Println("✓ Scheduler started (runs every 60 seconds)")
}

// Stop halts the scheduler.
func (s *Scheduler) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	s.done <- true
}

// tick checks and executes scheduled runs whose cron expression matches current time.
func (s *Scheduler) tick(ctx context.Context) {
	// Fetch all active scheduled runs
	runs, err := s.scheduledRepo.ListActive(ctx)
	if err != nil {
		log.Printf("Scheduler: error fetching active runs: %v", err)
		return
	}

	now := time.Now()

	for _, run := range runs {
		// Parse cron expression
		schedule, err := s.cronParser.Parse(run.CronExpression)
		if err != nil {
			log.Printf("Scheduler: invalid cron expression '%s' for run %s: %v", run.CronExpression, run.ScheduledRunID, err)
			continue
		}

		// Check if we should execute: if last_run_at is before the next scheduled time
		// or if last_run_at is nil (never run) and next_run_at has passed
		shouldExecute := false
		if run.LastRunAt == nil {
			// Never run before: execute if current time >= next_run_at
			if run.NextRunAt != nil && now.After(*run.NextRunAt) {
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

// executeRun executes a scheduled run and updates timestamps.
func (s *Scheduler) executeRun(ctx context.Context, sr *domscheduled.ScheduledRun, schedule cron.Schedule, now time.Time) {
	// Build analytics run request from scheduled run config
	var createReq appanalytics.CreateRunRequest
	if sr.ConfigJSON != "" {
		if err := json.Unmarshal([]byte(sr.ConfigJSON), &createReq); err != nil {
			log.Printf("Scheduler: error unmarshaling config for run %s: %v", sr.ScheduledRunID, err)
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

	// Create run draft with scheduled run ID
	scheduledRunIDStr := sr.ScheduledRunID
	run, err := s.analyticsUC.CreateRunDraft(createReq, &scheduledRunIDStr)
	if err != nil {
		log.Printf("Scheduler: error creating run draft for %s: %v", sr.ScheduledRunID, err)
		return
	}

	// Start execution (non-blocking)
	s.analyticsUC.StartRunExecution(run, createReq)

	// Update last_run_at and next_run_at
	nextRun := schedule.Next(now)
	sr.LastRunAt = &now
	sr.NextRunAt = &nextRun

	if err := s.scheduledRepo.Update(ctx, sr); err != nil {
		log.Printf("Scheduler: error updating run %s timestamps: %v", sr.ScheduledRunID, err)
		return
	}

	log.Printf("✓ Executed scheduled run: %s (next: %s)", sr.ScheduledRunID, nextRun.Format("2006-01-02 15:04:05"))
}
