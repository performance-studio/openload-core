package postgres

import (
	"context"
	"errors"

	"gorm.io/gorm"
	domscheduled "openload-backend/internal/domain/scheduled"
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
	return r.db.WithContext(ctx).Create(sr).Error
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
	// Populate ProjectIID and ServiceIID from related entities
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

	// Populate ProjectIID and ServiceIID for each record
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
	return r.db.WithContext(ctx).Model(sr).Updates(sr).Error
}

// Delete deletes (soft delete) a scheduled run by ID.
func (r *ScheduledRunRepository) Delete(ctx context.Context, id uint) error {
	// GORM soft delete: Delete() automatically sets DeletedAt timestamp
	// Subsequent queries will automatically exclude soft-deleted records
	return r.db.WithContext(ctx).Delete(&domscheduled.ScheduledRun{}, id).Error
}

// populateIIDs populates ProjectIID and ServiceIID from related entities.
func (r *ScheduledRunRepository) populateIIDs(ctx context.Context, sr *domscheduled.ScheduledRun) {
	if sr.ProjectID != nil {
		// Use raw SQL to fetch just the IID
		var iid string
		if err := r.db.WithContext(ctx).Raw("SELECT iid FROM projects WHERE id = ?", *sr.ProjectID).Scan(&iid).Error; err == nil && iid != "" {
			sr.ProjectIID = iid
		}
	}
	if sr.ServiceID != nil {
		// Use raw SQL to fetch just the IID
		var iid string
		if err := r.db.WithContext(ctx).Raw("SELECT iid FROM services WHERE id = ?", *sr.ServiceID).Scan(&iid).Error; err == nil && iid != "" {
			sr.ServiceIID = iid
		}
	}
}

// Toggle toggles the active status of a scheduled run.
func (r *ScheduledRunRepository) Toggle(ctx context.Context, id uint, active bool) error {
	return r.db.WithContext(ctx).Model(&domscheduled.ScheduledRun{}).Where("id = ?", id).Update("is_active", active).Error
}
