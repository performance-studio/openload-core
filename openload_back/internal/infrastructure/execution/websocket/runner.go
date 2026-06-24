package websocket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
	execstatus "openload-backend/internal/infrastructure/execution/helpers/status"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"

	"github.com/coder/websocket"
)

// Runner implements domain/execution.Runner for WebSocket load tests.
type Runner struct {
	progressRegistry *infraexec.ProgressRegistry
}

func New(reg *infraexec.ProgressRegistry) *Runner {
	return &Runner{progressRegistry: reg}
}

func (r *Runner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	if plan.Kind != domexec.KindWebSocket {
		return domexec.Result{}, fmt.Errorf("protocol %q not supported by WebSocket runner", plan.Kind)
	}

	return r.executeWebSocketRun(ctx, plan)
}

// Reservoir sizes mirror the HTTP runner — cap memory and sort cost regardless of run length.
const routeReservoirSize = 10_000
const historyReservoirSize = 500
const maxStoredErrors = 10_000

type routeAccumulator struct {
	Method               string
	Path                 string
	ScenarioRole         string
	Requests             int
	Failures             int
	HandshakeRequests    int
	HandshakeFailures    int
	MessageRequests      int
	MessageFailures      int
	ResponseTimes        *infraexec.Reservoir
	PassResponseTimes    *infraexec.Reservoir
	FailResponseTimes    *infraexec.Reservoir
	HandshakeTimes       *infraexec.Reservoir
	PassHandshakeTimes   *infraexec.Reservoir
	FailHandshakeTimes   *infraexec.Reservoir
	MessageTimes         *infraexec.Reservoir
	PassMessageTimes     *infraexec.Reservoir
	FailMessageTimes     *infraexec.Reservoir
	ContentSizeTotal     int64
	SLA                  domexec.RouteSLA
}

func newRouteAccumulator(method, path string, sla domexec.RouteSLA) *routeAccumulator {
	return &routeAccumulator{
		Method:             method,
		Path:               path,
		SLA:                sla,
		ResponseTimes:      infraexec.NewReservoir(routeReservoirSize),
		PassResponseTimes:  infraexec.NewReservoir(routeReservoirSize),
		FailResponseTimes:  infraexec.NewReservoir(routeReservoirSize),
		HandshakeTimes:     infraexec.NewReservoir(routeReservoirSize),
		PassHandshakeTimes: infraexec.NewReservoir(routeReservoirSize),
		FailHandshakeTimes: infraexec.NewReservoir(routeReservoirSize),
		MessageTimes:       infraexec.NewReservoir(routeReservoirSize),
		PassMessageTimes:   infraexec.NewReservoir(routeReservoirSize),
		FailMessageTimes:   infraexec.NewReservoir(routeReservoirSize),
	}
}

type historyAccumulator struct {
	Timestamp          int
	UserCount          int
	Requests           int
	Failures           int
	HandshakeRequests  int
	HandshakeFailures  int
	MessageRequests    int
	MessageFailures    int
	ResponseTimes      *infraexec.Reservoir
	PassResponseTimes  *infraexec.Reservoir
	FailResponseTimes  *infraexec.Reservoir
	HandshakeTimes     *infraexec.Reservoir
	PassHandshakeTimes *infraexec.Reservoir
	FailHandshakeTimes *infraexec.Reservoir
	MessageTimes       *infraexec.Reservoir
	PassMessageTimes   *infraexec.Reservoir
	FailMessageTimes   *infraexec.Reservoir
}

func newHistoryAccumulator(ts int) *historyAccumulator {
	return &historyAccumulator{
		Timestamp:          ts,
		ResponseTimes:      infraexec.NewReservoir(historyReservoirSize),
		PassResponseTimes:  infraexec.NewReservoir(historyReservoirSize),
		FailResponseTimes:  infraexec.NewReservoir(historyReservoirSize),
		HandshakeTimes:     infraexec.NewReservoir(historyReservoirSize),
		PassHandshakeTimes: infraexec.NewReservoir(historyReservoirSize),
		FailHandshakeTimes: infraexec.NewReservoir(historyReservoirSize),
		MessageTimes:       infraexec.NewReservoir(historyReservoirSize),
		PassMessageTimes:   infraexec.NewReservoir(historyReservoirSize),
		FailMessageTimes:   infraexec.NewReservoir(historyReservoirSize),
	}
}

type runAccumulator struct {
	mu             sync.Mutex
	startedAt      time.Time
	durationSec    int
	rampUpSec      int
	workers        int
	routes         map[string]*routeAccumulator
	history        map[int]*historyAccumulator
	errors         []domexec.ErrorEvent
	rotateCounters sync.Map
}


func newRunAccumulator(routes []domexec.RouteDefinition, scenarios []domexec.Scenario, workers, rampUpSec, durationSec int) *runAccumulator {
	result := &runAccumulator{
		startedAt:   time.Now(),
		durationSec: durationSec,
		rampUpSec:   rampUpSec,
		workers:     workers,
		routes:      make(map[string]*routeAccumulator, len(routes)),
		history:     make(map[int]*historyAccumulator, durationSec),
	}

	for _, route := range routes {
		key := injector.RouteKey(route)
		result.routes[key] = newRouteAccumulator(route.Method, route.Path, route.SLA)
	}

	for _, scenario := range scenarios {
		for _, route := range scenario.Routes {
			key := injector.RouteKey(route)
			if _, exists := result.routes[key]; !exists {
				acc := newRouteAccumulator(route.Method, route.Path, route.SLA)
				acc.ScenarioRole = scenario.Role
				result.routes[key] = acc
			}
		}
	}

	return result
}

func marshalHeaders(h http.Header) string {
	if len(h) == 0 {
		return ""
	}
	flat := make(map[string]string, len(h))
	for key := range h {
		flat[key] = h.Get(key)
	}
	b, _ := json.Marshal(flat)
	return string(b)
}

// recordOpts carries the optional named fields for recordHandshake / recordMessage.
// Using a struct instead of variadic strings prevents positional argument mistakes.
type recordOpts struct {
	RequestBody     string
	ActualURL       string
	ActualHeaders   string
	ResponseBody    string
	ResponseHeaders string
}

func (a *runAccumulator) recordHandshake(route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, opts recordOpts) {
	a.recordWithKind(route, responseTimeMS, success, statusCode, contentLength, activeUsers, opts.RequestBody, opts.ActualURL, opts.ActualHeaders, opts.ResponseBody, opts.ResponseHeaders, true)
}

func (a *runAccumulator) recordMessage(route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, opts recordOpts) {
	a.recordWithKind(route, responseTimeMS, success, statusCode, contentLength, activeUsers, opts.RequestBody, opts.ActualURL, opts.ActualHeaders, opts.ResponseBody, opts.ResponseHeaders, false)
}

// parseErrorEventURL extracts the path and a JSON-encoded query-param map from a
// resolved request URL for failed-request error logging. It is intentionally
// called outside the accumulator lock — url.Parse and json.Marshal are expensive
// enough that holding a.mu across them serializes all worker goroutines.
func parseErrorEventURL(actualURL, routePath string) (resolvedPath, queryStr string) {
	resolvedPath = routePath
	if actualURL == "" {
		return resolvedPath, ""
	}
	parsed, err := url.Parse(actualURL)
	if err != nil {
		return resolvedPath, ""
	}
	resolvedPath = parsed.Path
	qVals := parsed.Query()
	if len(qVals) == 0 {
		return resolvedPath, ""
	}
	flat := make(map[string]any, len(qVals))
	for k, v := range qVals {
		if len(v) == 1 {
			flat[k] = v[0]
		} else {
			flat[k] = v
		}
	}
	if b, err := json.Marshal(flat); err == nil {
		queryStr = string(b)
	}
	return resolvedPath, queryStr
}

func (a *runAccumulator) recordWithKind(route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, requestBody, actualURL, actualHeaders, responseBody, responseHeaders string, isHandshake bool) {
	elapsed := time.Since(a.startedAt).Seconds()
	ts := math.Floor(elapsed) + 1
	maxTS := float64(a.durationSec)
	if ts > maxTS {
		ts = maxTS
	}

	key := injector.RouteKey(route)

	// Build the failure event's expensive fields (url.Parse + json.Marshal) BEFORE
	// taking the global lock. Doing this work under a.mu serializes every one of
	// the (up to 15k) worker goroutines through a URL parse + JSON marshal on each
	// error, which dominates CPU on error-heavy runs.
	var errEvent *domexec.ErrorEvent
	if !success {
		resolvedPath, queryStr := parseErrorEventURL(actualURL, route.Path)
		errEvent = &domexec.ErrorEvent{
			Timestamp:       ts,
			Method:          route.Method,
			Path:            resolvedPath,
			StatusCode:      statusCode,
			ResponseTimeMS:  responseTimeMS,
			RequestHeaders:  actualHeaders,
			QueryParams:     queryStr,
			RequestBody:     requestBody,
			ResponseBody:    responseBody,
			ResponseHeaders: responseHeaders,
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	routeMetrics := a.routes[key]
	// Dynamic routes (e.g., from variable injections or scenarios) may not exist in initial accumulator.
	// Lazily create accumulator on first record() call to support routes discovered at runtime.
	if routeMetrics == nil {
		routeMetrics = newRouteAccumulator(route.Method, route.Path, route.SLA)
		a.routes[key] = routeMetrics
	}
	routeMetrics.Requests++
	routeMetrics.ResponseTimes.Add(responseTimeMS)

	recordAsMessage := !strings.EqualFold(route.Method, "WS") || !isHandshake
	if recordAsMessage {
		routeMetrics.MessageRequests++
		routeMetrics.MessageTimes.Add(responseTimeMS)
	} else {
		routeMetrics.HandshakeRequests++
		routeMetrics.HandshakeTimes.Add(responseTimeMS)
	}
	routeMetrics.ContentSizeTotal += int64(contentLength)

	if !success {
		routeMetrics.Failures++
		routeMetrics.FailResponseTimes.Add(responseTimeMS)
		if recordAsMessage {
			routeMetrics.MessageFailures++
			routeMetrics.FailMessageTimes.Add(responseTimeMS)
		} else {
			routeMetrics.HandshakeFailures++
			routeMetrics.FailHandshakeTimes.Add(responseTimeMS)
		}

		if len(a.errors) < maxStoredErrors {
			a.errors = append(a.errors, *errEvent)
		}
	} else {
		routeMetrics.PassResponseTimes.Add(responseTimeMS)
		if recordAsMessage {
			routeMetrics.PassMessageTimes.Add(responseTimeMS)
		} else {
			routeMetrics.PassHandshakeTimes.Add(responseTimeMS)
		}
	}

	tsInt := int(ts)
	bucket, ok := a.history[tsInt]
	if !ok {
		bucket = newHistoryAccumulator(tsInt)
		a.history[tsInt] = bucket
	}
	bucket.Requests++
	bucket.ResponseTimes.Add(responseTimeMS)
	if recordAsMessage {
		bucket.MessageRequests++
		bucket.MessageTimes.Add(responseTimeMS)
	} else {
		bucket.HandshakeRequests++
		bucket.HandshakeTimes.Add(responseTimeMS)
	}
	if !success {
		bucket.Failures++
		bucket.FailResponseTimes.Add(responseTimeMS)
		if recordAsMessage {
			bucket.MessageFailures++
			bucket.FailMessageTimes.Add(responseTimeMS)
		} else {
			bucket.HandshakeFailures++
			bucket.FailHandshakeTimes.Add(responseTimeMS)
		}
	} else {
		bucket.PassResponseTimes.Add(responseTimeMS)
		if recordAsMessage {
			bucket.PassMessageTimes.Add(responseTimeMS)
		} else {
			bucket.PassHandshakeTimes.Add(responseTimeMS)
		}
	}
	if activeUsers > bucket.UserCount {
		bucket.UserCount = activeUsers
	}
}

func (a *runAccumulator) Snapshot() domexec.RunSnapshot {
	const recentErrorsMax = 100

	a.mu.Lock()
	elapsed := int(time.Since(a.startedAt).Seconds())

	// Copy all mutable data under the lock so sorting happens outside.
	routeInputs := make([]infraexec.RouteSnapshotInput, 0, len(a.routes))
	for _, r := range a.routes {
		routeInputs = append(routeInputs, infraexec.RouteSnapshotInput{
			Method:           r.Method,
			Path:             r.Path,
			Requests:         r.Requests,
			Failures:         r.Failures,
			ResponseTimesMS:  append([]float64(nil), r.ResponseTimes.Data()...),
			HandshakeTimesMS: append([]float64(nil), r.HandshakeTimes.Data()...),
			MessageTimesMS:   append([]float64(nil), r.MessageTimes.Data()...),
		})
	}
	historyBuckets := make(map[int]*infraexec.HistoryBucketInput, len(a.history))
	for ts, b := range a.history {
		historyBuckets[ts] = &infraexec.HistoryBucketInput{
			UserCount:            b.UserCount,
			Requests:             b.Requests,
			Failures:             b.Failures,
			ResponseTimesMS:      append([]float64(nil), b.ResponseTimes.Data()...),
			PassResponseTimesMS:  append([]float64(nil), b.PassResponseTimes.Data()...),
			FailResponseTimesMS:  append([]float64(nil), b.FailResponseTimes.Data()...),
			HandshakeTimesMS:     append([]float64(nil), b.HandshakeTimes.Data()...),
			PassHandshakeTimesMS: append([]float64(nil), b.PassHandshakeTimes.Data()...),
			FailHandshakeTimesMS: append([]float64(nil), b.FailHandshakeTimes.Data()...),
			MessageTimesMS:       append([]float64(nil), b.MessageTimes.Data()...),
			PassMessageTimesMS:   append([]float64(nil), b.PassMessageTimes.Data()...),
			FailMessageTimesMS:   append([]float64(nil), b.FailMessageTimes.Data()...),
		}
	}
	var recentErrors []domexec.ErrorEvent
	if n := len(a.errors); n > 0 {
		start := 0
		if n > recentErrorsMax {
			start = n - recentErrorsMax
		}
		recentErrors = append([]domexec.ErrorEvent(nil), a.errors[start:]...)
	}
	a.mu.Unlock()

	snapshot := infraexec.BuildSnapshot(elapsed, a.durationSec, routeInputs, historyBuckets)
	snapshot.RecentErrors = recentErrors
	return snapshot
}

func (a *runAccumulator) toResult() domexec.Result {
	a.mu.Lock()
	defer a.mu.Unlock()

	status := domanalytics.RunStatusCompleted
	if len(a.errors) > 0 {
		status = domanalytics.RunStatusCompletedWithErrors
	}

	routes := make([]domexec.RouteResult, 0, len(a.routes))
	slaPassed := 0
	slaFailed := 0

	for _, routeMetrics := range a.routes {
		msgData := routeMetrics.MessageTimes.Data()
		hsData := routeMetrics.HandshakeTimes.Data()
		respData := routeMetrics.ResponseTimes.Data()
		preferredTimes := infraexec.PreferredLatencyTimes(msgData, hsData, respData)
		result := domexec.RouteResult{
			Method:               routeMetrics.Method,
			Path:                 routeMetrics.Path,
			ScenarioRole:         routeMetrics.ScenarioRole,
			Requests:             routeMetrics.Requests,
			Failures:             routeMetrics.Failures,
			HandshakeCount:       routeMetrics.HandshakeRequests,
			MessageCount:         routeMetrics.MessageRequests,
			ResponseTimesMS:      respData,
			PassResponseTimesMS:  routeMetrics.PassResponseTimes.Data(),
			FailResponseTimesMS:  routeMetrics.FailResponseTimes.Data(),
			HandshakeTimesMS:     hsData,
			PassHandshakeTimesMS: routeMetrics.PassHandshakeTimes.Data(),
			FailHandshakeTimesMS: routeMetrics.FailHandshakeTimes.Data(),
			MessageTimesMS:       msgData,
			PassMessageTimesMS:   routeMetrics.PassMessageTimes.Data(),
			FailMessageTimesMS:   routeMetrics.FailMessageTimes.Data(),
			ContentSizeBytes:     routeMetrics.ContentSizeTotal,
			SLA:                  routeMetrics.SLA,
		}
		routes = append(routes, result)

		// Simple SLA check (P99 latency)
		if routeMetrics.Requests > 0 && len(preferredTimes) > 0 {
			if routeMetrics.SLA.P99LatencyMS > 0 {
				p99 := infraexec.Percentile(preferredTimes, 99)
				if int64(p99) <= int64(routeMetrics.SLA.P99LatencyMS) {
					slaPassed++
				} else {
					slaFailed++
				}
			}
		}
	}

	history := make([]domexec.HistoryPoint, 0, len(a.history))
	for _, bucket := range a.history {
		history = append(history, domexec.HistoryPoint{
			Timestamp:            bucket.Timestamp,
			UserCount:            bucket.UserCount,
			Requests:             bucket.Requests,
			Failures:             bucket.Failures,
			ResponseTimesMS:      bucket.ResponseTimes.Data(),
			PassResponseTimesMS:  bucket.PassResponseTimes.Data(),
			FailResponseTimesMS:  bucket.FailResponseTimes.Data(),
			HandshakeTimesMS:     bucket.HandshakeTimes.Data(),
			PassHandshakeTimesMS: bucket.PassHandshakeTimes.Data(),
			FailHandshakeTimesMS: bucket.FailHandshakeTimes.Data(),
			MessageTimesMS:       bucket.MessageTimes.Data(),
			PassMessageTimesMS:   bucket.PassMessageTimes.Data(),
			FailMessageTimesMS:   bucket.FailMessageTimes.Data(),
		})
	}

	return domexec.Result{
		Status:      status,
		Routes:      routes,
		History:     history,
		ErrorEvents: a.errors,
		SLAPassed:   slaPassed,
		SLAFailed:   slaFailed,
	}
}

func (r *Runner) executeWebSocketRun(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	durationSec := infraexec.MaxInt(plan.DurationSeconds, 1)
	rampUpSec := infraexec.MaxInt(plan.RampUpSeconds, 0)
	loadValue := infraexec.MaxInt(plan.LoadValue, 1)

	// WebSocket only supports workers mode
	numWorkers := loadValue
	accumulator := newRunAccumulator(plan.Routes, plan.Scenarios, numWorkers, rampUpSec, durationSec)
	r.progressRegistry.Register(plan.RunID, accumulator)

	// WebSocket connections are long-lived so no extended deadline is needed:
	// VUs stop cleanly when the context expires (the inner loop checks ctx.Done()).
	ctx, cancel := context.WithTimeout(ctx, time.Duration(durationSec)*time.Second)
	defer cancel()
	defer r.progressRegistry.Deregister(plan.RunID)

	activeUsers := atomic.Int32{}
	var wg sync.WaitGroup

	// Staggered startup. Start the first worker immediately so ramp-up only delays
	// additional workers instead of inserting an artificial pause before the test begins.
	var ticker *time.Ticker
	if rampUpSec > 0 && numWorkers > 1 {
		staggerDuration := time.Duration(rampUpSec) * time.Second / time.Duration(numWorkers-1)
		ticker = time.NewTicker(staggerDuration)
		defer ticker.Stop()
	}

	for i := 0; i < numWorkers; i++ {
		if i > 0 && ticker != nil {
			select {
			case <-ctx.Done():
				waitWithHardStop(ctx, &wg, 3*time.Second)
				result := accumulator.toResult()
				execstatus.ApplyFailureStatus(&result, plan.WebSocketFailurePercentage)
				return result, nil
			case <-ticker.C:
			}
		}

		wg.Add(1)
		go func(vuID int) {
			defer wg.Done()
			activeUsers.Add(1)
			defer activeUsers.Add(-1)

			r.executeVU(ctx, plan, accumulator, &activeUsers, durationSec)
		}(i)
	}

	// Safety net: never let a run stay in running state forever if a worker is blocked.
	// Timeout = durationSec + 15s buffer. The 15s buffer allows for:
	// - Workers to gracefully exit after test duration
	// - Context cancellation to propagate
	// - Final metrics recording
	// If workers don't exit within this window, force context cancellation.
	hardStop := time.NewTimer(time.Duration(durationSec+15) * time.Second)
	defer hardStop.Stop()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Workers completed cleanly
	case <-hardStop.C:
		// Hard timeout: force all workers to exit
		cancel()
		// Grace period: 3s for workers to acknowledge context cancellation
		waitWithHardStop(ctx, &wg, 3*time.Second)
	}

	result := accumulator.toResult()
	execstatus.ApplyFailureStatus(&result, plan.WebSocketFailurePercentage)
	return result, nil
}

func waitWithHardStop(ctx context.Context, wg *sync.WaitGroup, grace time.Duration) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		select {
		case <-done:
		case <-time.After(grace):
		}
	case <-time.After(grace):
	}
}

func (r *Runner) executeVU(ctx context.Context, plan domexec.Plan, acc *runAccumulator, activeUsers *atomic.Int32, durationSec int) {
	vars := make(map[string]string)

	// Execute pre-scenarios (setup/auth)
	for _, scenario := range plan.Scenarios {
		if scenario.Role == "pre" {
			targetURL := strings.TrimSpace(scenario.TargetURL)
			if targetURL == "" {
				targetURL = plan.TargetURL
			}
			for _, route := range scenario.Routes {
				r.executeScenarioRoute(ctx, route, vars, acc, activeUsers, targetURL)
			}
		}
	}

	// Execute main WebSocket routes until the run context expires.
	hasWSRoutes := false
	for _, route := range plan.Routes {
		if strings.ToUpper(route.Method) == "WS" {
			hasWSRoutes = true
			break
		}
	}
	if hasWSRoutes {
		for ctx.Err() == nil {
			// Wrap each cycle in a closure so defer runs even when the context is
			// cancelled mid-route — guaranteeing all connections are closed.
			func() {
				connPool := make(map[string]*websocket.Conn)
				defer closeAllConnections(connPool)
				for _, route := range plan.Routes {
					if strings.ToUpper(route.Method) == "WS" {
						r.executeWebSocketRouteWithPool(ctx, route, vars, acc, activeUsers, plan.TargetURL, durationSec, connPool)
					}
				}
			}()
		}
	}

	// Execute post-scenarios (cleanup)
	for _, scenario := range plan.Scenarios {
		if scenario.Role == "post" {
			targetURL := strings.TrimSpace(scenario.TargetURL)
			if targetURL == "" {
				targetURL = plan.TargetURL
			}
			for _, route := range scenario.Routes {
				r.executeScenarioRoute(ctx, route, vars, acc, activeUsers, targetURL)
			}
		}
	}
}

func (r *Runner) executeScenarioRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string) {
	if strings.ToUpper(route.Method) == "WS" {
		r.executeScenarioWebSocketRoute(ctx, route, vars, acc, activeUsers, baseURL)
	} else {
		r.executeScenarioHTTPRoute(ctx, route, vars, acc, activeUsers, baseURL)
	}
}

func (r *Runner) executeScenarioHTTPRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string) {
	client := &http.Client{}
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	targetURL, err := injector.BuildRouteURL(baseURL, route, injector.NoRotateIdx)
	if err != nil {
		acc.recordMessage(route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
		return
	}
	bodyBytes, requestBody, err := buildScenarioHTTPBody(route, 0)
	if err != nil {
		acc.recordMessage(route, 0, false, http.StatusBadRequest, 0, int(activeUsers.Load()), recordOpts{ActualURL: targetURL})
		return
	}
	reqCtx := context.WithoutCancel(ctx)
	reqCtx, cancel := context.WithTimeout(reqCtx, infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS))
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, route.Method, targetURL, bytes.NewReader(bodyBytes))
	if err != nil {
		acc.recordMessage(route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{RequestBody: requestBody, ActualURL: targetURL})
		return
	}
	for key, value := range route.Headers {
		req.Header.Set(key, fmt.Sprint(value))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	actualHeaders := marshalHeaders(req.Header)

	resp, err := client.Do(req)
	elapsed := float64(time.Since(start).Milliseconds())
	if err != nil || resp == nil {
		acc.recordMessage(route, elapsed, false, httpStatusCode(err, resp), 0, int(activeUsers.Load()), recordOpts{RequestBody: requestBody, ActualURL: targetURL, ActualHeaders: actualHeaders})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	for _, ext := range route.Extractors {
		if ext.Rule != "" && ext.VarName != "" {
			seqExt := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
			val, _ := seqExt.Extract(resp.StatusCode, resp.Header, body)
			if val != "" {
				vars[ext.VarName] = val
			}
		}
	}
	success := resp.StatusCode == route.SLA.ExpectedStatusCode
	responseBody := ""
	responseHeaders := ""
	if !success {
		responseBody = string(body)
		responseHeaders = marshalHeaders(resp.Header)
	}
	acc.recordMessage(route, elapsed, success, resp.StatusCode, len(body), int(activeUsers.Load()), recordOpts{RequestBody: requestBody, ActualURL: targetURL, ActualHeaders: actualHeaders, ResponseBody: responseBody, ResponseHeaders: responseHeaders})
}

func buildScenarioHTTPBody(route domexec.RouteDefinition, iterationCount int) ([]byte, string, error) {
	// Precedence: BodyTemplate (if set) > BodyPayload (fallback)
	// Use cases:
	//   - BodyTemplate: dynamic content with variable substitution ($param per iteration)
	//   - BodyPayload: static JSON body sent for all iterations
	if strings.TrimSpace(route.BodyTemplate) != "" {
		renderedBody, err := renderBodyTemplate(route.BodyTemplate, route.BodyParams, iterationCount)
		if err != nil {
			return nil, "", err
		}
		return []byte(renderedBody), renderedBody, nil
	}

	bodyBytes, err := injector.BuildRequestBody(route)
	if err != nil {
		return nil, "", err
	}
	if len(bodyBytes) == 0 {
		return nil, "", nil
	}
	return bodyBytes, string(bodyBytes), nil
}

func renderBodyTemplate(template string, params []domexec.BodyParam, iterationCount int) (string, error) {
	// Substitute $paramName placeholders with values from params using round-robin.
	// Example: template="{"user":"$name"}", params=[{name:"name", values:["alice","bob"]}]
	// At iteration 0: "{"user":"alice"}"
	// At iteration 1: "{"user":"bob"}"
	// At iteration 2: "{"user":"alice"}" (wraps around)
	body := template
	if len(params) > 0 {
		for _, param := range params {
			if len(param.Values) == 0 {
				continue
			}
			value := param.Values[iterationCount%len(param.Values)]
			quotedValue, _ := json.Marshal(value)
			body = strings.ReplaceAll(body, `"$`+param.Name+`"`, string(quotedValue))
			body = strings.ReplaceAll(body, "$"+param.Name, injector.JSONEncodeValue(value))
		}
	}

	if !json.Valid([]byte(body)) {
		return "", fmt.Errorf("rendered body_template is not valid JSON (WebSocket scenarios require JSON payloads)")
	}

	return body, nil
}

func httpStatusCode(err error, resp *http.Response) int {
	if resp != nil && resp.StatusCode > 0 {
		return resp.StatusCode
	}
	if err == nil {
		return 200
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "i/o timeout") {
		return http.StatusGatewayTimeout
	}
	if errors.Is(err, io.EOF) || strings.Contains(err.Error(), "connection refused") || strings.Contains(err.Error(), "no such host") {
		return http.StatusBadGateway
	}
	return http.StatusBadGateway
}

func (r *Runner) executeScenarioWebSocketRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string) {
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	targetURL, err := buildWebSocketRouteURL(baseURL, route, injector.NoRotateIdx)
	if err != nil {
		acc.recordHandshake(route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
		return
	}

	// Extract the intended message body before dialling so it can be reported even on dial failure.
	bodyStableKey := route.Method + " " + route.Path + "|body"
	intendedMsg := injector.ExtractMessageText(route.BodyPayload, bodyStableKey, injector.NoRotateIdx)
	intendedMsg = domexec.ResolveTemplates(intendedMsg, vars)
	intendedMsg = applyInjections(intendedMsg, vars)

	conn, dialResp, reqHeaders, respHeaders, dialLatency, dialErr := dialWebSocket(ctx, targetURL, route, injector.NoRotateIdx)
	if dialErr != nil {
		acc.recordHandshake(route, dialLatency, false, websocketStatusCode(dialErr, dialResp), 0, int(activeUsers.Load()), recordOpts{
			RequestBody:     intendedMsg,
			ActualURL:       targetURL,
			ActualHeaders:   reqHeaders,
			ResponseHeaders: respHeaders,
		})
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	msg := intendedMsg
	if msg != "" {
		writeCtx, writeCancel := ctxWithWriteDeadline(ctx, route.TimeoutMS)
		defer writeCancel()
		start := time.Now()
		err = conn.Write(writeCtx, websocket.MessageText, []byte(msg))
		sendLatency := float64(time.Since(start).Milliseconds())

		if err != nil {
			acc.recordMessage(route, sendLatency, false, websocketStatusCode(err, nil), len(msg), int(activeUsers.Load()), recordOpts{
				RequestBody:   msg,
				ActualURL:     targetURL,
				ActualHeaders: reqHeaders,
			})
			return
		}
	}

	readTimeout := time.Duration(route.ReadTimeoutMS) * time.Millisecond
	if readTimeout == 0 {
		readTimeout = 5 * time.Second
	}

	readCtx, readCancel := ctxWithReadDeadline(ctx, readTimeout)
	defer readCancel()
	start := time.Now()
	_, data, err := conn.Read(readCtx)
	recvLatency := float64(time.Since(start).Milliseconds())

	if err == nil {
		for _, ext := range route.Extractors {
			if ext.Rule != "" && ext.VarName != "" {
				seqExt := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
				val, _ := seqExt.Extract(200, nil, data)
				if val != "" {
					vars[ext.VarName] = val
				}
			}
		}
		acc.recordMessage(route, recvLatency, true, 200, len(data), int(activeUsers.Load()), recordOpts{
			RequestBody:   msg,
			ActualURL:     targetURL,
			ActualHeaders: reqHeaders,
		})
	} else {
		if msg != "" {
			acc.recordMessage(route, recvLatency, false, websocketStatusCode(err, nil), 0, int(activeUsers.Load()), recordOpts{
				RequestBody:   msg,
				ActualURL:     targetURL,
				ActualHeaders: reqHeaders,
			})
		} else {
			acc.recordHandshake(route, recvLatency, false, websocketStatusCode(err, nil), 0, int(activeUsers.Load()), recordOpts{
				ActualURL:     targetURL,
				ActualHeaders: reqHeaders,
			})
		}
	}
}

func (r *Runner) executeWebSocketRouteWithPool(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, durationSec int,
	connPool map[string]*websocket.Conn) {
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	// When rotate_on_reconnect is false (default): resolve URL once; all reconnects reuse the same token.
	// When true: re-resolve on every dial so that round-robin counters advance per reconnect.
	var fixedTargetURL string
	if !route.RotateOnReconnect {
		var err error
		fixedTargetURL, err = buildWebSocketRouteURL(baseURL, route, injector.NoRotateIdx)
		if err != nil {
			acc.recordHandshake(route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
			return
		}
	}

	endTime, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		endTime = time.Now().Add(time.Duration(durationSec) * time.Second)
	}

	for time.Now().Before(endTime) {
		select {
		case <-ctx.Done():
			return
		default:
		}

		targetURL := fixedTargetURL
		dialRotateIdx := injector.NoRotateIdx
		if route.RotateOnReconnect {
			var err error
			// Advance a single per-route counter once so every query/path param
			// in this URL-build gets the same list index (avoids appInstanceId/token mismatch
			// when multiple VUs reconnect simultaneously).
			routeRotateKey := route.Method + " " + route.Path + "|rotate"
			rotActual, _ := acc.rotateCounters.LoadOrStore(routeRotateKey, new(atomic.Int64))
			rotateIdx := rotActual.(*atomic.Int64).Add(1) - 1
			dialRotateIdx = rotateIdx
			targetURL, err = buildWebSocketRouteURL(baseURL, route, rotateIdx)
			if err != nil {
				acc.recordHandshake(route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
				select {
				case <-ctx.Done():
					return
				case <-time.After(200 * time.Millisecond):
				}
				continue
			}
		}

		// Get or create connection from pool.
		conn, exists := connPool[targetURL]
		dialLatency := 0.0
		dialReqHeaders := ""
		if !exists || conn == nil {
			var reqHeaders, respHeaders string
			var dialErr error
			var dialResp *http.Response
			conn, dialResp, reqHeaders, respHeaders, dialLatency, dialErr = dialWebSocket(ctx, targetURL, route, dialRotateIdx)
			if dialErr != nil {
				bodyStableKey := route.Method + " " + route.Path + "|body"
				intendedMsg := injector.ExtractMessageText(route.BodyPayload, bodyStableKey, dialRotateIdx)
				intendedMsg = domexec.ResolveTemplates(intendedMsg, vars)
				intendedMsg = applyInjections(intendedMsg, vars)
				acc.recordHandshake(route, dialLatency, false, websocketStatusCode(dialErr, dialResp), 0, int(activeUsers.Load()), recordOpts{
					RequestBody:     intendedMsg,
					ActualURL:       targetURL,
					ActualHeaders:   reqHeaders,
					ResponseHeaders: respHeaders,
				})
				// Brief backoff before retrying to avoid tight reconnect loops.
				select {
				case <-ctx.Done():
					return
				case <-time.After(200 * time.Millisecond):
				}
				continue
			}
			dialReqHeaders = reqHeaders
			connPool[targetURL] = conn
		}

		isNewConn := !exists || conn == nil
		switch r.executeMessageLoop(ctx, route, vars, acc, activeUsers, conn, endTime, targetURL, dialLatency, isNewConn, dialRotateIdx, dialReqHeaders) {
		case wsLoopDone:
			delete(connPool, targetURL)
			return
		case wsLoopReconnect:
			if connPool[targetURL] != nil {
				_ = connPool[targetURL].Close(websocket.StatusGoingAway, "")
			}
			delete(connPool, targetURL)
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
			continue
		}
	}
}

type wsLoopResult int

const (
	wsLoopDone wsLoopResult = iota
	wsLoopReconnect
)

func (r *Runner) executeMessageLoop(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32,
	conn *websocket.Conn, endTime time.Time, targetURL string, dialLatency float64, isNewConn bool, rotateIdx int64, dialReqHeaders string) wsLoopResult {

	messageInterval := time.Duration(route.MessageIntervalMS) * time.Millisecond
	readTimeout := time.Duration(route.ReadTimeoutMS) * time.Millisecond
	if readTimeout == 0 {
		readTimeout = 5 * time.Second
	}
	receivedCount := 0

	// Determine close frame code/reason for this route.
	closeCode := websocket.StatusNormalClosure
	if route.CloseCode > 0 {
		closeCode = websocket.StatusCode(route.CloseCode)
	}
	closeReason := route.CloseReason

	for time.Now().Before(endTime) {
		select {
		case <-ctx.Done():
			_ = conn.Close(closeCode, closeReason)
			return wsLoopDone
		default:
		}

		// Send message with template resolution and injections
		bodyStableKey := route.Method + " " + route.Path + "|body"
		msg := injector.ExtractMessageText(route.BodyPayload, bodyStableKey, rotateIdx)
		msg = domexec.ResolveTemplates(msg, vars)
		msg = applyInjections(msg, vars)
		recordReadFailure := func(responseTimeMS float64, statusCode int) {
			if msg != "" || receivedCount > 0 {
				acc.recordMessage(route, responseTimeMS, false, statusCode, 0, int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
				return
			}
			acc.recordHandshake(route, responseTimeMS, false, statusCode, 0, int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
		}
		if msg != "" {
			writeCtx, writeCancel := ctxWithWriteDeadline(ctx, route.TimeoutMS)
			sendStart := time.Now()
			err := conn.Write(writeCtx, websocket.MessageText, []byte(msg))
			writeCancel()
			sendLatency := float64(time.Since(sendStart).Milliseconds())

			if err != nil {
				// Run ended cleanly — discard the in-flight write, don't record as failure.
				if ctx.Err() != nil {
					_ = conn.Close(closeCode, closeReason)
					return wsLoopDone
				}
				acc.recordMessage(route, sendLatency, false, websocketStatusCode(err, nil), len(msg), int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
				return wsLoopReconnect
			}
		}

		// Receive response with timeout
		readCtx, readCancel := ctxWithReadDeadline(ctx, readTimeout)
		recvStart := time.Now()
		_, data, err := conn.Read(readCtx)
		readCancel()
		recvLatency := float64(time.Since(recvStart).Milliseconds())

		if err != nil {
			// Run ended cleanly — context was cancelled while read was in-flight.
			if ctx.Err() != nil {
				_ = conn.Close(closeCode, closeReason)
				return wsLoopDone
			}
			// Detect close frames from the server (normal or abnormal).
			// StatusGoingAway (1001) and StatusAbnormalClosure (1006) are expected
			// on passive/keep-alive routes; anything else is an unexpected close.
			if code := websocket.CloseStatus(err); code != -1 {
				if code != websocket.StatusGoingAway && code != websocket.StatusAbnormalClosure {
					if msg == "" && receivedCount >= 2 {
						return wsLoopReconnect
					}
					recordReadFailure(recvLatency, int(code))
					return wsLoopReconnect
				}
				// Going-away / abnormal closure → silent reconnect for passive routes.
				if msg == "" && receivedCount >= 2 {
					return wsLoopReconnect
				}
				recordReadFailure(recvLatency, int(code))
				return wsLoopReconnect
			}
			// Read timed out (context deadline exceeded on readCtx).
			if errors.Is(err, context.DeadlineExceeded) {
				if msg == "" && receivedCount == 0 {
					statusCode := route.SLA.ExpectedStatusCode
					if statusCode == 0 {
						statusCode = 200
					}
					// Passive websocket routes can intentionally receive no app frames.
					// Only record the handshake on a fresh connection — pool-reused connections
					// have dialLatency==0 and would skew the handshake distribution.
					if isNewConn {
						acc.recordHandshake(route, dialLatency, true, statusCode, 0, int(activeUsers.Load()), recordOpts{ActualURL: targetURL, ActualHeaders: dialReqHeaders})
					}
					if ctx.Err() != nil {
						_ = conn.Close(closeCode, closeReason)
						return wsLoopDone
					}
					return wsLoopReconnect
				}
				if msg == "" && ctx.Err() != nil {
					_ = conn.Close(closeCode, closeReason)
					return wsLoopDone
				}
				if msg != "" {
					// Guard: test duration ended while the read was in-flight.
					// Without this check, the deadline-exceeded error from a
					// normal run end would be misreported as a 1006 failure and
					// pile into the last timestamp bucket — the N-1 second spike.
					if ctx.Err() != nil {
						_ = conn.Close(closeCode, closeReason)
						return wsLoopDone
					}
					acc.recordMessage(route, recvLatency, false, websocketStatusCode(err, nil), 0, int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
				}
				return wsLoopReconnect
			}
			// All other network errors (connection reset, broken pipe, etc.).
			if msg == "" && receivedCount >= 2 {
				return wsLoopReconnect
			}
			recordReadFailure(recvLatency, websocketStatusCode(err, nil))
			return wsLoopReconnect
		} else {
			// Validate response and record result
			valid := infraexec.ValidateResponse(route, data)
			responseBody := ""
			if !valid {
				responseBody = string(data)
			}
			acc.recordMessage(route, recvLatency, valid, 200, len(data), int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders, ResponseBody: responseBody})
			receivedCount++

			// Extract variables from response
			for _, ext := range route.Extractors {
				if ext.Rule != "" && ext.VarName != "" {
					seqExt := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
					val, err := seqExt.Extract(200, nil, data)
					if err == nil && val != "" {
						vars[ext.VarName] = val
					}
				}
			}
		}

		// Sleep for message interval
		if messageInterval > 0 {
			select {
			case <-ctx.Done():
				_ = conn.Close(closeCode, closeReason)
				return wsLoopDone
			case <-time.After(messageInterval):
			}
		}
	}

	_ = conn.Close(closeCode, closeReason)
	return wsLoopDone
}

// dialWebSocket opens a WebSocket connection and returns the connection, HTTP upgrade response,
// the outgoing request headers (reqHeaders), the server response headers (respHeaders),
// dial latency, and any error.
func dialWebSocket(ctx context.Context, targetURL string, route domexec.RouteDefinition, rotateIdx int64) (*websocket.Conn, *http.Response, string, string, float64, error) {
	dialTimeout := infraexec.CalculateRequestTimeout(ctx, 0)
	dialCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dialTimeout)
	defer cancel()

	headers := make(http.Header)
	for key, val := range route.Headers {
		stableKey := route.Method + " " + route.Path + "|header|" + key
		headers.Set(key, injector.ResolveHeaderValue(val, stableKey, rotateIdx))
	}
	reqHeaders := marshalHeaders(headers)

	// A fresh transport per dial guarantees a brand-new TCP connection for every
	// upgrade (servers like Blaze reject a second WS handshake on a reused socket
	// with 422). The transport is closed immediately after the dial so its
	// per-connection readLoop/writeLoop goroutines cannot leak: on success the WS
	// conn is hijacked out of the transport's pool and survives; on failure the
	// leftover connection is evicted. Without this, every reconnect at high RPS
	// leaks ~2 goroutines, ballooning to tens of thousands and pinning the CPU.
	transport := &http.Transport{
		ForceAttemptHTTP2: false,
		IdleConnTimeout:   time.Second,
	}
	defer transport.CloseIdleConnections()

	start := time.Now()
	conn, resp, err := websocket.Dial(dialCtx, targetURL, &websocket.DialOptions{
		HTTPHeader: headers,
		HTTPClient: &http.Client{Transport: transport},
	})
	dialLatency := float64(time.Since(start).Milliseconds())

	respHeaders := ""
	if resp != nil && resp.Header != nil {
		respHeaders = marshalHeaders(resp.Header)
	}
	return conn, resp, reqHeaders, respHeaders, dialLatency, err
}

func closeAllConnections(connPool map[string]*websocket.Conn) {
	for _, conn := range connPool {
		if conn != nil {
			_ = conn.Close(websocket.StatusNormalClosure, "")
		}
	}
}

// ctxWithReadDeadline returns a context that expires at the earlier of:
// the parent context deadline and now+readTimeout.
// Inherits parent cancellation so that when the run ends (parent deadline or
// explicit cancel), the in-flight read is interrupted immediately and
// ctx.Err() is guaranteed non-nil when conn.Read returns — eliminating the
// timing race that caused false 1006 errors at end-of-test.
// The caller must call cancel() when the read completes.
func ctxWithReadDeadline(parent context.Context, readTimeout time.Duration) (context.Context, context.CancelFunc) {
	deadline := time.Now().Add(readTimeout)
	if d, ok := parent.Deadline(); ok && !d.After(deadline) {
		// Parent expires at or before the read timeout — let the parent govern.
		// Using WithCancel avoids creating a second timer for the same instant,
		// which would race with the parent's timer and make ctx.Err() transiently
		// nil when conn.Read unblocks, causing false 1006 failures.
		return context.WithCancel(parent)
	}
	return context.WithDeadline(parent, deadline)
}

// ctxWithWriteDeadline returns a context capped at the parent deadline or
// the per-route write timeout (whichever is sooner).
// Inherits parent cancellation for the same reason as ctxWithReadDeadline.
// The caller must call cancel() when the write completes.
func ctxWithWriteDeadline(parent context.Context, timeoutMS int) (context.Context, context.CancelFunc) {
	writeTimeout := infraexec.CalculateRequestTimeout(parent, timeoutMS)
	deadline := time.Now().Add(writeTimeout)
	if d, ok := parent.Deadline(); ok && !d.After(deadline) {
		return context.WithCancel(parent)
	}
	return context.WithDeadline(parent, deadline)
}

func websocketStatusCode(err error, httpResp *http.Response) int {
	if err == nil {
		if httpResp != nil {
			return httpResp.StatusCode
		}
		return int(websocket.StatusNormalClosure)
	}

	if code := websocket.CloseStatus(err); code != -1 {
		return int(code)
	}

	if httpResp != nil && httpResp.StatusCode > 0 {
		return httpResp.StatusCode
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return int(websocket.StatusAbnormalClosure)
	}
	if errors.Is(err, io.EOF) || strings.Contains(err.Error(), "unexpected EOF") {
		return int(websocket.StatusAbnormalClosure)
	}

	// All other network-level errors (connection reset, broken pipe, etc.) are
	// abnormal closures — no WebSocket close frame was received.
	return int(websocket.StatusAbnormalClosure)
}

func applyInjections(msg string, vars map[string]string) string {
	for key, val := range vars {
		msg = strings.ReplaceAll(msg, "$"+key, val)
	}
	return msg
}

func buildWebSocketRouteURL(baseURL string, route domexec.RouteDefinition, rotateIdx int64) (string, error) {
	resolvedURL, err := injector.BuildRouteURL(baseURL, route, rotateIdx)
	if err != nil {
		return "", err
	}
	parsedURL, _ := url.Parse(resolvedURL)
	switch parsedURL.Scheme {
	case "http":
		parsedURL.Scheme = "ws"
	case "https":
		parsedURL.Scheme = "wss"
	case "":
		parsedURL.Scheme = "ws"
	}
	return parsedURL.String(), nil
}


