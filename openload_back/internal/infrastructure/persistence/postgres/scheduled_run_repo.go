package postgres

import (
	"context"
	"errors"
	"time"

	domscheduled "openload-backend/internal/domain/scheduled"

	"gorm.io/gorm"
)

// ScheduledRunRepository implements domscheduled.Repository using PostgreSQL.
type ScheduledRunRepository struct {
	db *gorm.DB
}

// NewScheduledRunRepository creates a new scheduled run repository.
func NewScheduledRunRepository(db *gorm.DB) *ScheduledRunRepository {
	return &ScheduledRunRepository{db: db}
}

// Create inserts a new scheduled run.
func (r *ScheduledRunRepository) Create(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	if sr.ScheduledRunID == "" {
		sr.ScheduledRunID = domscheduled.GenerateScheduledRunID()
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(sr).Error
	})
}

// GetByID retrieves a scheduled run by ID.
func (r *ScheduledRunRepository) GetByID(ctx context.Context, id uint) (*domscheduled.ScheduledRun, error) {
	var sr domscheduled.ScheduledRun
	if err := r.db.WithContext(ctx).First(&sr, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &sr, nil
}

// GetByScheduledRunID retrieves a scheduled run by ScheduledRunID.
func (r *ScheduledRunRepository) GetByScheduledRunID(ctx context.Context, scheduledRunID string) (*domscheduled.ScheduledRun, error) {
	var sr domscheduled.ScheduledRun
	if err := r.db.WithContext(ctx).Where("scheduled_run_id = ?", scheduledRunID).First(&sr).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	r.populateIIDs(ctx, &sr)
	return &sr, nil
}

// List retrieves scheduled runs matching the filter.
func (r *ScheduledRunRepository) List(ctx context.Context, filter *domscheduled.ListFilter) ([]domscheduled.ScheduledRun, error) {
	var srs []domscheduled.ScheduledRun
	query := r.db.WithContext(ctx)

	if filter != nil {
		if filter.ProjectID != nil {
			query = query.Where("project_id = ?", *filter.ProjectID)
		}
		if filter.ServiceID != nil {
			query = query.Where("service_id = ?", *filter.ServiceID)
		}
		if filter.IsActive != nil {
			query = query.Where("is_active = ?", *filter.IsActive)
		}
		if filter.Limit > 0 {
			query = query.Limit(filter.Limit)
		}
		if filter.Offset > 0 {
			query = query.Offset(filter.Offset)
		}
	}

	if err := query.Order("created_at desc").Find(&srs).Error; err != nil {
		return nil, err
	}

	for i := range srs {
		r.populateIIDs(ctx, &srs[i])
	}

	return srs, nil
}

// ListActive retrieves all active scheduled runs.
func (r *ScheduledRunRepository) ListActive(ctx context.Context) ([]domscheduled.ScheduledRun, error) {
	var srs []domscheduled.ScheduledRun
	if err := r.db.WithContext(ctx).Where("is_active = ?", true).Find(&srs).Error; err != nil {
		return nil, err
	}
	return srs, nil
}

// Update updates an existing scheduled run.
func (r *ScheduledRunRepository) Update(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updates := map[string]interface{}{
			"name":             sr.Name,
			"kind":             sr.Kind,
			"target_url":       sr.TargetURL,
			"load_profile":     sr.LoadProfile,
			"load_mode":        sr.LoadMode,
			"workers":          sr.LoadValue,
			"ramp_up_seconds":  sr.RampUpSeconds,
			"duration_seconds": sr.DurationSeconds,
			"config_json":      sr.ConfigJSON,
			"cron_expression":  sr.CronExpression,
			"is_active":        sr.IsActive,
			"project_id":       sr.ProjectID,
			"service_id":       sr.ServiceID,
			"next_run_at":      sr.NextRunAt,
		}
		return tx.Model(&domscheduled.ScheduledRun{}).Where("id = ?", sr.ID).Updates(updates).Error
	})
}

// Delete soft-deletes a scheduled run by ID.
func (r *ScheduledRunRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Delete(&domscheduled.ScheduledRun{}, id).Error
	})
}

// Toggle sets is_active and next_run_at atomically. Pass nil nextRunAt when disabling.
func (r *ScheduledRunRepository) Toggle(ctx context.Context, id uint, active bool, nextRunAt *time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&domscheduled.ScheduledRun{}).Where("id = ?", id).
			Updates(map[string]interface{}{
				"is_active":   active,
				"next_run_at": nextRunAt,
			}).Error
	})
}

// UpdateTimestamps updates only last_run_at and next_run_at for a scheduled run.
func (r *ScheduledRunRepository) UpdateTimestamps(ctx context.Context, id uint, lastRunAt, nextRunAt time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&domscheduled.ScheduledRun{}).Where("id = ?", id).
			Updates(map[string]interface{}{
				"last_run_at": lastRunAt,
				"next_run_at": nextRunAt,
			}).Error
	})
}

// CountScheduledRuns returns the number of scheduled runs. If onlyActive is true,
// only enabled (is_active = true) runs are counted.
func (r *ScheduledRunRepository) CountScheduledRuns(onlyActive bool) (int64, error) {
	var count int64
	query := r.db.Model(&domscheduled.ScheduledRun{})
	if onlyActive {
		query = query.Where("is_active = ?", true)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// populateIIDs populates ProjectIID and ServiceIID from related entities.
func (r *ScheduledRunRepository) populateIIDs(ctx context.Context, sr *domscheduled.ScheduledRun) {
	if sr.ProjectID != nil {
		var iid string
		if err := r.db.WithContext(ctx).Raw("SELECT iid FROM projects WHERE id = ?", *sr.ProjectID).Scan(&iid).Error; err == nil && iid != "" {
			sr.ProjectIID = iid
		}
	}
	if sr.ServiceID != nil {
		var iid string
		if err := r.db.WithContext(ctx).Raw("SELECT iid FROM services WHERE id = ?", *sr.ServiceID).Scan(&iid).Error; err == nil && iid != "" {
			sr.ServiceIID = iid
		}
	}
}
