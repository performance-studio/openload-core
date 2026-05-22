package sequence

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/gofiber/fiber/v3/log"

	domseq "openload-backend/internal/domain/sequence"
	domproj "openload-backend/internal/domain/project"
)

// UseCase encapsulates business logic for sequences.
type UseCase struct {
	repo        domseq.Repository
	projectRepo domproj.Repository
}

// NewUseCase creates a new UseCase instance.
func NewUseCase(repo domseq.Repository, projectRepo domproj.Repository) *UseCase {
	return &UseCase{
		repo:        repo,
		projectRepo: projectRepo,
	}
}

// CreateSequence creates a new sequence.
func (uc *UseCase) CreateSequence(ctx context.Context, req *CreateSequenceRequest) (*SequenceResponse, error) {
	if req.Name == "" {
		return nil, domseq.ErrInvalidName
	}
	if len(req.Steps) == 0 {
		return nil, domseq.ErrInvalidSteps
	}

	seq := &domseq.Sequence{
		SequenceID: domseq.GenerateSequenceID(),
		Name:       req.Name,
	}

	// Resolve project and service IIDs
	if req.ProjectIID != "" {
		proj, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err != nil || proj == nil {
			return nil, fmt.Errorf("project not found: %s", req.ProjectIID)
		}
		seq.ProjectID = &proj.ID
		seq.ProjectIID = proj.IID

		if req.ServiceIID != "" {
			var found bool
			for _, svc := range proj.Services {
				if svc.IID == req.ServiceIID {
					seq.ServiceID = &svc.ID
					seq.ServiceIID = svc.IID
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("service not found: %s", req.ServiceIID)
			}
		}
	}

	// Marshal steps to JSON
	stepsJSON, err := json.Marshal(req.Steps)
	if err != nil {
		return nil, fmt.Errorf("marshal steps: %w", err)
	}
	seq.StepsJSON = string(stepsJSON)

	// Persist
	if err := uc.repo.Create(ctx, seq); err != nil {
		return nil, err
	}

	return uc.entityToResponse(seq, req.Steps)
}

// GetSequence retrieves a sequence by ID.
func (uc *UseCase) GetSequence(ctx context.Context, sequenceID string) (*SequenceResponse, error) {
	seq, err := uc.repo.GetBySequenceID(ctx, sequenceID)
	if err != nil {
		return nil, err
	}
	if seq == nil {
		return nil, domseq.ErrSequenceNotFound
	}

	// Unmarshal steps
	var steps []domseq.Step
	if err := json.Unmarshal([]byte(seq.StepsJSON), &steps); err != nil {
		log.Warnw("unmarshal sequence steps", "sequence_id", sequenceID, "error", err)
		steps = []domseq.Step{}
	}

	return uc.entityToResponse(seq, steps)
}

// ListSequences lists sequences with optional filters.
func (uc *UseCase) ListSequences(ctx context.Context, req *ListSequencesRequest) ([]SequenceResponse, error) {
	filter := &domseq.ListFilter{
		Limit:  req.Limit,
		Offset: req.Offset,
	}

	// Resolve project/service IIDs to IDs
	if req.ProjectIID != "" {
		proj, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err != nil {
			return nil, err
		}
		if proj == nil {
			return nil, fmt.Errorf("project not found: %s", req.ProjectIID)
		}
		filter.ProjectID = &proj.ID

		if req.ServiceIID != "" {
			var found bool
			for _, svc := range proj.Services {
				if svc.IID == req.ServiceIID {
					filter.ServiceID = &svc.ID
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("service not found: %s/%s", req.ProjectIID, req.ServiceIID)
			}
		}
	}

	sequences, err := uc.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	// Unmarshal steps
	responses := make([]SequenceResponse, len(sequences))
	for i, seq := range sequences {
		var steps []domseq.Step
		if err := json.Unmarshal([]byte(seq.StepsJSON), &steps); err != nil {
			log.Warnw("unmarshal sequence steps", "sequence_id", seq.SequenceID, "error", err)
			steps = []domseq.Step{}
		}

		resp, _ := uc.entityToResponse(&seq, steps)
		responses[i] = *resp
	}
	return responses, nil
}

// UpdateSequence updates an existing sequence.
func (uc *UseCase) UpdateSequence(ctx context.Context, sequenceID string, req *UpdateSequenceRequest) (*SequenceResponse, error) {
	seq, err := uc.repo.GetBySequenceID(ctx, sequenceID)
	if err != nil {
		return nil, err
	}
	if seq == nil {
		return nil, domseq.ErrSequenceNotFound
	}

	if req.Name != "" {
		seq.Name = req.Name
	}

	// Resolve project and service IIDs
	if req.ProjectIID != "" {
		proj, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err != nil || proj == nil {
			return nil, fmt.Errorf("project not found: %s", req.ProjectIID)
		}
		seq.ProjectID = &proj.ID
		seq.ProjectIID = proj.IID

		if req.ServiceIID != "" {
			var found bool
			for _, svc := range proj.Services {
				if svc.IID == req.ServiceIID {
					seq.ServiceID = &svc.ID
					seq.ServiceIID = svc.IID
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("service not found: %s", req.ServiceIID)
			}
		}
	}

	// Marshal steps
	stepsJSON, err := json.Marshal(req.Steps)
	if err != nil {
		return nil, fmt.Errorf("marshal steps: %w", err)
	}
	seq.StepsJSON = string(stepsJSON)

	// Persist
	if err := uc.repo.Update(ctx, seq); err != nil {
		return nil, err
	}

	return uc.entityToResponse(seq, req.Steps)
}

// DeleteSequence deletes a sequence.
func (uc *UseCase) DeleteSequence(ctx context.Context, sequenceID string) error {
	seq, err := uc.repo.GetBySequenceID(ctx, sequenceID)
	if err != nil {
		return err
	}
	if seq == nil {
		return domseq.ErrSequenceNotFound
	}

	return uc.repo.Delete(ctx, seq.ID)
}

// --- Private helpers ---

func (uc *UseCase) entityToResponse(seq *domseq.Sequence, steps []domseq.Step) (*SequenceResponse, error) {
	return &SequenceResponse{
		SequenceID: seq.SequenceID,
		Name:       seq.Name,
		Steps:      steps,
		ProjectIID: seq.ProjectIID,
		ServiceIID: seq.ServiceIID,
		CreatedAt:  seq.CreatedAt.Format("2006-01-02T15:04:05Z"),
		UpdatedAt:  seq.UpdatedAt.Format("2006-01-02T15:04:05Z"),
	}, nil
}
