package postgres

import (
	"context"

	domseq "openload-backend/internal/domain/sequence"
	domproj "openload-backend/internal/domain/project"
	"gorm.io/gorm"
)

// SequenceRepository implements domseq.Repository.
type SequenceRepository struct {
	db *gorm.DB
}

// NewSequenceRepository creates a new SequenceRepository.
func NewSequenceRepository(db *gorm.DB) domseq.Repository {
	return &SequenceRepository{db: db}
}

// Create creates a new sequence.
func (r *SequenceRepository) Create(ctx context.Context, seq *domseq.Sequence) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Create(seq).Error
	})
}

// GetByID retrieves a sequence by ID.
func (r *SequenceRepository) GetByID(ctx context.Context, id uint) (*domseq.Sequence, error) {
	var seq domseq.Sequence
	result := r.db.WithContext(ctx).Where("id = ?", id).First(&seq)
	if result.Error == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if result.Error != nil {
		return nil, result.Error
	}
	r.populateIIDs(ctx, []domseq.Sequence{seq})
	return &seq, nil
}

// GetBySequenceID retrieves a sequence by sequence_id.
func (r *SequenceRepository) GetBySequenceID(ctx context.Context, sequenceID string) (*domseq.Sequence, error) {
	var seq domseq.Sequence
	result := r.db.WithContext(ctx).Where("sequence_id = ?", sequenceID).First(&seq)
	if result.Error == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if result.Error != nil {
		return nil, result.Error
	}
	r.populateIIDs(ctx, []domseq.Sequence{seq})
	return &seq, nil
}

// List retrieves sequences matching the filter.
func (r *SequenceRepository) List(ctx context.Context, filter *domseq.ListFilter) ([]domseq.Sequence, error) {
	var sequences []domseq.Sequence
	query := r.db.WithContext(ctx)

	if filter.ProjectID != nil {
		query = query.Where("project_id = ?", *filter.ProjectID)
	}
	if filter.ServiceID != nil {
		query = query.Where("service_id = ?", *filter.ServiceID)
	}

	result := query.Order("created_at desc").Limit(filter.Limit).Offset(filter.Offset).Find(&sequences)
	if result.Error != nil {
		return nil, result.Error
	}

	r.populateIIDs(ctx, sequences)
	return sequences, nil
}

// Update updates an existing sequence.
func (r *SequenceRepository) Update(ctx context.Context, seq *domseq.Sequence) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(seq).Save(seq).Error
	})
}

// Delete soft-deletes a sequence.
func (r *SequenceRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Model(&domseq.Sequence{}).Where("id = ?", id).Delete(&domseq.Sequence{}).Error
	})
}

// --- Private helpers ---

func (r *SequenceRepository) populateIIDs(ctx context.Context, sequences []domseq.Sequence) {
	projectIDs := make([]uint, 0)
	serviceIDs := make([]uint, 0)
	projectIDMap := make(map[uint]bool)
	serviceIDMap := make(map[uint]bool)

	for _, seq := range sequences {
		if seq.ProjectID != nil && !projectIDMap[*seq.ProjectID] {
			projectIDs = append(projectIDs, *seq.ProjectID)
			projectIDMap[*seq.ProjectID] = true
		}
		if seq.ServiceID != nil && !serviceIDMap[*seq.ServiceID] {
			serviceIDs = append(serviceIDs, *seq.ServiceID)
			serviceIDMap[*seq.ServiceID] = true
		}
	}

	projectsByID := make(map[uint]domproj.Project)
	servicesByID := make(map[uint]domproj.Service)

	if len(projectIDs) > 0 {
		var projects []domproj.Project
		r.db.Where("id IN ?", projectIDs).Find(&projects)
		for _, p := range projects {
			projectsByID[p.ID] = p
		}
	}

	if len(serviceIDs) > 0 {
		var services []domproj.Service
		r.db.Where("id IN ?", serviceIDs).Find(&services)
		for _, s := range services {
			servicesByID[s.ID] = s
		}
	}

	for i := range sequences {
		if sequences[i].ProjectID != nil {
			if proj, ok := projectsByID[*sequences[i].ProjectID]; ok {
				sequences[i].ProjectIID = proj.IID
			}
		}
		if sequences[i].ServiceID != nil {
			if svc, ok := servicesByID[*sequences[i].ServiceID]; ok {
				sequences[i].ServiceIID = svc.IID
			}
		}
	}
}
