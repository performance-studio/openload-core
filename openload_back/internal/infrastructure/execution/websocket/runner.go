package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"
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

type routeAccumulator struct {
	Method          string
	Path            string
	Requests        int
	Failures        int
	ResponseTimesMS []float64
	ContentSizeTotal int64
	SLA             domexec.RouteSLA
}

type historyAccumulator struct {
	Timestamp       int
	UserCount       int
	Requests        int
	Failures        int
	ResponseTimesMS []float64
}

type runAccumulator struct {
	mu           sync.Mutex
	startedAt    time.Time
	durationSec  int
	rampUpSec    int
	workers      int
	routes       map[string]*routeAccumulator
	history      map[int]*historyAccumulator
	errors       []domexec.ErrorEvent
}

func newRunAccumulator(routes []domexec.RouteDefinition, workers, rampUpSec, durationSec int) *runAccumulator {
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
			SLA:    route.SLA,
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
	b, err := json.Marshal(flat)
	if err != nil {
		return ""
	}
	return string(b)
}

func (a *runAccumulator) record(route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, requestBody, actualURL, actualHeaders string) {
	elapsed := time.Since(a.startedAt).Seconds()
	ts := math.Floor(elapsed) + 1
	maxTS := float64(a.durationSec)
	if ts < 1 {
		ts = 1
	}
	if ts > maxTS {
		ts = maxTS
	}

	key := routeKey(route)

	a.mu.Lock()
	defer a.mu.Unlock()

	routeMetrics := a.routes[key]
	routeMetrics.Requests++
	routeMetrics.ResponseTimesMS = append(routeMetrics.ResponseTimesMS, responseTimeMS)
	routeMetrics.ContentSizeTotal += int64(contentLength)
	if !success {
		routeMetrics.Failures++
		resolvedPath := route.Path
		queryStr := ""
		if actualURL != "" {
			if parsed, err := url.Parse(actualURL); err == nil {
				resolvedPath = parsed.Path
				if qVals := parsed.Query(); len(qVals) > 0 {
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
				}
			}
		}
		a.errors = append(a.errors, domexec.ErrorEvent{
			Timestamp:      ts,
			Method:         route.Method,
			Path:           resolvedPath,
			StatusCode:     statusCode,
			ResponseTimeMS: responseTimeMS,
			RequestHeaders: actualHeaders,
			QueryParams:    queryStr,
			RequestBody:    requestBody,
		})
	}

	tsInt := int(ts)
	bucket, ok := a.history[tsInt]
	if !ok {
		bucket = &historyAccumulator{Timestamp: tsInt}
		a.history[tsInt] = bucket
	}
	bucket.Requests++
	bucket.ResponseTimesMS = append(bucket.ResponseTimesMS, responseTimeMS)
	if !success {
		bucket.Failures++
	}
	if activeUsers > bucket.UserCount {
		bucket.UserCount = activeUsers
	}
}

func (a *runAccumulator) Snapshot() domexec.RunSnapshot {
	a.mu.Lock()
	elapsed := int(time.Since(a.startedAt).Seconds())

	// Copy all mutable data under the lock so sorting happens outside.
	routeInputs := make([]infraexec.RouteSnapshotInput, 0, len(a.routes))
	for _, r := range a.routes {
		times := append([]float64(nil), r.ResponseTimesMS...)
		routeInputs = append(routeInputs, infraexec.RouteSnapshotInput{
			Method:          r.Method,
			Path:            r.Path,
			Requests:        r.Requests,
			Failures:        r.Failures,
			ResponseTimesMS: times,
		})
	}
	historyBuckets := make(map[int]*infraexec.HistoryBucketInput, len(a.history))
	for ts, b := range a.history {
		times := append([]float64(nil), b.ResponseTimesMS...)
		historyBuckets[ts] = &infraexec.HistoryBucketInput{
			UserCount:       b.UserCount,
			Requests:        b.Requests,
			Failures:        b.Failures,
			ResponseTimesMS: times,
		}
	}
	a.mu.Unlock()

	return infraexec.BuildSnapshot(elapsed, a.durationSec, routeInputs, historyBuckets)
}

func (a *runAccumulator) toResult() domexec.Result {
	a.mu.Lock()
	defer a.mu.Unlock()

	status := "COMPLETED"
	if len(a.errors) > 0 {
		status = "COMPLETED_WITH_ERRORS"
	}

	routes := make([]domexec.RouteResult, 0, len(a.routes))
	slaPassed := 0
	slaFailed := 0

	for _, routeMetrics := range a.routes {
		result := domexec.RouteResult{
			Method:           routeMetrics.Method,
			Path:             routeMetrics.Path,
			Requests:         routeMetrics.Requests,
			Failures:         routeMetrics.Failures,
			ResponseTimesMS:  routeMetrics.ResponseTimesMS,
			ContentSizeBytes: routeMetrics.ContentSizeTotal,
			SLA:              routeMetrics.SLA,
		}
		routes = append(routes, result)

		// Simple SLA check (P99 latency)
		if routeMetrics.Requests > 0 && len(routeMetrics.ResponseTimesMS) > 0 {
			if routeMetrics.SLA.P99LatencyMS > 0 {
				p99 := infraexec.Percentile(routeMetrics.ResponseTimesMS, 99)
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
			Timestamp:       bucket.Timestamp,
			UserCount:       bucket.UserCount,
			Requests:        bucket.Requests,
			Failures:        bucket.Failures,
			ResponseTimesMS: bucket.ResponseTimesMS,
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
	rampUpSec := infraexec.MaxInt(plan.RampUpSeconds, 1)
	loadValue := infraexec.MaxInt(plan.LoadValue, 1)

	// WebSocket only supports workers mode
	numWorkers := loadValue
	accumulator := newRunAccumulator(plan.Routes, numWorkers, rampUpSec, durationSec)
	r.progressRegistry.Register(plan.RunID, accumulator)

	ctx, cancel := context.WithTimeout(ctx, time.Duration(durationSec)*time.Second)
	defer cancel()
	defer r.progressRegistry.Deregister(plan.RunID)

	activeUsers := atomic.Int32{}
	var wg sync.WaitGroup

	// Staggered startup
	staggerDuration := time.Duration(rampUpSec*1000) / time.Duration(numWorkers)
	ticker := time.NewTicker(staggerDuration)
	defer ticker.Stop()

	for i := 0; i < numWorkers; i++ {
		select {
		case <-ctx.Done():
			wg.Wait()
			result := accumulator.toResult()
			r.applyWebSocketStatus(&result, plan.WebSocketFailurePercentage)
			return result, nil
		case <-ticker.C:
		}

		wg.Add(1)
		go func(vuID int) {
			defer wg.Done()
			activeUsers.Add(1)
			defer activeUsers.Add(-1)

			r.executeVU(ctx, plan, accumulator, &activeUsers)
		}(i)
	}

	wg.Wait()
	result := accumulator.toResult()
	r.applyWebSocketStatus(&result, plan.WebSocketFailurePercentage)
	return result, nil
}

func (r *Runner) executeVU(ctx context.Context, plan domexec.Plan, acc *runAccumulator, activeUsers *atomic.Int32) {
	vars := make(map[string]string)
	connPool := make(map[string]*websocket.Conn) // Target URL → persistent connection
	defer closeAllConnections(connPool)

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

	// Execute main WebSocket routes (reuse connections across routes)
	for _, route := range plan.Routes {
		if strings.ToUpper(route.Method) == "WS" {
			r.executeWebSocketRouteWithPool(ctx, route, vars, acc, activeUsers, plan.TargetURL, plan.DurationSeconds, connPool)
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
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	targetURL := baseURL + route.Path
	start := time.Now()
	req, _ := http.NewRequest("GET", targetURL, nil)
	resp, err := client.Do(req)
	elapsed := float64(time.Since(start).Milliseconds())

	success := err == nil && resp != nil
	if success {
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
		acc.record(route, elapsed, true, resp.StatusCode, len(body), int(activeUsers.Load()), "", targetURL, marshalHeaders(req.Header))
	} else {
		acc.record(route, elapsed, false, 0, 0, int(activeUsers.Load()), "", targetURL, "")
	}
}

func (r *Runner) executeScenarioWebSocketRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string) {
	targetURL := wsURL(baseURL, route.Path)
	dialTimeout := infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS)
	dialCtx := context.WithoutCancel(ctx)
	dialCtx, cancel := context.WithTimeout(dialCtx, dialTimeout)
	defer cancel()

	dialer := websocket.Dialer{
		HandshakeTimeout: dialTimeout,
	}

	// Build request headers from route configuration
	requestHeaders := make(http.Header)
	for key, val := range route.Headers {
		if strVal, ok := val.(string); ok {
			requestHeaders.Set(key, strVal)
		}
	}

	start := time.Now()
	conn, httpResp, err := dialer.DialContext(dialCtx, targetURL, requestHeaders)
	dialLatency := float64(time.Since(start).Milliseconds())

	// Capture response headers for error reporting
	respHeaders := ""
	if httpResp != nil && httpResp.Header != nil {
		respHeaders = marshalHeaders(httpResp.Header)
	}

	if err != nil {
		acc.record(route, dialLatency, false, 0, 0, int(activeUsers.Load()), "", targetURL, respHeaders)
		return
	}
	defer conn.Close()

	msg := extractMessageText(route.BodyPayload)
	msg = applyInjections(msg, vars)
	start = time.Now()
	err = conn.WriteMessage(websocket.TextMessage, []byte(msg))
	sendLatency := float64(time.Since(start).Milliseconds())

	if err != nil {
		acc.record(route, sendLatency, false, 0, len(msg), int(activeUsers.Load()), msg, targetURL, respHeaders)
		return
	}

	readTimeout := time.Duration(route.ReadTimeoutMS) * time.Millisecond
	if readTimeout == 0 {
		readTimeout = 5 * time.Second
	}

	conn.SetReadDeadline(time.Now().Add(readTimeout))
	start = time.Now()
	_, data, err := conn.ReadMessage()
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
		acc.record(route, recvLatency, true, 200, len(data), int(activeUsers.Load()), msg, targetURL, respHeaders)
	} else {
		acc.record(route, recvLatency, false, 0, 0, int(activeUsers.Load()), msg, targetURL, respHeaders)
	}
}

func (r *Runner) executeWebSocketRouteWithPool(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, durationSec int,
	connPool map[string]*websocket.Conn) {

	targetURL := wsURL(baseURL, route.Path)

	// Get or create connection from pool
	conn, exists := connPool[targetURL]
	if !exists || conn == nil {
		// First route for this target: dial and add to pool
		var err error
		conn, err = dialWebSocket(ctx, targetURL)
		if err != nil {
			// Don't record dial failure - connection pool couldn't establish
			return
		}
		connPool[targetURL] = conn
		// Don't record dial success - only message metrics count
	}

	// Send/receive on shared connection
	r.executeMessageLoop(ctx, route, vars, acc, activeUsers, conn, durationSec, targetURL)
}

func (r *Runner) executeWebSocketRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, durationSec int) {

	// Persistent WebSocket connection for test duration (independent connection, not pooled)
	targetURL := wsURL(baseURL, route.Path)
	dialTimeout := infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS)
	dialCtx := context.WithoutCancel(ctx)
	dialCtx, cancel := context.WithTimeout(dialCtx, dialTimeout)
	defer cancel()

	dialer := websocket.Dialer{
		HandshakeTimeout: dialTimeout,
	}

	// Build request headers from route configuration
	requestHeaders := make(http.Header)
	for key, val := range route.Headers {
		if strVal, ok := val.(string); ok {
			requestHeaders.Set(key, strVal)
		}
	}

	start := time.Now()
	conn, httpResp, err := dialer.DialContext(dialCtx, targetURL, requestHeaders)
	dialLatency := float64(time.Since(start).Milliseconds())

	// Capture response headers for error reporting
	respHeaders := ""
	if httpResp != nil && httpResp.Header != nil {
		respHeaders = marshalHeaders(httpResp.Header)
	}

	if err != nil {
		acc.record(route, dialLatency, false, 0, 0, int(activeUsers.Load()), "", targetURL, respHeaders)
		return
	}
	defer conn.Close()
	acc.record(route, dialLatency, true, 200, 0, int(activeUsers.Load()), "", targetURL, respHeaders)

	r.executeMessageLoop(ctx, route, vars, acc, activeUsers, conn, durationSec, targetURL)
}

func (r *Runner) executeMessageLoop(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32,
	conn *websocket.Conn, durationSec int, targetURL string) {

	messageInterval := time.Duration(route.MessageIntervalMS) * time.Millisecond
	readTimeout := time.Duration(route.ReadTimeoutMS) * time.Millisecond
	if readTimeout == 0 {
		readTimeout = 5 * time.Second
	}

	endTime := time.Now().Add(time.Duration(durationSec) * time.Second)
	for time.Now().Before(endTime) {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Send message with injections
		msg := extractMessageText(route.BodyPayload)
		msg = applyInjections(msg, vars)
		sendStart := time.Now()
		err := conn.WriteMessage(websocket.TextMessage, []byte(msg))
		sendLatency := float64(time.Since(sendStart).Milliseconds())

		if err != nil {
			acc.record(route, sendLatency, false, 0, len(msg), int(activeUsers.Load()), msg, targetURL, "")
			return
		}

		// Receive response with timeout
		conn.SetReadDeadline(time.Now().Add(readTimeout))
		recvStart := time.Now()
		_, data, err := conn.ReadMessage()
		recvLatency := float64(time.Since(recvStart).Milliseconds())

		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				acc.record(route, recvLatency, false, 0, 0, int(activeUsers.Load()), msg, targetURL, "")
				return
			}
			if strings.Contains(err.Error(), "i/o timeout") {
				acc.record(route, recvLatency, false, 0, 0, int(activeUsers.Load()), msg, targetURL, "")
			} else {
				acc.record(route, recvLatency, false, 0, 0, int(activeUsers.Load()), msg, targetURL, "")
				return
			}
		} else {
			// Validate response and record result
			valid := infraexec.ValidateResponse(route, data)
			acc.record(route, recvLatency, valid, 200, len(data), int(activeUsers.Load()), msg, targetURL, "")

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
				return
			case <-time.After(messageInterval):
			}
		}
	}
}

// Helpers

func routeKey(route domexec.RouteDefinition) string {
	return route.Method + " " + route.Path
}

func wsURL(baseURL, path string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return baseURL
	}
	if u.Scheme == "http" {
		u.Scheme = "ws"
	} else if u.Scheme == "https" {
		u.Scheme = "wss"
	} else if u.Scheme == "" {
		u.Scheme = "ws"
	}
	if path != "" {
		u.Path = path
	}
	return u.String()
}

func dialWebSocket(ctx context.Context, targetURL string) (*websocket.Conn, error) {
	dialTimeout := infraexec.CalculateRequestTimeout(ctx, 0)
	dialCtx := context.WithoutCancel(ctx)
	dialCtx, cancel := context.WithTimeout(dialCtx, dialTimeout)
	defer cancel()

	dialer := websocket.Dialer{
		HandshakeTimeout: dialTimeout,
	}
	conn, _, err := dialer.DialContext(dialCtx, targetURL, nil)
	return conn, err
}

func closeAllConnections(connPool map[string]*websocket.Conn) {
	for _, conn := range connPool {
		if conn != nil {
			conn.Close()
		}
	}
}

func (r *Runner) applyWebSocketStatus(result *domexec.Result, failureThresholdPercent int) {
	if result.Status == "" {
		result.Status = "COMPLETED"
	}

	if len(result.Routes) == 0 {
		return
	}

	// Calculate failure rate across all routes
	totalRequests := 0
	totalFailures := 0
	for _, route := range result.Routes {
		totalRequests += route.Requests
		totalFailures += route.Failures
	}

	if totalRequests == 0 {
		result.Status = "FAILED"
		return
	}

	failurePercent := (totalFailures * 100) / totalRequests
	if failurePercent > failureThresholdPercent {
		result.Status = "COMPLETED_WITH_ERRORS"
	} else {
		result.Status = "COMPLETED"
	}
}


func extractMessageText(payload interface{}) string {
	if payload == nil {
		return ""
	}

	// If it's a map, try to extract text_body field (for BodyPayload structure)
	if m, ok := payload.(map[string]interface{}); ok {
		if text, exists := m["text_body"]; exists {
			if str, ok := text.(string); ok {
				return str
			}
		}
	}

	// Otherwise convert to string directly
	return fmt.Sprintf("%v", payload)
}

func applyInjections(msg string, vars map[string]string) string {
	for key, val := range vars {
		msg = strings.ReplaceAll(msg, "$"+key, val)
	}
	return msg
}

