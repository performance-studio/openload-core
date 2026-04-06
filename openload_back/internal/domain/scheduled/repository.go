package scheduled

import "context"

// Repository defines persistence operations for scheduled runs.
type Repository interface {
	Create(ctx context.Context, sr *ScheduledRun) error
	GetByID(ctx context.Context, id uint) (*ScheduledRun, error)
	GetByScheduledRunID(ctx context.Context, scheduledRunID string) (*ScheduledRun, error)
	List(ctx context.Context, filter *ListFilter) ([]ScheduledRun, error)
	ListActive(ctx context.Context) ([]ScheduledRun, error)
	Update(ctx context.Context, sr *ScheduledRun) error
	Delete(ctx context.Context, id uint) error
	Toggle(ctx context.Context, id uint, active bool) error
}

// ListFilter for querying scheduled runs.
type ListFilter struct {
	ProjectID *uint
	ServiceID *uint
	IsActive  *bool
	Limit     int
	Offset    int
}
