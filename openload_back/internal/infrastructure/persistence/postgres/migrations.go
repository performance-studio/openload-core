package postgres

import (
	domanalytics "openload-backend/internal/domain/analytics"
	domproj "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	"gorm.io/gorm"
)

func Migrate(db *gorm.DB) error {
	// AutoMigrate is idempotent: creates tables if missing, updates schema if needed,
	// but preserves existing data. No DropTable calls — projects & runs are persistent.
	return db.AutoMigrate(
		&domproj.Project{},
		&domproj.Service{},
		&domanalytics.Run{},
		&domanalytics.RequestStat{},
		&domscheduled.ScheduledRun{},
	)
}
