package dataset

import "context"

type Repository interface {
	Create(ctx context.Context, ds *Dataset) error
	GetByID(ctx context.Context, id uint) (*Dataset, error)
	GetByDatasetID(ctx context.Context, datasetID string) (*Dataset, error)
	List(ctx context.Context, filter *ListFilter) ([]Dataset, error)
	Update(ctx context.Context, ds *Dataset) error
	Delete(ctx context.Context, id uint) error
}

type ListFilter struct {
	ProjectID  *uint
	ServiceID  *uint
	Scope      string
	Visibility string
	Status     string
	Search     string
	Limit      int
	Offset     int
}
