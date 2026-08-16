package postgres

import (
	"log"

	domanalytics "openload-backend/internal/domain/analytics"
	domdataset "openload-backend/internal/domain/dataset"
	domfleet "openload-backend/internal/domain/fleet"
	domproj "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	domseq "openload-backend/internal/domain/sequence"
	infraapimetrics "openload-backend/internal/infrastructure/apimetrics"

	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	// AutoMigrate is idempotent: creates tables if missing, updates schema if needed,
	// but preserves existing data. No DropTable calls — projects & runs are persistent.
	if err := db.AutoMigrate(
		&domproj.Project{},
		&domproj.Service{},
		&domanalytics.Run{},
		&domanalytics.RequestStat{},
		&domscheduled.ScheduledRun{},
		&domseq.Sequence{},
		&domdataset.Dataset{},
		&infraapimetrics.APIRequestLog{},
		&domfleet.ShardRecord{},
	); err != nil {
		return err
	}

	// AutoMigrate does not retroactively add indexes to pre-existing tables.
	// These CREATE INDEX IF NOT EXISTS statements are idempotent and ensure
	// indexes exist regardless of when the gorm tags were introduced.
	indexes := []string{
		// runs.run_id — every GetRun / findRunID lookup hits this
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_runs_run_id ON runs(run_id)`,
		// runs FKs used for filtering and cascade
		`CREATE INDEX IF NOT EXISTS idx_runs_project_id ON runs(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_service_id ON runs(service_id)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_scheduled_run_id ON runs(scheduled_run_id)`,
		// request_stats.run_id — used for every stats fetch by run
		`CREATE INDEX IF NOT EXISTS idx_request_stats_run_id ON request_stats(run_id)`,
		// sequences.sequence_id — every GetSequence lookup hits this
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_sequences_sequence_id ON sequences(sequence_id)`,
		// sequences FKs used for filtering
		`CREATE INDEX IF NOT EXISTS idx_sequences_project_id ON sequences(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sequences_service_id ON sequences(service_id)`,
		// datasets.dataset_id — every GetDataset lookup hits this
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_datasets_dataset_id ON datasets(dataset_id)`,
		// datasets FKs used for filtering
		`CREATE INDEX IF NOT EXISTS idx_datasets_project_id ON datasets(project_id)`,
		`CREATE INDEX IF NOT EXISTS idx_datasets_service_id ON datasets(service_id)`,
		`CREATE INDEX IF NOT EXISTS idx_datasets_status ON datasets(status)`,
		// runs.archived_at — used by retention and archival eligibility queries
		`CREATE INDEX IF NOT EXISTS idx_runs_archived_at ON runs(archived_at)`,
		// api_request_logs — 7-day range scans and status-code grouping
		`CREATE INDEX IF NOT EXISTS idx_api_request_logs_created_at  ON api_request_logs(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_api_request_logs_status_code ON api_request_logs(status_code)`,
		// scheduled_runs.is_active — polled every tick by the scheduler
		`CREATE INDEX IF NOT EXISTS idx_scheduled_runs_is_active ON scheduled_runs(is_active)`,
		// shard_records — (run_id, shard_index) is the upsert conflict target,
		// so it must be UNIQUE or a retried dispatch inserts a duplicate row and
		// the run looks permanently short one result.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_shard_records_run_shard ON shard_records(run_id, shard_index)`,
		// boot-time reaper scan: running shards past their deadline
		`CREATE INDEX IF NOT EXISTS idx_shard_records_status_deadline ON shard_records(status, deadline_at)`,
	}
	for _, ddl := range indexes {
		if err := db.Exec(ddl).Error; err != nil {
			return err
		}
	}

	// scheduled_runs uniqueness — one active schedule per project/service/cron
	// expression. This is best-effort: a CREATE UNIQUE INDEX aborts if the table
	// already holds duplicate rows, and a pre-existing duplicate must not block
	// the entire migration (and therefore application boot). Log and continue so
	// an operator can dedupe and let the next boot install the constraint.
	uniqueScheduleIndex := `CREATE UNIQUE INDEX IF NOT EXISTS idx_scheduled_runs_project_service_cron ON scheduled_runs (COALESCE(project_id, 0), COALESCE(service_id, 0), cron_expression) WHERE deleted_at IS NULL`
	if err := db.Exec(uniqueScheduleIndex).Error; err != nil {
		log.Printf("migrations: could not create unique index idx_scheduled_runs_project_service_cron (likely pre-existing duplicate active schedules); resolve duplicates to enforce it: %v", err)
	}

	// Data migration: normalize run status values to uppercase.
	// Status constants were changed from lowercase to uppercase in the domain layer.
	// This is idempotent — rows already uppercase are unaffected by the WHERE clause.
	statusMigrations := []string{
		`UPDATE runs SET status = 'QUEUED'               WHERE status = 'queued'`,
		`UPDATE runs SET status = 'RUNNING'              WHERE status = 'running'`,
		`UPDATE runs SET status = 'COMPLETED'            WHERE status = 'completed'`,
		`UPDATE runs SET status = 'COMPLETED_WITH_ERRORS' WHERE status = 'completed_with_errors'`,
		`UPDATE runs SET status = 'FAILED'               WHERE status = 'failed'`,
		`UPDATE runs SET status = 'STOPPED'              WHERE status = 'stopped'`,
	}
	for _, dml := range statusMigrations {
		if err := db.Exec(dml).Error; err != nil {
			return err
		}
	}

	return nil
}
