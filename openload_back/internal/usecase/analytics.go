package usecase

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"openload-backend/internal/entity"
)

type AnalyticsUsecase struct {
	repo   AnalyticsRepository
	tsRepo TimeSeriesRepository
}

func NewAnalytics(repo AnalyticsRepository, tsRepo TimeSeriesRepository) *AnalyticsUsecase {
	return &AnalyticsUsecase{repo: repo, tsRepo: tsRepo}
}

func (u *AnalyticsUsecase) ListRuns() ([]entity.Run, error) {
	runs, err := u.repo.ListRuns()
	if err != nil {
		return nil, err
	}

	for index := range runs {
		hasHistory, historyErr := u.tsRepo.HasHistory(runs[index].RunID)
		if historyErr != nil {
			return nil, historyErr
		}
		runs[index].HasReport = hasHistory
		normalizeRunStatus(&runs[index])
	}

	return runs, nil
}

func (u *AnalyticsUsecase) GetRun(runID string) (*entity.Run, error) {
	run, err := u.repo.GetRun(runID)
	if err != nil {
		return nil, err
	}

	hasHistory, err := u.tsRepo.HasHistory(runID)
	if err != nil {
		return nil, err
	}
	run.HasReport = hasHistory
	normalizeRunStatus(run)
	return run, nil
}

func (u *AnalyticsUsecase) GetRunHistory(runID string) ([]entity.HistoryData, error) {
	return u.tsRepo.GetRunHistory(runID)
}

func (u *AnalyticsUsecase) GetRunRequestStats(runID string) ([]entity.RequestStat, error) {
	return u.repo.GetRunRequestStats(runID)
}

func (u *AnalyticsUsecase) CountRuns() (int64, error) {
	return u.repo.CountRuns()
}

func (u *AnalyticsUsecase) CreateRun(run *entity.Run) error {
	return u.repo.CreateRun(run)
}

func (u *AnalyticsUsecase) CreateRunDraft(
	request entity.CreateRunRequest,
) (*entity.Run, error) {
	if err := validateCreateRunRequest(request); err != nil {
		return nil, err
	}

	configBytes, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	run := &entity.Run{
		RunID:           buildRunID(),
		Name:            buildRunName(request),
		Status:          entity.RunStatusQueued,
		Kind:            strings.TrimSpace(request.Kind),
		TargetURL:       strings.TrimSpace(request.TargetURL),
		LoadProfile:     strings.TrimSpace(request.LoadProfile),
		Workers:         request.LoadShape.Workers,
		RampUpSeconds:   request.LoadShape.RampUpSeconds,
		DurationSeconds: request.LoadShape.DurationSeconds,
		ConfigJSON:      string(configBytes),
	}

	if err := u.repo.CreateRun(run); err != nil {
		return nil, err
	}

	return run, nil

}

func (u *AnalyticsUsecase) CreateRequestStats(stats []entity.RequestStat) error {
	return u.repo.CreateRequestStats(stats)
}

func (u *AnalyticsUsecase) CreateHistory(runID string, history []entity.HistoryData) error {
	return u.tsRepo.CreateHistory(runID, history)
}

func buildRunID() string {
	now := time.Now().UTC()
	return fmt.Sprintf(
		"run_%s_%09d",
		now.Format("20060102_150405"),
		now.Nanosecond(),
	)
}

func buildRunName(request entity.CreateRunRequest) string {
	name := strings.TrimSpace(request.Name)
	if name != "" {
		return name
	}

	kind := strings.TrimSpace(request.Kind)
	if kind == "" {
		kind = "http"
	}

	return fmt.Sprintf("%s load test", strings.ToUpper(kind[:1])+kind[1:])
}

func validateCreateRunRequest(request entity.CreateRunRequest) error {
	kind := strings.TrimSpace(request.Kind)
	if kind == "" {
		return entity.ValidationError{Detail: "kind is required"}
	}

	if kind != "http" && kind != "grpc" {
		return entity.ValidationError{Detail: "kind must be http or grpc"}
	}

	targetURL := strings.TrimSpace(request.TargetURL)
	if targetURL == "" {
		return entity.ValidationError{Detail: "target_url is required"}
	}

	parsedURL, err := url.ParseRequestURI(targetURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return entity.ValidationError{Detail: "target_url must be an absolute URL"}
	}

	if request.LoadShape.Workers <= 0 {
		return entity.ValidationError{Detail: "load_shape.workers must be greater than 0"}
	}

	if request.LoadShape.RampUpSeconds <= 0 {
		return entity.ValidationError{Detail: "load_shape.ramp_up_seconds must be greater than 0"}
	}

	if request.LoadShape.DurationSeconds <= 0 {
		return entity.ValidationError{Detail: "load_shape.duration_seconds must be greater than 0"}
	}

	if len(request.Routes) == 0 {
		return entity.ValidationError{Detail: "at least one route is required"}
	}

	for index, route := range request.Routes {
		if strings.TrimSpace(route.Method) == "" {
			return entity.ValidationError{Detail: fmt.Sprintf("routes[%d].method is required", index)}
		}

		if strings.TrimSpace(route.Path) == "" {
			return entity.ValidationError{Detail: fmt.Sprintf("routes[%d].path is required", index)}
		}

		if route.Weight <= 0 {
			return entity.ValidationError{Detail: fmt.Sprintf("routes[%d].weight must be greater than 0", index)}
		}

		if route.SuccessCriteria.ExpectedStatusCode < 100 || route.SuccessCriteria.ExpectedStatusCode > 599 {
			return entity.ValidationError{Detail: fmt.Sprintf("routes[%d].success_criteria.expected_status_code must be a valid HTTP status", index)}
		}

		if route.SuccessCriteria.P95LatencyMS <= 0 {
			return entity.ValidationError{Detail: fmt.Sprintf("routes[%d].success_criteria.p95_latency_ms must be greater than 0", index)}
		}
	}

	return nil
}

func normalizeRunStatus(run *entity.Run) {
	if strings.TrimSpace(run.Status) != "" {
		return
	}

	if run.TotalRequests > 0 || len(run.History) > 0 {
		run.Status = entity.RunStatusCompleted
		return
	}

	run.Status = entity.RunStatusQueued
}
