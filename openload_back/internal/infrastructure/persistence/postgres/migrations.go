package postgres

import (
	domanalytics "openload-backend/internal/domain/analytics"
	domdataset "openload-backend/internal/domain/dataset"
	domproj "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	domseq "openload-backend/internal/domain/sequence"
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
	}
	for _, ddl := range indexes {
		if err := db.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}
