package scheduled

import (
	"context"
	"time"
)

// Repository defines persistence operations for scheduled runs.
type Repository interface {
	Create(ctx context.Context, sr *ScheduledRun) error
	GetByID(ctx context.Context, id uint) (*ScheduledRun, error)
	GetByScheduledRunID(ctx context.Context, scheduledRunID string) (*ScheduledRun, error)
	List(ctx context.Context, filter *ListFilter) ([]ScheduledRun, error)
	ListActive(ctx context.Context) ([]ScheduledRun, error)
	Update(ctx context.Context, sr *ScheduledRun) error
	Delete(ctx context.Context, id uint) error
	// Toggle sets is_active and next_run_at atomically. Pass nil nextRunAt when disabling.
	Toggle(ctx context.Context, id uint, active bool, nextRunAt *time.Time) error
	// UpdateTimestamps updates only last_run_at and next_run_at for a scheduled run.
	UpdateTimestamps(ctx context.Context, id uint, lastRunAt, nextRunAt time.Time) error
	// CountScheduledRuns returns the number of scheduled runs. If onlyActive is true,
	// only enabled (is_active = true) runs are counted.
	CountScheduledRuns(onlyActive bool) (int64, error)
}

// ListFilter for querying scheduled runs.
type ListFilter struct {
	ProjectID *uint
	ServiceID *uint
	IsActive  *bool
	Limit     int
	Offset    int
}
