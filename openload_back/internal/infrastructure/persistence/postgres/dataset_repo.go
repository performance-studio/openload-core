package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3/log"

	"gorm.io/gorm"

	domdataset "openload-backend/internal/domain/dataset"
	domproj "openload-backend/internal/domain/project"
)

type DatasetRepository struct {
	db *gorm.DB
}

func NewDatasetRepository(db *gorm.DB) domdataset.Repository {
	return &DatasetRepository{db: db}
}

func (r *DatasetRepository) Create(ctx context.Context, ds *domdataset.Dataset) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(ds).Error
	})
}

func (r *DatasetRepository) GetByID(ctx context.Context, id uint) (*domdataset.Dataset, error) {
	var ds domdataset.Dataset
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&ds).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domdataset.ErrDatasetNotFound
		}
		return nil, err
	}
	r.populateIIDs(ctx, &ds)
	return &ds, nil
}

func (r *DatasetRepository) GetByDatasetID(ctx context.Context, datasetID string) (*domdataset.Dataset, error) {
	var ds domdataset.Dataset
	if err := r.db.WithContext(ctx).Where("dataset_id = ?", datasetID).First(&ds).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domdataset.ErrDatasetNotFound
		}
		return nil, err
	}
	r.populateIIDs(ctx, &ds)
	return &ds, nil
}

func (r *DatasetRepository) List(ctx context.Context, filter *domdataset.ListFilter) ([]domdataset.Dataset, error) {
	var datasets []domdataset.Dataset
	query := r.db.WithContext(ctx)

	if filter.ProjectID != nil {
		query = query.Where("project_id = ?", *filter.ProjectID)
	}
	if filter.ServiceID != nil {
		query = query.Where("service_id = ?", *filter.ServiceID)
	}
	if filter.Scope != "" {
		query = query.Where("scope = ?", filter.Scope)
	}
	if filter.Visibility != "" {
		query = query.Where("visibility = ?", filter.Visibility)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Search != "" {
		query = query.Where("name ILIKE ?", fmt.Sprintf("%%%s%%", filter.Search))
	}

	if err := query.Order("created_at DESC").Limit(filter.Limit).Offset(filter.Offset).Find(&datasets).Error; err != nil {
		return nil, err
	}

	datasets = r.populateIIDsBatch(ctx, datasets)
	return datasets, nil
}

func (r *DatasetRepository) Update(ctx context.Context, ds *domdataset.Dataset) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Save(ds).Error
	})
}

func (r *DatasetRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&domdataset.Dataset{}).Where("id = ?", id).Delete(&domdataset.Dataset{}).Error
	})
}

func (r *DatasetRepository) populateIIDs(ctx context.Context, ds *domdataset.Dataset) {
	if ds.ProjectID != nil {
		var proj domproj.Project
		if err := r.db.WithContext(ctx).Where("id = ?", *ds.ProjectID).First(&proj).Error; err != nil {
			log.Warnw("dataset fetch project IID", "dataset_id", ds.ID, "error", err)
		} else {
			ds.ProjectIID = proj.IID
		}
	}
	if ds.ServiceID != nil {
		var svc domproj.Service
		if err := r.db.WithContext(ctx).Where("id = ?", *ds.ServiceID).First(&svc).Error; err != nil {
			log.Warnw("dataset fetch service IID", "dataset_id", ds.ID, "error", err)
		} else {
			ds.ServiceIID = svc.IID
		}
	}
}

func (r *DatasetRepository) populateIIDsBatch(ctx context.Context, datasets []domdataset.Dataset) []domdataset.Dataset {
	projIDSet := make(map[uint]struct{})
	svcIDSet := make(map[uint]struct{})

	for _, ds := range datasets {
		if ds.ProjectID != nil {
			projIDSet[*ds.ProjectID] = struct{}{}
		}
		if ds.ServiceID != nil {
			svcIDSet[*ds.ServiceID] = struct{}{}
		}
	}

	projectIDs := make([]uint, 0, len(projIDSet))
	for id := range projIDSet {
		projectIDs = append(projectIDs, id)
	}
	serviceIDs := make([]uint, 0, len(svcIDSet))
	for id := range svcIDSet {
		serviceIDs = append(serviceIDs, id)
	}

	var projects []domproj.Project
	if len(projectIDs) > 0 {
		if err := r.db.WithContext(ctx).Where("id IN ?", projectIDs).Find(&projects).Error; err != nil {
			log.Warnw("populate IIDs fetch projects", "error", err)
		}
	}

	var services []domproj.Service
	if len(serviceIDs) > 0 {
		if err := r.db.WithContext(ctx).Where("id IN ?", serviceIDs).Find(&services).Error; err != nil {
			log.Warnw("populate IIDs fetch services", "error", err)
		}
	}

	projMap := make(map[uint]domproj.Project)
	for _, p := range projects {
		projMap[p.ID] = p
	}

	svcMap := make(map[uint]domproj.Service)
	for _, s := range services {
		svcMap[s.ID] = s
	}

	for i := range datasets {
		if datasets[i].ProjectID != nil {
			if p, ok := projMap[*datasets[i].ProjectID]; ok {
				datasets[i].ProjectIID = p.IID
			}
		}
		if datasets[i].ServiceID != nil {
			if s, ok := svcMap[*datasets[i].ServiceID]; ok {
				datasets[i].ServiceIID = s.IID
			}
		}
	}
	return datasets
}
