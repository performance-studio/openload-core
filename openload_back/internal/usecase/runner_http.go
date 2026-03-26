package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"openload-backend/internal/entity"
)

const defaultRunnerRequestTimeout = 10 * time.Second

type executionReport struct {
	TotalRequests int
	Failures      int
	MedianTime    float64
	AvgTime       float64
	MinTime       float64
	MaxTime       float64
	Status        string
	RequestStats  []entity.RequestStat
	History       []entity.HistoryData
	SLAPassed     int
	SLAFailed     int
}

type routeAccumulator struct {
	Method           string
	Path             string
	Requests         int
	Failures         int
	ResponseTimesMS  []float64
	ContentSizeTotal int64
	SLA              entity.RouteSuccessCriteriaRequest
}

type historyAccumulator struct {
	Timestamp     int
	UserCount     int
	Requests      int
	Failures      int
	ResponseTimes []float64
}

type runAccumulator struct {
	mu          sync.Mutex
	startedAt   time.Time
	durationSec int
	rampUpSec   int
	workers     int
	routes      map[string]*routeAccumulator
	history     map[int]*historyAccumulator
}

func newRunAccumulator(
	routes []entity.RouteDefinitionRequest,
	workers int,
	rampUpSec int,
	durationSec int,
) *runAccumulator {
	result := &runAccumulator{
		startedAt:   time.Now(),
		durationSec: durationSec,
		rampUpSec:   rampUpSec,
		workers:     workers,
		routes:      make(map[string]*routeAccumulator, len(routes)),
		history:     make(map[int]*historyAccumulator, durationSec),
	}

	for _, route := range routes {
		key := routeKey(route)
		result.routes[key] = &routeAccumulator{
			Method: route.Method,
			Path:   route.Path,
			SLA:    route.SuccessCriteria,
		}
	}

	return result
}

func (a *runAccumulator) record(
	route entity.RouteDefinitionRequest,
	responseTimeMS float64,
	success bool,
	contentLength int,
	activeUsers int,
) {
	second := int(time.Since(a.startedAt).Seconds()) + 1
	if second < 1 {
		second = 1
	}
	if second > a.durationSec {
		second = a.durationSec
	}

	key := routeKey(route)

	a.mu.Lock()
	defer a.mu.Unlock()

	routeMetrics := a.routes[key]
	routeMetrics.Requests++
	routeMetrics.ResponseTimesMS = append(
		routeMetrics.ResponseTimesMS,
		responseTimeMS,
	)
	routeMetrics.ContentSizeTotal += int64(contentLength)
	if !success {
		routeMetrics.Failures++
	}

	bucket, ok := a.history[second]
	if !ok {
		bucket = &historyAccumulator{Timestamp: second}
		a.history[second] = bucket
	}
	bucket.Requests++
	bucket.ResponseTimes = append(bucket.ResponseTimes, responseTimeMS)
	if !success {
		bucket.Failures++
	}
	if activeUsers > bucket.UserCount {
		bucket.UserCount = activeUsers
	}
}

func (a *runAccumulator) finalize(runID uint) executionReport {
	a.mu.Lock()
	defer a.mu.Unlock()

	allTimes := make([]float64, 0)
	totalRequests := 0
	totalFailures := 0
	failed := false

	requestStats := make([]entity.RequestStat, 0, len(a.routes))
	routeKeys := make([]string, 0, len(a.routes))
	for key := range a.routes {
		routeKeys = append(routeKeys, key)
	}
	sort.Strings(routeKeys)

	slaPassed := 0
	slaFailed := 0

	for _, key := range routeKeys {
		metrics := a.routes[key]
		totalRequests += metrics.Requests
		totalFailures += metrics.Failures
		allTimes = append(allTimes, metrics.ResponseTimesMS...)

		p50 := percentile(metrics.ResponseTimesMS, 50)
		p66 := percentile(metrics.ResponseTimesMS, 66)
		p75 := percentile(metrics.ResponseTimesMS, 75)
		p80 := percentile(metrics.ResponseTimesMS, 80)
		p90 := percentile(metrics.ResponseTimesMS, 90)
		p95 := percentile(metrics.ResponseTimesMS, 95)
		p98 := percentile(metrics.ResponseTimesMS, 98)
		p99 := percentile(metrics.ResponseTimesMS, 99)
		p999 := percentile(metrics.ResponseTimesMS, 99.9)
		p9999 := percentile(metrics.ResponseTimesMS, 99.99)
		p100 := percentile(metrics.ResponseTimesMS, 100)

		avgContentSize := 0.0
		if metrics.Requests > 0 {
			avgContentSize = float64(metrics.ContentSizeTotal) / float64(metrics.Requests)
		}

		requestStats = append(requestStats, entity.RequestStat{
			RunID:       runID,
			Type:        metrics.Method,
			Name:        metrics.Path,
			Requests:    metrics.Requests,
			Failures:    metrics.Failures,
			Median:      percentile(metrics.ResponseTimesMS, 50),
			Avg:         average(metrics.ResponseTimesMS),
			Min:         minFloat(metrics.ResponseTimesMS),
			Max:         maxFloat(metrics.ResponseTimesMS),
			ContentSize: avgContentSize,
			ReqPerSec:   requestsPerSecond(metrics.Requests, a.durationSec),
			FailPerSec:  requestsPerSecond(metrics.Failures, a.durationSec),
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

		routeSLAPassed := metrics.Requests > 0 && metrics.Failures == 0 && p95 <= float64(metrics.SLA.P95LatencyMS)
		if routeSLAPassed {
			slaPassed++
		} else {
			slaFailed++
		}

		if !routeSLAPassed {
			failed = true
		}
	}

	history := make([]entity.HistoryData, 0, a.durationSec)
	for second := 1; second <= maxInt(a.durationSec, 1); second++ {
		bucket, ok := a.history[second]
		if !ok {
			bucket = &historyAccumulator{Timestamp: second}
		}
		if bucket.UserCount == 0 {
			bucket.UserCount = usersAtSecond(second, a.workers, a.rampUpSec)
		}

		history = append(history, entity.HistoryData{
			RunID:          runID,
			Timestamp:      bucket.Timestamp,
			UserCount:      bucket.UserCount,
			ReqPerSec:      float64(bucket.Requests),
			FailuresPerSec: float64(bucket.Failures),
			Median:         percentile(bucket.ResponseTimes, 50),
			Avg:            average(bucket.ResponseTimes),
			Min:            minFloat(bucket.ResponseTimes),
			Max:            maxFloat(bucket.ResponseTimes),
			P50:            percentile(bucket.ResponseTimes, 50),
			P75:            percentile(bucket.ResponseTimes, 75),
			P95:            percentile(bucket.ResponseTimes, 95),
			P99:            percentile(bucket.ResponseTimes, 99),
		})
	}

	status := entity.RunStatusCompleted
	if failed {
		status = entity.RunStatusFailed
	}

	return executionReport{
		TotalRequests: totalRequests,
		Failures:      totalFailures,
		MedianTime:    percentile(allTimes, 50),
		AvgTime:       average(allTimes),
		MinTime:       minFloat(allTimes),
		MaxTime:       maxFloat(allTimes),
		Status:        status,
		RequestStats:  requestStats,
		History:       history,
		SLAPassed:     slaPassed,
		SLAFailed:     slaFailed,
	}
}

func (u *AnalyticsUsecase) StartRunExecution(
	run *entity.Run,
	request entity.CreateRunRequest,
) {
	go u.executeRun(run, request)
}

func (u *AnalyticsUsecase) executeRun(
	run *entity.Run,
	request entity.CreateRunRequest,
) {
	run.Status = entity.RunStatusRunning
	if err := u.repo.UpdateRun(run); err != nil {
		return
	}

	report, err := u.buildExecutionReport(request)
	if err != nil {
		run.Status = entity.RunStatusFailed
		_ = u.repo.UpdateRun(run)
		return
	}

	for index := range report.RequestStats {
		report.RequestStats[index].RunID = run.ID
	}
	for index := range report.History {
		report.History[index].RunID = run.ID
	}

	if err := u.repo.CreateRequestStats(report.RequestStats); err != nil {
		run.Status = entity.RunStatusFailed
		_ = u.repo.UpdateRun(run)
		return
	}

	if err := u.CreateHistory(run.RunID, report.History); err != nil {
		run.Status = entity.RunStatusFailed
		_ = u.repo.UpdateRun(run)
		return
	}

	run.Status = report.Status
	run.TotalRequests = report.TotalRequests
	run.Failures = report.Failures
	run.MedianTime = report.MedianTime
	run.AvgTime = report.AvgTime
	run.MinTime = report.MinTime
	run.MaxTime = report.MaxTime
	run.SLAPassed = report.SLAPassed
	run.SLAFailed = report.SLAFailed
	_ = u.repo.UpdateRun(run)
}

func (u *AnalyticsUsecase) buildExecutionReport(
	request entity.CreateRunRequest,
) (executionReport, error) {
	if request.Kind != "http" {
		return executionReport{}, fmt.Errorf("kind %q is not runnable yet", request.Kind)
	}

	return executeHTTPRun(request)
}

func executeHTTPRun(
	request entity.CreateRunRequest,
) (executionReport, error) {
	durationSec := maxInt(request.LoadShape.DurationSeconds, 1)
	rampUpSec := maxInt(request.LoadShape.RampUpSeconds, 1)
	workers := maxInt(request.LoadShape.Workers, 1)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Duration(durationSec)*time.Second,
	)
	defer cancel()

	accumulator := newRunAccumulator(
		request.Routes,
		workers,
		rampUpSec,
		durationSec,
	)

	chooser := newWeightedRouteChooser(request.Routes)
	activeUsers := atomic.Int32{}
	defaultClient := &http.Client{Timeout: defaultRunnerRequestTimeout}
	httpOneClient := &http.Client{
		Timeout: defaultRunnerRequestTimeout,
		Transport: &http.Transport{
			ForceAttemptHTTP2: false,
		},
	}

	var workersGroup sync.WaitGroup
	for workerIndex := 0; workerIndex < workers; workerIndex++ {
		workersGroup.Add(1)
		go func(index int) {
			defer workersGroup.Done()
			delay := workerStartDelay(index, workers, rampUpSec)
			if delay > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}

			activeUsers.Add(1)
			defer activeUsers.Add(-1)

			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				route := chooser.Next()
				client := defaultClient
				if route.HTTPVersion != nil && *route.HTTPVersion == "1.1" {
					client = httpOneClient
				}

				recorded, responseTimeMS, success, contentLength := executeRouteRequest(
					ctx,
					client,
					request.TargetURL,
					route,
				)
				if !recorded {
					continue
				}
				accumulator.record(
					route,
					responseTimeMS,
					success,
					contentLength,
					int(activeUsers.Load()),
				)
			}
		}(workerIndex)
	}

	workersGroup.Wait()
	return accumulator.finalize(0), nil
}

func executeRouteRequest(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	route entity.RouteDefinitionRequest,
) (bool, float64, bool, int) {
	requestURL, err := buildRouteURL(targetURL, route)
	if err != nil {
		return true, 0, false, 0
	}

	bodyBytes, err := buildRequestBody(route)
	if err != nil {
		return true, 0, false, 0
	}

	req, err := http.NewRequestWithContext(
		ctx,
		route.Method,
		requestURL,
		bytes.NewReader(bodyBytes),
	)
	if err != nil {
		return true, 0, false, 0
	}

	for key, value := range route.Headers {
		req.Header.Set(key, fmt.Sprint(value))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	startedAt := time.Now()
	response, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return false, 0, false, 0
		}
		return true, elapsedMilliseconds(startedAt), false, 0
	}
	defer response.Body.Close()

	contentLength := int(response.ContentLength)
	if contentLength < 0 {
		contentLength = 0
	}

	responseTimeMS := elapsedMilliseconds(startedAt)
	success := response.StatusCode == route.SuccessCriteria.ExpectedStatusCode
	return true, responseTimeMS, success, contentLength
}

func elapsedMilliseconds(startedAt time.Time) float64 {
	return float64(time.Since(startedAt).Microseconds()) / 1000.0
}

func buildRouteURL(
	targetURL string,
	route entity.RouteDefinitionRequest,
) (string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil {
		return "", err
	}

	parsedURL.Path = strings.TrimRight(parsedURL.Path, "/") + route.Path
	if route.Scheme != nil && strings.TrimSpace(*route.Scheme) != "" {
		parsedURL.Scheme = strings.TrimSpace(*route.Scheme)
	}

	queryValues := parsedURL.Query()
	for key, value := range route.QueryParams {
		queryValues.Set(key, fmt.Sprint(value))
	}
	parsedURL.RawQuery = queryValues.Encode()
	return parsedURL.String(), nil
}

func buildRequestBody(route entity.RouteDefinitionRequest) ([]byte, error) {
	if len(route.BodyPayload) == 0 {
		return nil, nil
	}

	return json.Marshal(route.BodyPayload)
}

type weightedRouteChooser struct {
	routes      []entity.RouteDefinitionRequest
	totalWeight int
}

func newWeightedRouteChooser(
	routes []entity.RouteDefinitionRequest,
) weightedRouteChooser {
	totalWeight := 0
	for _, route := range routes {
		totalWeight += maxInt(route.Weight, 1)
	}

	return weightedRouteChooser{routes: routes, totalWeight: totalWeight}
}

func (c weightedRouteChooser) Next() entity.RouteDefinitionRequest {
	if len(c.routes) == 1 {
		return c.routes[0]
	}

	pick := rand.Intn(maxInt(c.totalWeight, 1))
	running := 0
	for _, route := range c.routes {
		running += maxInt(route.Weight, 1)
		if pick < running {
			return route
		}
	}

	return c.routes[len(c.routes)-1]
}

func workerStartDelay(index int, workers int, rampUpSec int) time.Duration {
	if workers <= 1 || rampUpSec <= 1 {
		return 0
	}

	step := float64(rampUpSec) / float64(workers)
	return time.Duration(step * float64(index) * float64(time.Second))
}

func usersAtSecond(second int, workers int, rampUpSec int) int {
	if workers <= 1 || rampUpSec <= 1 {
		return workers
	}

	active := int(math.Ceil(float64(second) * float64(workers) / float64(rampUpSec)))
	if active < 1 {
		return 1
	}
	if active > workers {
		return workers
	}
	return active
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

func requestsPerSecond(count int, durationSec int) float64 {
	if durationSec <= 0 {
		return 0
	}

	return float64(count) / float64(durationSec)
}

func routeKey(route entity.RouteDefinitionRequest) string {
	return fmt.Sprintf("%s %s", route.Method, route.Path)
}

func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}
