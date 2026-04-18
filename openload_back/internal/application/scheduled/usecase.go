package scheduled

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
	appanalytics "openload-backend/internal/application/analytics"
	domproject "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
)

// UseCase handles scheduled run operations.
type UseCase struct {
	scheduledRepo domscheduled.Repository
	projectRepo   domproject.Repository
	analyticsUC  *appanalytics.Usecase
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
		analyticsUC:  analyticsUC,
	}
}

// CreateScheduledRun creates a new scheduled run.
func (uc *UseCase) CreateScheduledRun(ctx context.Context, req *CreateScheduledRunRequest) (*ScheduledRunResponse, error) {
	// Validate cron expression (basic validation)
	if req.CronExpression == "" {
		return nil, fmt.Errorf("cron_expression is required")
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

	// Build config JSON from analytics request format
	analyticsReq := &appanalytics.CreateRunRequest{
		Name:        req.Name,
		Kind:        req.Kind,
		TargetURL:   req.TargetURL,
		LoadProfile: req.LoadProfile,
		LoadMode:    req.LoadMode,
		LoadShape: appanalytics.LoadShapeRequest{
			LoadValue:       req.LoadShape.LoadValue,
			RampUpSeconds:   req.LoadShape.RampUpSeconds,
			DurationSeconds: req.LoadShape.DurationSeconds,
		},
		Routes:    convertRoutes(req.Routes),
		ProjectID: req.ProjectID,
		ServiceID: req.ServiceID,
	}

	configJSON, err := json.Marshal(analyticsReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}

	// Calculate next run time from cron expression
	nextRunAt, err := calculateNextRunTime(req.CronExpression)
	if err != nil {
		return nil, fmt.Errorf("invalid cron expression: %w", err)
	}

	sr := &domscheduled.ScheduledRun{
		ScheduledRunID:  domscheduled.GenerateScheduledRunID(),
		Name:            req.Name,
		Kind:            req.Kind,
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
		return nil, fmt.Errorf("scheduled run not found")
	}
	return entityToResponse(sr), nil
}

// ListScheduledRuns retrieves scheduled runs with optional filtering.
func (uc *UseCase) ListScheduledRuns(ctx context.Context, req *ListScheduledRunsRequest) ([]ScheduledRunResponse, error) {
	filter := &domscheduled.ListFilter{
		Limit:  req.Limit,
		Offset: req.Offset,
	}

	// Resolve project IID if provided (skip if "all")
	if req.ProjectIID != "" && req.ProjectIID != "all" {
		project, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err != nil || project == nil {
			return nil, fmt.Errorf("project not found: %s", req.ProjectIID)
		}
		filter.ProjectID = &project.ID

		// Resolve service IID if provided (skip if "all")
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

// DeleteScheduledRunByID deletes a scheduled run by scheduled_run_id.
func (uc *UseCase) DeleteScheduledRunByID(ctx context.Context, scheduledRunID string) error {
	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return err
	}
	if sr == nil {
		return fmt.Errorf("scheduled run not found")
	}
	return uc.scheduledRepo.Delete(ctx, sr.ID)
}

// ToggleScheduledRun toggles the active status of a scheduled run.
func (uc *UseCase) ToggleScheduledRun(ctx context.Context, id uint, active bool) error {
	return uc.scheduledRepo.Toggle(ctx, id, active)
}

// ToggleScheduledRunByID toggles the active status of a scheduled run by scheduled_run_id.
func (uc *UseCase) ToggleScheduledRunByID(ctx context.Context, scheduledRunID string, active bool) error {
	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return err
	}
	if sr == nil {
		return fmt.Errorf("scheduled run not found")
	}
	return uc.scheduledRepo.Toggle(ctx, sr.ID, active)
}

// UpdateScheduledRun updates an existing scheduled run.
func (uc *UseCase) UpdateScheduledRun(ctx context.Context, scheduledRunID string, req *UpdateScheduledRunRequest) (*ScheduledRunResponse, error) {
	if req.CronExpression == "" {
		return nil, fmt.Errorf("cron_expression is required")
	}

	sr, err := uc.scheduledRepo.GetByScheduledRunID(ctx, scheduledRunID)
	if err != nil {
		return nil, err
	}
	if sr == nil {
		return nil, fmt.Errorf("scheduled run not found")
	}

	projectIID, serviceIID, err := uc.resolveProjectService(req.ProjectIID, req.ServiceIID, &req.ProjectID, &req.ServiceID)
	if err != nil {
		return nil, err
	}

	// Build config JSON from request format
	analyticsReq := &appanalytics.CreateRunRequest{
		Name:        req.Name,
		Kind:        sr.Kind, // Keep existing kind (not editable)
		TargetURL:   req.TargetURL,
		LoadProfile: req.LoadProfile,
		LoadMode:    req.LoadMode,
		LoadShape: appanalytics.LoadShapeRequest{
			LoadValue:       req.LoadShape.LoadValue,
			RampUpSeconds:   req.LoadShape.RampUpSeconds,
			DurationSeconds: req.LoadShape.DurationSeconds,
		},
		Routes:    convertRoutes(req.Routes),
		ProjectID: req.ProjectID,
		ServiceID: req.ServiceID,
	}

	configJSON, err := json.Marshal(analyticsReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal config: %w", err)
	}

	// Calculate next run time from updated cron expression
	var nextRunAt *time.Time
	if req.CronExpression != sr.CronExpression {
		newNextRun, err := calculateNextRunTime(req.CronExpression)
		if err != nil {
			return nil, fmt.Errorf("invalid cron expression: %w", err)
		}
		nextRunAt = newNextRun
	} else {
		nextRunAt = sr.NextRunAt
	}

	// Update fields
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

// Helper functions

// resolveProjectService resolves project/service IIDs to integer IDs, populating projectID/serviceID.
// Returns the resolved IIDs (empty string when not found/provided).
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

func convertRoutes(routes []RouteDefinitionRequest) []appanalytics.RouteDefinitionRequest {
	result := make([]appanalytics.RouteDefinitionRequest, len(routes))
	for i, r := range routes {
		result[i] = appanalytics.RouteDefinitionRequest{
			Method:      r.Method,
			Path:        r.Path,
			Scheme:      r.Scheme,
			HTTPVersion: r.HTTPVersion,
			Headers:     r.Headers,
			QueryParams: r.QueryParams,
			PathParams:  r.PathParams,
			BodyPayload: r.BodyPayload,
			Weight:      r.Weight,
			SuccessCriteria: appanalytics.RouteSuccessCriteriaRequest{
				ExpectedStatusCode: r.SuccessCriteria.ExpectedStatusCode,
				P99LatencyMS:       r.SuccessCriteria.P99LatencyMS,
			},
		}
	}
	return result
}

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

	// Unmarshal routes from ConfigJSON
	if sr.ConfigJSON != "" {
		var config map[string]interface{}
		if err := json.Unmarshal([]byte(sr.ConfigJSON), &config); err == nil {
			if routes, ok := config["routes"].([]interface{}); ok {
				resp.Routes = make([]map[string]interface{}, len(routes))
				for i, r := range routes {
					if routeMap, ok := r.(map[string]interface{}); ok {
						resp.Routes[i] = routeMap
					}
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
