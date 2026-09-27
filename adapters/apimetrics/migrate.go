package apimetrics

import "gorm.io/gorm"

// Migrate creates the api_request_logs table and its indexes.
//
// This package owns the table, so it owns the migration too. Keeping it here,
// rather than in persistence/postgres, is what allows that package to stay
// unaware that the telemetry collector exists — and allows the collector to be
// removed from a deployment without leaving an orphaned migration behind.
//
// AutoMigrate is idempotent: it creates the table when missing and adds new
// columns, never dropping rows.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&APIRequestLog{}); err != nil {
		return err
	}

	// AutoMigrate does not retroactively add indexes to a table that already
	// exists, so these are issued explicitly. Both are idempotent.
	indexes := []string{
		// 7-day range scans over the retention window
		`CREATE INDEX IF NOT EXISTS idx_api_request_logs_created_at  ON api_request_logs(created_at)`,
		// status-code grouping for the error-code breakdown
		`CREATE INDEX IF NOT EXISTS idx_api_request_logs_status_code ON api_request_logs(status_code)`,
	}
	for _, ddl := range indexes {
		if err := db.Exec(ddl).Error; err != nil {
			return err
		}
	}
	return nil
}
