package scheduled

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	appanalytics "openload-backend/internal/application/analytics"
	domproject "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"

	"github.com/robfig/cron/v3"
)

// ErrNotFound is returned when a scheduled run does not exist.
var ErrNotFound = errors.New("scheduled run not found")

// ErrValidation is returned for input validation failures (client errors).
var ErrValidation = errors.New("validation")

// UseCase handles scheduled run operations.
type UseCase struct {
	scheduledRepo domscheduled.Repository
	projectRepo   domproject.Repository
	analyticsUC   *appanalytics.Usecase
}

// NewUseCase creates a new scheduled run use case.
func NewUseCase(
	scheduledRepo domscheduled.Repository,
	projectRepo domproject.Repository,
	analyticsUC *appanalytics.Usecase,
) *UseCase {
	return &UseCase{
		scheduledRepo: scheduledRepo,
		projectRepo:   projectRepo,
		analyticsUC:   analyticsUC,
	}
}

// CreateScheduledRun creates a new scheduled run.
func (uc *UseCase) CreateScheduledRun(ctx context.Context, req *CreateScheduledRunRequest) (*ScheduledRunResponse, error) {
	if req.CronExpression == "" {
		return nil, fmt.Errorf("cron_expression is required")
	}
	if req.LoadShape.DurationSeconds <= 0 {
		return nil, fmt.Errorf("load_shape.duration_seconds must be greater than 0")
	}

	projectIID, serviceIID, err := uc.resolveProjectService(req.ProjectIID, req.ServiceIID, &req.ProjectID, &req.ServiceID)
	if err != nil {
		return nil, err
	}

	// Check uniqueness constraint: (project_id, service_id, cron_expression)
	existing, err := uc.scheduledRepo.List(ctx, &domscheduled.ListFilter{
		ProjectID: req.ProjectID,
		ServiceID: req.ServiceID,
	})
	if err == nil {
		for _, e := range existing {
			if e.CronExpression == req.CronExpression {
				return nil, fmt.Errorf("scheduled run already exists for this project/service with this cron expression")
			}
		}
	}

	kind := req.Kind
	if kind == "" {
		kind = "http"
	}

	configJSON, err := buildConfigJSON(
		kind,
		req.Name,
		req.TargetURL,
		req.LoadProfile,
		req.LoadMode,
		req.LoadShape,
		projectIID,
		serviceIID,
		req.WebSocketFailurePercentage,
		req.Routes,
		req.Scenarios,
		req.GlobalPreHook,
		req.GlobalPostHook,
		req.SubRuns,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}

	nextRunAt, err := calculateNextRunTime(req.CronExpression)
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}

	sr := &domscheduled.ScheduledRun{
		ScheduledRunID:  domscheduled.GenerateScheduledRunID(),
		Name:            req.Name,
		Kind:            kind,
		TargetURL:       req.TargetURL,
		LoadProfile:     req.LoadProfile,
		LoadMode:        req.LoadMode,
		LoadValue:       req.LoadShape.LoadValue,
		RampUpSeconds:   req.LoadShape.RampUpSeconds,
		DurationSeconds: req.LoadShape.DurationSeconds,
		ConfigJSON:      string(configJSON),
		CronExpression:  req.CronExpression,
		IsActive:        true,
		ProjectID:       req.ProjectID,
		ServiceID:       req.ServiceID,
		ProjectIID:      projectIID,
		ServiceIID:      serviceIID,
		NextRunAt:       nextRunAt,
	}

	if err := uc.scheduledRepo.Create(ctx, sr); err != nil {
		return nil, fmt.Errorf("failed to create scheduled run: %w", err)
	}

	return entityToResponse(sr), nil
}

// GetScheduledRun retrieves a scheduled run by ID.
func (uc *UseCase) GetScheduledRun(ctx context.Context, scheduledRunID string) (*ScheduledRunResponse, error) {
	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return nil, err
	}
	if sr == nil {
		return nil, ErrNotFound
	}
	return entityToResponse(sr), nil
}

// ListScheduledRuns retrieves scheduled runs with optional filtering.
func (uc *UseCase) ListScheduledRuns(ctx context.Context, req *ListScheduledRunsRequest) ([]ScheduledRunResponse, error) {
	filter := &domscheduled.ListFilter{
		Limit:  req.Limit,
		Offset: req.Offset,
	}

	if req.ProjectIID != "" && req.ProjectIID != "all" {
		project, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err != nil || project == nil {
			return nil, fmt.Errorf("project not found: %s", req.ProjectIID)
		}
		filter.ProjectID = &project.ID

		if req.ServiceIID != "" && req.ServiceIID != "all" {
			for _, svc := range project.Services {
				if svc.IID == req.ServiceIID {
					filter.ServiceID = &svc.ID
					break
				}
			}
		}
	}

	if req.IsActive != nil {
		filter.IsActive = req.IsActive
	}

	srs, err := uc.scheduledRepo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	responses := make([]ScheduledRunResponse, len(srs))
	for i, sr := range srs {
		responses[i] = *entityToResponse(&sr)
	}
	return responses, nil
}

// DeleteScheduledRun deletes a scheduled run by ID.
func (uc *UseCase) DeleteScheduledRun(ctx context.Context, id uint) error {
	return uc.scheduledRepo.Delete(ctx, id)
}

// DeleteScheduledRunByID deletes a scheduled run by scheduled_run_id and cascade-deletes all its execution runs.
func (uc *UseCase) DeleteScheduledRunByID(ctx context.Context, scheduledRunID string) error {
	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return err
	}
	if sr == nil {
		return ErrNotFound
	}

	// Cascade-delete all execution runs linked to this scheduled run in bulk.
	if err := uc.analyticsUC.BulkDeleteScheduledRunExecutions(scheduledRunID); err != nil {
		return fmt.Errorf("failed to delete execution runs for scheduled run %s: %w", scheduledRunID, err)
	}

	return uc.scheduledRepo.Delete(ctx, sr.ID)
}

// ToggleScheduledRunByID toggles the active status of a scheduled run by scheduled_run_id.
// Returns the updated entity so callers can refresh their state without an extra GET.
// Also persists next_run_at to DB so the scheduler always has an accurate trigger time.
func (uc *UseCase) ToggleScheduledRunByID(ctx context.Context, scheduledRunID string, active bool) (*ScheduledRunResponse, error) {
	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return nil, err
	}
	if sr == nil {
		return nil, ErrNotFound
	}

	sr.IsActive = active
	if !active {
		sr.NextRunAt = nil
	} else {
		nextRun, calcErr := calculateNextRunTime(sr.CronExpression)
		if calcErr != nil {
			return nil, fmt.Errorf("invalid cron expression %q: %w", sr.CronExpression, calcErr)
		}
		sr.NextRunAt = nextRun
	}

	if err := uc.scheduledRepo.Toggle(ctx, sr.ID, active, sr.NextRunAt); err != nil {
		return nil, err
	}
	return entityToResponse(sr), nil
}

// UpdateScheduledRun updates an existing scheduled run.
func (uc *UseCase) UpdateScheduledRun(ctx context.Context, scheduledRunID string, req *UpdateScheduledRunRequest) (*ScheduledRunResponse, error) {
	if req.CronExpression == "" {
		return nil, fmt.Errorf("%w: cron_expression is required", ErrValidation)
	}

	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return nil, err
	}
	if sr == nil {
		return nil, ErrNotFound
	}

	// If duration_seconds is absent or zero in the request, fall back to the
	// stored value so legacy runs (created before validation was added) remain editable.
	if req.LoadShape.DurationSeconds <= 0 {
		req.LoadShape.DurationSeconds = sr.DurationSeconds
	}
	if req.LoadShape.DurationSeconds <= 0 {
		return nil, fmt.Errorf("%w: load_shape.duration_seconds must be greater than 0", ErrValidation)
	}

	projectIID, serviceIID, err := uc.resolveProjectService(req.ProjectIID, req.ServiceIID, &req.ProjectID, &req.ServiceID)
	if err != nil {
		return nil, err
	}

	// Keep the existing kind (protocol is not editable after creation)
	configJSON, err := buildConfigJSON(
		sr.Kind,
		req.Name,
		req.TargetURL,
		req.LoadProfile,
		req.LoadMode,
		req.LoadShape,
		projectIID,
		serviceIID,
		req.WebSocketFailurePercentage,
		req.Routes,
		req.Scenarios,
		req.GlobalPreHook,
		req.GlobalPostHook,
		req.SubRuns,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}

	var nextRunAt *time.Time
	if req.CronExpression != sr.CronExpression {
		newNextRun, err := calculateNextRunTime(req.CronExpression)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid cron expression: %v", ErrValidation, err)
		}
		nextRunAt = newNextRun
	} else {
		nextRunAt = sr.NextRunAt
	}

	sr.Name = req.Name
	sr.TargetURL = req.TargetURL
	sr.LoadProfile = req.LoadProfile
	sr.LoadMode = req.LoadMode
	sr.LoadValue = req.LoadShape.LoadValue
	sr.RampUpSeconds = req.LoadShape.RampUpSeconds
	sr.DurationSeconds = req.LoadShape.DurationSeconds
	sr.ConfigJSON = string(configJSON)
	sr.CronExpression = req.CronExpression
	sr.ProjectID = req.ProjectID
	sr.ServiceID = req.ServiceID
	sr.ProjectIID = projectIID
	sr.ServiceIID = serviceIID
	sr.NextRunAt = nextRunAt

	if err := uc.scheduledRepo.Update(ctx, sr); err != nil {
		return nil, fmt.Errorf("failed to update scheduled run: %w", err)
	}

	return entityToResponse(sr), nil
}

func (uc *UseCase) resolveProjectService(projectIID, serviceIID string, projectID, serviceID **uint) (string, string, error) {
	if projectIID == "" {
		return "", "", nil
	}
	project, err := uc.projectRepo.GetProject(projectIID)
	if err != nil || project == nil {
		return "", "", fmt.Errorf("project not found: %s", projectIID)
	}
	*projectID = &project.ID

	if serviceIID == "" {
		return project.IID, "", nil
	}
	for _, svc := range project.Services {
		if svc.IID == serviceIID {
			*serviceID = &svc.ID
			return project.IID, svc.IID, nil
		}
	}
	return "", "", fmt.Errorf("service not found: %s", serviceIID)
}

// buildConfigJSON builds the config JSON stored in the scheduled run record.
// Routes and Scenarios are accepted as raw JSON to preserve all fields without loss.
func buildConfigJSON(kind, name, targetURL, loadProfile, loadMode string,
	loadShape LoadShapeRequest, projectIID, serviceIID string,
	wsFail int, routes, scenarios, globalPreHook, globalPostHook, subRuns json.RawMessage) ([]byte, error) {

	configMap := map[string]interface{}{
		"name":         name,
		"kind":         kind,
		"target_url":   targetURL,
		"load_profile": loadProfile,
		"load_mode":    loadMode,
		"load_shape":   loadShape,
		"project_iid":  projectIID,
		"service_iid":  serviceIID,
	}
	if wsFail > 0 {
		configMap["ws_failure_percentage"] = wsFail
	}
	if len(routes) > 0 && string(routes) != "null" {
		var r interface{}
		if err := json.Unmarshal(routes, &r); err != nil {
			return nil, fmt.Errorf("invalid routes JSON: %w", err)
		}
		configMap["routes"] = r
	}
	if len(scenarios) > 0 && string(scenarios) != "null" {
		var s interface{}
		if err := json.Unmarshal(scenarios, &s); err != nil {
			return nil, fmt.Errorf("invalid scenarios JSON: %w", err)
		}
		configMap["scenarios"] = s
	}
	if len(globalPreHook) > 0 && string(globalPreHook) != "null" {
		var hook interface{}
		if err := json.Unmarshal(globalPreHook, &hook); err != nil {
			return nil, fmt.Errorf("invalid global_pre_hook JSON: %w", err)
		}
		configMap["global_pre_hook"] = hook
	}
	if len(globalPostHook) > 0 && string(globalPostHook) != "null" {
		var hook interface{}
		if err := json.Unmarshal(globalPostHook, &hook); err != nil {
			return nil, fmt.Errorf("invalid global_post_hook JSON: %w", err)
		}
		configMap["global_post_hook"] = hook
	}
	if len(subRuns) > 0 && string(subRuns) != "null" {
		var runs interface{}
		if err := json.Unmarshal(subRuns, &runs); err != nil {
			return nil, fmt.Errorf("invalid sub_runs JSON: %w", err)
		}
		configMap["sub_runs"] = runs
	}
	return json.Marshal(configMap)
}

// entityToResponse converts a ScheduledRun domain entity to a response DTO.
// Routes and Scenarios are extracted from config_json so all fields are preserved.
func entityToResponse(sr *domscheduled.ScheduledRun) *ScheduledRunResponse {
	resp := &ScheduledRunResponse{
		ID:              sr.ID,
		ScheduledRunID:  sr.ScheduledRunID,
		Name:            sr.Name,
		Kind:            sr.Kind,
		TargetURL:       sr.TargetURL,
		LoadProfile:     sr.LoadProfile,
		LoadMode:        sr.LoadMode,
		LoadValue:       sr.LoadValue,
		RampUpSeconds:   sr.RampUpSeconds,
		DurationSeconds: sr.DurationSeconds,
		CronExpression:  sr.CronExpression,
		IsActive:        sr.IsActive,
		ProjectIID:      sr.ProjectIID,
		ServiceIID:      sr.ServiceIID,
		LastRunAt:       sr.LastRunAt,
		NextRunAt:       sr.NextRunAt,
		CreatedAt:       sr.CreatedAt,
		UpdatedAt:       sr.UpdatedAt,
	}

	if sr.ConfigJSON != "" {
		var rawConfig map[string]json.RawMessage
		if err := json.Unmarshal([]byte(sr.ConfigJSON), &rawConfig); err == nil {
			if routesRaw, ok := rawConfig["routes"]; ok {
				var routes []map[string]interface{}
				if err := json.Unmarshal(routesRaw, &routes); err == nil {
					resp.Routes = routes
				}
			}
			if scenariosRaw, ok := rawConfig["scenarios"]; ok {
				var scenarios []map[string]interface{}
				if err := json.Unmarshal(scenariosRaw, &scenarios); err == nil && len(scenarios) > 0 {
					resp.Scenarios = scenarios
				}
			}
			if wsFail, ok := rawConfig["ws_failure_percentage"]; ok {
				var pct int
				if err := json.Unmarshal(wsFail, &pct); err == nil {
					resp.WebSocketFailurePercentage = pct
				}
			}
			if globalPreHookRaw, ok := rawConfig["global_pre_hook"]; ok {
				var hook map[string]interface{}
				if err := json.Unmarshal(globalPreHookRaw, &hook); err == nil {
					resp.GlobalPreHook = hook
				}
			}
			if globalPostHookRaw, ok := rawConfig["global_post_hook"]; ok {
				var hook map[string]interface{}
				if err := json.Unmarshal(globalPostHookRaw, &hook); err == nil {
					resp.GlobalPostHook = hook
				}
			}
			if subRunsRaw, ok := rawConfig["sub_runs"]; ok {
				var subRuns []map[string]interface{}
				if err := json.Unmarshal(subRunsRaw, &subRuns); err == nil && len(subRuns) > 0 {
					resp.SubRuns = subRuns
				}
			}
		}
	}

	return resp
}

// calculateNextRunTime calculates the next execution time for a cron expression.
// Expects standard 5-field cron format: minute hour day month day-of-week
func calculateNextRunTime(cronExpr string) (*time.Time, error) {
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	schedule, err := parser.Parse(cronExpr)
	if err != nil {
		return nil, err
	}
	nextTime := schedule.Next(time.Now())
	return &nextTime, nil
}
