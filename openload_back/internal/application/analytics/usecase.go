package analytics

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
)

type Usecase struct {
	repo      domanalytics.Repository
	tsRepo    domanalytics.TimeSeriesRepository
	runners   *infraexec.Registry
}

func New(repo domanalytics.Repository, tsRepo domanalytics.TimeSeriesRepository, runners *infraexec.Registry) *Usecase {
	return &Usecase{
		repo:    repo,
		tsRepo:  tsRepo,
		runners: runners,
	}
}

func (u *Usecase) ListRuns() ([]domanalytics.Run, error) {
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

func (u *Usecase) GetRun(runID string) (*domanalytics.Run, error) {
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

func (u *Usecase) GetScheduledRunExecutions(scheduledRunID string) ([]domanalytics.Run, error) {
	// Get all run IDs executed by this scheduled run
	runIDs, err := u.tsRepo.GetRunsByScheduledRunID(scheduledRunID)
	if err != nil {
		return nil, err
	}

	// Fetch full run data for each run ID
	runs := make([]domanalytics.Run, 0, len(runIDs))
	for _, runID := range runIDs {
		run, err := u.repo.GetRun(runID)
		if err != nil {
			continue
		}
		hasHistory, err := u.tsRepo.HasHistory(runID)
		if err == nil {
			run.HasReport = hasHistory
		}
		normalizeRunStatus(run)
		runs = append(runs, *run)
	}

	return runs, nil
}

func (u *Usecase) GetRunHistory(runID string) ([]domanalytics.HistoryData, error) {
	return u.tsRepo.GetRunHistory(runID)
}

func (u *Usecase) GetRunRequestStats(runID string) ([]domanalytics.RequestStat, error) {
	return u.repo.GetRunRequestStats(runID)
}

func (u *Usecase) CountRuns() (int64, error) {
	return u.repo.CountRuns()
}

func (u *Usecase) CreateRunDraft(request CreateRunRequest, scheduledRunID *string) (*domanalytics.Run, error) {
	if err := validateCreateRunRequest(request); err != nil {
		return nil, err
	}

	configBytes, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	run := &domanalytics.Run{
		RunID:           buildRunID(),
		Name:            buildRunName(request),
		Status:          domanalytics.RunStatusQueued,
		Kind:            strings.TrimSpace(request.Kind),
		TargetURL:       strings.TrimSpace(request.TargetURL),
		LoadProfile:     strings.TrimSpace(request.LoadProfile),
		Workers:         request.LoadShape.Workers,
		RampUpSeconds:   request.LoadShape.RampUpSeconds,
		DurationSeconds: request.LoadShape.DurationSeconds,
		ConfigJSON:      string(configBytes),
		ProjectID:       request.ProjectID,
		ServiceID:       request.ServiceID,
		ScheduledRunID:  scheduledRunID,
	}

	if err := u.repo.CreateRun(run); err != nil {
		return nil, err
	}

	return run, nil
}

func (u *Usecase) StartRunExecution(run *domanalytics.Run, request CreateRunRequest) {
	go u.executeRun(run, request)
}

func (u *Usecase) executeRun(run *domanalytics.Run, request CreateRunRequest) {
	run.Status = domanalytics.RunStatusRunning
	if err := u.repo.UpdateRun(run); err != nil {
		return
	}

	// Convert DTO to domain execution plan
	plan := u.buildExecutionPlan(request)

	// Look up runner for protocol
	runner, ok := u.runners.Get(plan.Kind)
	if !ok {
		run.Status = domanalytics.RunStatusFailed
		_ = u.repo.UpdateRun(run)
		return
	}

	// Execute with timeout
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(request.LoadShape.DurationSeconds)*time.Second)
	defer cancel()

	execResult, err := runner.Execute(ctx, plan)
	if err != nil {
		run.Status = domanalytics.RunStatusFailed
		_ = u.repo.UpdateRun(run)
		return
	}

	// Map execution result back to analytics entities
	if err := u.persistExecutionResult(run, execResult); err != nil {
		run.Status = domanalytics.RunStatusFailed
		_ = u.repo.UpdateRun(run)
		return
	}
}

func (u *Usecase) persistExecutionResult(run *domanalytics.Run, result domexec.Result) error {
	// Convert routes to request stats
	requestStats := make([]domanalytics.RequestStat, 0, len(result.Routes))
	for _, route := range result.Routes {
		p50 := percentile(route.ResponseTimesMS, 50)
		p66 := percentile(route.ResponseTimesMS, 66)
		p75 := percentile(route.ResponseTimesMS, 75)
		p80 := percentile(route.ResponseTimesMS, 80)
		p90 := percentile(route.ResponseTimesMS, 90)
		p95 := percentile(route.ResponseTimesMS, 95)
		p98 := percentile(route.ResponseTimesMS, 98)
		p99 := percentile(route.ResponseTimesMS, 99)
		p999 := percentile(route.ResponseTimesMS, 99.9)
		p9999 := percentile(route.ResponseTimesMS, 99.99)
		p100 := percentile(route.ResponseTimesMS, 100)

		avgContentSize := 0.0
		if route.Requests > 0 {
			avgContentSize = float64(route.ContentSizeBytes) / float64(route.Requests)
		}

		durationSec := run.DurationSeconds
		if durationSec <= 0 {
			durationSec = 1
		}

		requestStats = append(requestStats, domanalytics.RequestStat{
			RunID:       run.ID,
			Type:        route.Method,
			Name:        route.Path,
			Requests:    route.Requests,
			Failures:    route.Failures,
			Median:      percentile(route.ResponseTimesMS, 50),
			Avg:         average(route.ResponseTimesMS),
			Min:         minFloat(route.ResponseTimesMS),
			Max:         maxFloat(route.ResponseTimesMS),
			ContentSize: avgContentSize,
			ReqPerSec:   float64(route.Requests) / float64(durationSec),
			FailPerSec:  float64(route.Failures) / float64(durationSec),
			P50:         p50,
			P66:         p66,
			P75:         p75,
			P80:         p80,
			P90:         p90,
			P95:         p95,
			P98:         p98,
			P99:         p99,
			P999:        p999,
			P9999:       p9999,
			P100:        p100,
		})
	}

	if err := u.repo.CreateRequestStats(requestStats); err != nil {
		return err
	}

	// Convert history to time-series records
	historyData := make([]domanalytics.HistoryData, 0, len(result.History))
	for _, point := range result.History {
		historyData = append(historyData, domanalytics.HistoryData{
			RunID:          run.ID,
			Timestamp:      point.Second,
			UserCount:      point.UserCount,
			ReqPerSec:      float64(point.Requests),
			FailuresPerSec: float64(point.Failures),
			Median:         percentile(point.ResponseTimesMS, 50),
			Avg:            average(point.ResponseTimesMS),
			Min:            minFloat(point.ResponseTimesMS),
			Max:            maxFloat(point.ResponseTimesMS),
			P50:            percentile(point.ResponseTimesMS, 50),
			P75:            percentile(point.ResponseTimesMS, 75),
			P95:            percentile(point.ResponseTimesMS, 95),
			P99:            percentile(point.ResponseTimesMS, 99),
			ScheduledRunID: run.ScheduledRunID,
		})
	}

	if err := u.tsRepo.CreateHistory(run.RunID, historyData); err != nil {
		return err
	}

	// Update run with final metrics
	totalRequests := 0
	totalFailures := 0
	allTimes := make([]float64, 0)
	for _, route := range result.Routes {
		totalRequests += route.Requests
		totalFailures += route.Failures
		allTimes = append(allTimes, route.ResponseTimesMS...)
	}

	run.Status = result.Status
	run.TotalRequests = totalRequests
	run.Failures = totalFailures
	run.MedianTime = percentile(allTimes, 50)
	run.AvgTime = average(allTimes)
	run.MinTime = minFloat(allTimes)
	run.MaxTime = maxFloat(allTimes)
	run.SLAPassed = result.SLAPassed
	run.SLAFailed = result.SLAFailed

	return u.repo.UpdateRun(run)
}

func (u *Usecase) buildExecutionPlan(req CreateRunRequest) domexec.Plan {
	routes := make([]domexec.RouteDefinition, len(req.Routes))
	for i, r := range req.Routes {
		routes[i] = domexec.RouteDefinition{
			Method:      r.Method,
			Path:        r.Path,
			Scheme:      r.Scheme,
			HTTPVersion: r.HTTPVersion,
			Headers:     r.Headers,
			QueryParams: r.QueryParams,
			PathParams:  r.PathParams,
			BodyPayload: r.BodyPayload,
			Weight:      r.Weight,
			SLA: domexec.RouteSLA{
				ExpectedStatusCode: r.SuccessCriteria.ExpectedStatusCode,
				P95LatencyMS:       r.SuccessCriteria.P95LatencyMS,
			},
		}
	}

	return domexec.Plan{
		Kind:            strings.TrimSpace(req.Kind),
		TargetURL:       strings.TrimSpace(req.TargetURL),
		LoadProfile:     strings.TrimSpace(req.LoadProfile),
		Workers:         req.LoadShape.Workers,
		RampUpSeconds:   req.LoadShape.RampUpSeconds,
		DurationSeconds: req.LoadShape.DurationSeconds,
		Routes:          routes,
	}
}

func buildRunID() string {
	now := time.Now().UTC()
	return fmt.Sprintf(
		"run_%s_%09d",
		now.Format("20060102_150405"),
		now.Nanosecond(),
	)
}

func buildRunName(request CreateRunRequest) string {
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

func validateCreateRunRequest(request CreateRunRequest) error {
	kind := strings.TrimSpace(request.Kind)
	if kind == "" {
		return fmt.Errorf("kind is required")
	}

	if kind != "http" && kind != "grpc" {
		return fmt.Errorf("kind must be http or grpc")
	}

	targetURL := strings.TrimSpace(request.TargetURL)
	if targetURL == "" {
		return fmt.Errorf("target_url is required")
	}

	parsedURL, err := url.ParseRequestURI(targetURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return fmt.Errorf("target_url must be an absolute URL")
	}

	if request.LoadShape.Workers <= 0 {
		return fmt.Errorf("load_shape.workers must be greater than 0")
	}

	if request.LoadShape.RampUpSeconds <= 0 {
		return fmt.Errorf("load_shape.ramp_up_seconds must be greater than 0")
	}

	if request.LoadShape.DurationSeconds <= 0 {
		return fmt.Errorf("load_shape.duration_seconds must be greater than 0")
	}

	if len(request.Routes) == 0 {
		return fmt.Errorf("at least one route is required")
	}

	for index, route := range request.Routes {
		if strings.TrimSpace(route.Method) == "" {
			return fmt.Errorf("routes[%d].method is required", index)
		}

		if strings.TrimSpace(route.Path) == "" {
			return fmt.Errorf("routes[%d].path is required", index)
		}

		if route.Weight <= 0 {
			return fmt.Errorf("routes[%d].weight must be greater than 0", index)
		}

		if route.SuccessCriteria.ExpectedStatusCode < 100 || route.SuccessCriteria.ExpectedStatusCode > 599 {
			return fmt.Errorf("routes[%d].success_criteria.expected_status_code must be a valid HTTP status", index)
		}

		if route.SuccessCriteria.P95LatencyMS <= 0 {
			return fmt.Errorf("routes[%d].success_criteria.p95_latency_ms must be greater than 0", index)
		}
	}

	return nil
}

func normalizeRunStatus(run *domanalytics.Run) {
	if strings.TrimSpace(run.Status) != "" {
		return
	}

	if run.TotalRequests > 0 || len(run.History) > 0 {
		run.Status = domanalytics.RunStatusCompleted
		return
	}

	run.Status = domanalytics.RunStatusQueued
}

func percentile(values []float64, percent float64) float64 {
	if len(values) == 0 {
		return 0
	}

	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	position := int(math.Ceil((percent/100)*float64(len(sorted)))) - 1
	if position < 0 {
		position = 0
	}
	if position >= len(sorted) {
		position = len(sorted) - 1
	}
	return sorted[position]
}

func average(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func minFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	minimum := values[0]
	for _, value := range values[1:] {
		if value < minimum {
			minimum = value
		}
	}
	return minimum
}

func maxFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	maximum := values[0]
	for _, value := range values[1:] {
		if value > maximum {
			maximum = value
		}
	}
	return maximum
}
