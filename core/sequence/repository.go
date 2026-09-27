package sequence

import "context"

// Repository defines persistence operations for Sequence aggregates.
type Repository interface {
	Create(ctx context.Context, seq *Sequence) error
	GetByID(ctx context.Context, id uint) (*Sequence, error)
	GetBySequenceID(ctx context.Context, sequenceID string) (*Sequence, error)
	List(ctx context.Context, filter *ListFilter) ([]Sequence, error)
	Update(ctx context.Context, seq *Sequence) error
	Delete(ctx context.Context, id uint) error
}

// ListFilter captures optional filters for Sequence list queries.
type ListFilter struct {
	ProjectID *uint
	ServiceID *uint
	Limit     int
	Offset    int
}
