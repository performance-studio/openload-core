package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3/log"

	domdataset "openload-backend/internal/domain/dataset"
)

// runExecution executes a dataset's routes and persists the result.
// incrementVersion=true is used by Regenerate; false by first Execute.
// Dataset fields (TargetURL, CollectMode, etc.) are read once at entry —
// a concurrent Regenerate that writes new rows to the DB won't affect this run.
func (uc *UseCase) runExecution(ctx context.Context, ds *domdataset.Dataset, incrementVersion bool) (*DatasetResponse, error) {
	// Acquire execution slot; reject immediately if at capacity.
	select {
	case uc.executionSem <- struct{}{}:
		defer func() { <-uc.executionSem }()
	default:
		return nil, fmt.Errorf("too many concurrent executions — try again shortly")
	}

	mainRoutes, preRoutes, postRoutes, extractors, err := uc.unmarshalRoutes(ds)
	if err != nil {
		return nil, err
	}

	ds.Status = domdataset.StatusRunning
	if err := uc.repo.Update(ctx, ds); err != nil {
		log.Warnw("dataset set status running", "dataset_id", ds.DatasetID, "error", err)
	}

	execCtx, cancel := context.WithTimeout(ctx, maxExecutionDuration)
	defer cancel()

	var rows []map[string]any
	var execErr error

	if ds.CollectMode == "batch" {
		rows, execErr = uc.executeBatchMode(execCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, ds.BatchArrayPath)
	} else {
		rows, execErr = uc.executeRepeatMode(execCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, ds.RepeatCount)
	}

	if execErr != nil {
		ds.Status = domdataset.StatusFailed
		ds.ErrorMessage = execErr.Error()
		// Use a detached context so a cancelled HTTP request doesn't prevent the
		// status=failed write. Without this, client disconnect leaves the dataset
		// permanently stuck in StatusRunning.
		cleanupCtx := context.WithoutCancel(ctx)
		if updateErr := uc.repo.Update(cleanupCtx, ds); updateErr != nil {
			log.Warnw("dataset set status failed", "dataset_id", ds.DatasetID, "error", updateErr)
		}
		return nil, execErr
	}

	columns := make([]string, len(extractors))
	for i, ext := range extractors {
		columns[i] = ext.Column
	}
	columnsJSON, err := json.Marshal(columns)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal columns: %w", err)
	}
	rowsJSON, err := json.Marshal(rows)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal rows: %w", err)
	}
	ds.ColumnsJSON = string(columnsJSON)
	ds.RowsJSON = string(rowsJSON)
	ds.RowCount = len(rows)
	ds.Status = domdataset.StatusCompleted
	ds.ErrorMessage = ""
	if incrementVersion {
		ds.Version++
	}

	// Use a detached context so a cancelled HTTP request (client disconnect) doesn't
	// prevent persisting the completed result. Mirrors the failure-path fix above.
	if err := uc.repo.Update(context.WithoutCancel(ctx), ds); err != nil {
		return nil, err
	}

	return uc.entityToResponse(ds)
}

func (uc *UseCase) ExecuteDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if ds.Status == domdataset.StatusRunning {
		return nil, domdataset.ErrDatasetNotReady
	}
	return uc.runExecution(ctx, ds, false)
}

func (uc *UseCase) PreviewDataset(ctx context.Context, datasetID string) (*PreviewResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	mainRoutes, preRoutes, postRoutes, extractors, err := uc.unmarshalRoutes(ds)
	if err != nil {
		return nil, err
	}

	// Preview is one iteration; cap at 2 minutes to prevent hanging.
	previewCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var rows []map[string]any
	var previewErr error

	if ds.CollectMode == "batch" {
		rows, previewErr = uc.executeBatchMode(previewCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, ds.BatchArrayPath)
	} else {
		rows, previewErr = uc.executeRepeatMode(previewCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, 1)
	}

	if previewErr != nil {
		return &PreviewResponse{
			Rows:  []map[string]any{},
			Error: previewErr.Error(),
		}, nil
	}

	const maxPreviewRows = 10
	if len(rows) > maxPreviewRows {
		rows = rows[:maxPreviewRows]
	}

	return &PreviewResponse{
		Rows:  rows,
		Error: "",
	}, nil
}

func (uc *UseCase) RegenerateDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if ds.Status == domdataset.StatusRunning {
		return nil, domdataset.ErrDatasetNotReady
	}
	return uc.runExecution(ctx, ds, true)
}

func (uc *UseCase) CloneDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	source, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	// Copies rows only if the source is completed; otherwise start fresh as a draft.
	cloneStatus := domdataset.StatusDraft
	cloneColumnsJSON := "[]"
	cloneRowsJSON := "[]"
	cloneRowCount := 0
	if source.Status == domdataset.StatusCompleted {
		cloneStatus = domdataset.StatusCompleted
		cloneColumnsJSON = source.ColumnsJSON
		cloneRowsJSON = source.RowsJSON
		cloneRowCount = source.RowCount
	}

	clone := &domdataset.Dataset{
		DatasetID:      domdataset.GenerateDatasetID(),
		Name:           source.Name + " (copy)",
		Description:    source.Description,
		TargetURL:      source.TargetURL,
		RoutesJSON:     source.RoutesJSON,
		ExtractorsJSON: source.ExtractorsJSON,
		PreRoutesJSON:  source.PreRoutesJSON,
		PostRoutesJSON: source.PostRoutesJSON,
		CollectMode:    source.CollectMode,
		RepeatCount:    source.RepeatCount,
		BatchArrayPath: source.BatchArrayPath,
		ColumnsJSON:    cloneColumnsJSON,
		RowsJSON:       cloneRowsJSON,
		RowCount:       cloneRowCount,
		Status:         cloneStatus,
		Version:        1,
		Scope:          source.Scope,
		Visibility:     source.Visibility,
		RetentionDays:  source.RetentionDays,
		ProjectID:      source.ProjectID,
		ServiceID:      source.ServiceID,
		ProjectIID:     source.ProjectIID,
		ServiceIID:     source.ServiceIID,
	}

	if err := uc.repo.Create(ctx, clone); err != nil {
		return nil, err
	}

	return uc.entityToResponse(clone)
}
