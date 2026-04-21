package websocket

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	domexec "openload-backend/internal/domain/execution"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"
)

// Runner implements domain/execution.Runner for WebSocket load tests.
type Runner struct{}

func New() *Runner {
	return &Runner{}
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

func (a *runAccumulator) record(route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int) {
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
		a.errors = append(a.errors, domexec.ErrorEvent{
			Timestamp:      ts,
			Method:         route.Method,
			Path:           route.Path,
			StatusCode:     statusCode,
			ResponseTimeMS: responseTimeMS,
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
				p99 := percentile(routeMetrics.ResponseTimesMS, 99)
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
	durationSec := maxInt(plan.DurationSeconds, 1)
	rampUpSec := maxInt(plan.RampUpSeconds, 1)
	loadValue := maxInt(plan.LoadValue, 1)

	// WebSocket only supports workers mode
	numWorkers := loadValue
	accumulator := newRunAccumulator(plan.Routes, numWorkers, rampUpSec, durationSec)

	ctx, cancel := context.WithTimeout(ctx, time.Duration(durationSec)*time.Second)
	defer cancel()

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
			return accumulator.toResult(), nil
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
	return accumulator.toResult(), nil
}

func (r *Runner) executeVU(ctx context.Context, plan domexec.Plan, acc *runAccumulator, activeUsers *atomic.Int32) {
	vars := make(map[string]string)
	targetURL := plan.TargetURL

	// Execute all WebSocket routes
	for _, route := range plan.Routes {
		if strings.ToUpper(route.Method) == "WS" {
			r.executeWebSocketRoute(ctx, route, vars, acc, &atomic.Int32{}, targetURL, plan.DurationSeconds)
		}
	}
}

func (r *Runner) executeWebSocketRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, durationSec int) {

	// Persistent WebSocket connection for test duration
	targetURL := wsURL(baseURL, route.Path)
	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}

	start := time.Now()
	conn, _, err := dialer.DialContext(ctx, targetURL, nil)
	dialLatency := float64(time.Since(start).Milliseconds())

	if err != nil {
		acc.record(route, dialLatency, false, 0, 0, int(activeUsers.Load()))
		return
	}
	defer conn.Close()
	acc.record(route, dialLatency, true, 200, 0, int(activeUsers.Load()))

	// Message send/receive loop for test duration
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

		// Send message
		msg := applyInjections(route.BodyPayload, vars)
		start = time.Now()
		err = conn.WriteMessage(websocket.TextMessage, []byte(msg))
		sendLatency := float64(time.Since(start).Milliseconds())

		if err != nil {
			acc.record(route, sendLatency, false, 0, len(msg), int(activeUsers.Load()))
			return
		}
		acc.record(route, sendLatency, true, 200, len(msg), int(activeUsers.Load()))

		// Receive with timeout
		conn.SetReadDeadline(time.Now().Add(readTimeout))
		start = time.Now()
		_, data, err := conn.ReadMessage()
		recvLatency := float64(time.Since(start).Milliseconds())

		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				return
			}
			if strings.Contains(err.Error(), "i/o timeout") {
				// Timeout recorded but not counted as failure for persistent connections
				acc.record(route, recvLatency, true, 200, 0, int(activeUsers.Load()))
			} else {
				acc.record(route, recvLatency, false, 0, 0, int(activeUsers.Load()))
				return
			}
		} else {
			acc.record(route, recvLatency, true, 200, len(data), int(activeUsers.Load()))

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

func applyInjections(payload interface{}, vars map[string]string) string {
	msg := fmt.Sprintf("%v", payload)
	for key, val := range vars {
		msg = strings.ReplaceAll(msg, "$"+key, val)
	}
	return msg
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	if len(values) == 1 {
		return values[0]
	}

	// Simple percentile calculation
	sorted := make([]float64, len(values))
	copy(sorted, values)
	// Bubble sort for simplicity (in production, use proper sorting)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}

	idx := int(float64(len(sorted)-1) * p / 100)
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
