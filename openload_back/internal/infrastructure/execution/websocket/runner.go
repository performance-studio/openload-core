package websocket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
	httprunner "openload-backend/internal/infrastructure/execution/http"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"

	"github.com/coder/websocket"
)

// Runner implements domain/execution.Runner for WebSocket load tests.
//
// Concurrency model: one goroutine per virtual user (blocking conn.Read). This
// scales to ~tens of thousands of VUs but the syscall volume (read/write/epoll
// plus connect/close on reconnect) eventually saturates the CPU budget. The
// reducible costs have been addressed: sharded metrics (no global-lock futex
// storm), exponential reconnect backoff (no connect/close storm on failed
// handshakes), and a reused per-VU transport.
//
// TODO(perf, future): the remaining ceiling is the goroutine-per-connection
// model itself. To raise connections-per-core fundamentally, move to an
// event-driven I/O path (e.g. gobwas/ws + epoll/netpoll) servicing many
// connections per goroutine. That is a substantial rewrite and is deliberately
// deferred.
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
// These are the sample counts of the *merged* result: one route, or one history second.
const routeReservoirSize = 10_000
const historyReservoirSize = 500
const maxStoredErrors = 10_000

// Per-shard reservoir capacities. Unlike the HTTP runner, this runner splits
// metrics across accumulatorShards independent accumulators and concatenates
// them in mergeRoutes/mergeHistory, so one shard only needs its 1/N share of the
// figures above. Sizing every shard at the full figure kept accumulatorShards
// times more samples than the result ever reports and cost accumulatorShards
// times the heap — with 16 shards that was ~345 MB of history buckets per
// WebSocket sub-run, charged even to a 48-connection sub-run, because a bucket
// is allocated per shard per second of the run.
//
// Rounded up so the merged capacity is never below the figure above.
const shardRouteReservoirSize = (routeReservoirSize + accumulatorShards - 1) / accumulatorShards
const shardHistoryReservoirSize = (historyReservoirSize + accumulatorShards - 1) / accumulatorShards

type routeAccumulator struct {
	Method             string
	Path               string
	ScenarioRole       string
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
	ContentSizeTotal   int64
	SLA                domexec.RouteSLA
}

func newRouteAccumulator(method, path string, sla domexec.RouteSLA) *routeAccumulator {
	return &routeAccumulator{
		Method:             method,
		Path:               path,
		SLA:                sla,
		ResponseTimes:      infraexec.NewReservoir(shardRouteReservoirSize),
		PassResponseTimes:  infraexec.NewReservoir(shardRouteReservoirSize),
		FailResponseTimes:  infraexec.NewReservoir(shardRouteReservoirSize),
		HandshakeTimes:     infraexec.NewReservoir(shardRouteReservoirSize),
		PassHandshakeTimes: infraexec.NewReservoir(shardRouteReservoirSize),
		FailHandshakeTimes: infraexec.NewReservoir(shardRouteReservoirSize),
		MessageTimes:       infraexec.NewReservoir(shardRouteReservoirSize),
		PassMessageTimes:   infraexec.NewReservoir(shardRouteReservoirSize),
		FailMessageTimes:   infraexec.NewReservoir(shardRouteReservoirSize),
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
		ResponseTimes:      infraexec.NewReservoir(shardHistoryReservoirSize),
		PassResponseTimes:  infraexec.NewReservoir(shardHistoryReservoirSize),
		FailResponseTimes:  infraexec.NewReservoir(shardHistoryReservoirSize),
		HandshakeTimes:     infraexec.NewReservoir(shardHistoryReservoirSize),
		PassHandshakeTimes: infraexec.NewReservoir(shardHistoryReservoirSize),
		FailHandshakeTimes: infraexec.NewReservoir(shardHistoryReservoirSize),
		MessageTimes:       infraexec.NewReservoir(shardHistoryReservoirSize),
		PassMessageTimes:   infraexec.NewReservoir(shardHistoryReservoirSize),
		FailMessageTimes:   infraexec.NewReservoir(shardHistoryReservoirSize),
	}
}

// accumulatorShards is the number of independently-locked metric shards. Each
// worker records into shard (vuID % accumulatorShards), so contention on the hot
// record path scales down by this factor instead of funnelling all (up to ~15k)
// worker goroutines through one mutex — which generated a futex storm dominating
// system CPU. Shards are merged on read (Snapshot / toResult).
const accumulatorShards = 16

// metricShard holds one shard's routes/history/errors behind its own lock.
type metricShard struct {
	mu      sync.Mutex
	routes  map[string]*routeAccumulator
	history map[int]*historyAccumulator
	errors  []domexec.ErrorEvent
}

// routeMetaInfo carries the static metadata for an initially-declared route so
// zero-traffic routes still appear in results even though shards are seeded lazily.
type routeMetaInfo struct {
	Method       string
	Path         string
	ScenarioRole string
	SLA          domexec.RouteSLA
}

type runAccumulator struct {
	startedAt      time.Time
	durationSec    int
	rampUpSec      int
	workers        int
	shards         [accumulatorShards]metricShard
	routeMeta      map[string]routeMetaInfo
	rotateCounters sync.Map
}

func newRunAccumulator(routes []domexec.RouteDefinition, scenarios []domexec.Scenario, workers, rampUpSec, durationSec int) *runAccumulator {
	result := &runAccumulator{
		startedAt:   time.Now(),
		durationSec: durationSec,
		rampUpSec:   rampUpSec,
		workers:     workers,
		routeMeta:   make(map[string]routeMetaInfo, len(routes)),
	}
	for i := range result.shards {
		result.shards[i].routes = make(map[string]*routeAccumulator)
		result.shards[i].history = make(map[int]*historyAccumulator)
	}

	for _, route := range routes {
		key := injector.RouteKey(route)
		result.routeMeta[key] = routeMetaInfo{Method: route.Method, Path: route.Path, SLA: route.SLA}
	}

	for _, scenario := range scenarios {
		for _, route := range scenario.Routes {
			key := injector.RouteKey(route)
			if _, exists := result.routeMeta[key]; !exists {
				result.routeMeta[key] = routeMetaInfo{Method: route.Method, Path: route.Path, ScenarioRole: scenario.Role, SLA: route.SLA}
			}
		}
	}

	return result
}

// mergedRoute is the cross-shard aggregate of one route's metrics.
type mergedRoute struct {
	Method             string
	Path               string
	ScenarioRole       string
	SLA                domexec.RouteSLA
	Requests           int
	Failures           int
	HandshakeRequests  int
	MessageRequests    int
	ContentSizeTotal   int64
	ResponseTimes      []float64
	PassResponseTimes  []float64
	FailResponseTimes  []float64
	HandshakeTimes     []float64
	PassHandshakeTimes []float64
	FailHandshakeTimes []float64
	MessageTimes       []float64
	PassMessageTimes   []float64
	FailMessageTimes   []float64
}

// mergeRoutes aggregates every shard's route metrics into one map keyed by route
// key. Each shard is locked individually (never more than one at a time), so this
// never blocks recording on other shards and cannot deadlock.
func (a *runAccumulator) mergeRoutes() map[string]*mergedRoute {
	merged := make(map[string]*mergedRoute, len(a.routeMeta))
	for key, meta := range a.routeMeta {
		merged[key] = &mergedRoute{Method: meta.Method, Path: meta.Path, ScenarioRole: meta.ScenarioRole, SLA: meta.SLA}
	}
	for i := range a.shards {
		s := &a.shards[i]
		s.mu.Lock()
		for key, rm := range s.routes {
			m := merged[key]
			if m == nil {
				m = &mergedRoute{Method: rm.Method, Path: rm.Path, ScenarioRole: rm.ScenarioRole, SLA: rm.SLA}
				merged[key] = m
			}
			m.Requests += rm.Requests
			m.Failures += rm.Failures
			m.HandshakeRequests += rm.HandshakeRequests
			m.MessageRequests += rm.MessageRequests
			m.ContentSizeTotal += rm.ContentSizeTotal
			m.ResponseTimes = append(m.ResponseTimes, rm.ResponseTimes.Data()...)
			m.PassResponseTimes = append(m.PassResponseTimes, rm.PassResponseTimes.Data()...)
			m.FailResponseTimes = append(m.FailResponseTimes, rm.FailResponseTimes.Data()...)
			m.HandshakeTimes = append(m.HandshakeTimes, rm.HandshakeTimes.Data()...)
			m.PassHandshakeTimes = append(m.PassHandshakeTimes, rm.PassHandshakeTimes.Data()...)
			m.FailHandshakeTimes = append(m.FailHandshakeTimes, rm.FailHandshakeTimes.Data()...)
			m.MessageTimes = append(m.MessageTimes, rm.MessageTimes.Data()...)
			m.PassMessageTimes = append(m.PassMessageTimes, rm.PassMessageTimes.Data()...)
			m.FailMessageTimes = append(m.FailMessageTimes, rm.FailMessageTimes.Data()...)
		}
		s.mu.Unlock()
	}
	return merged
}

// mergedHistory is the cross-shard aggregate of one timestamp bucket.
type mergedHistory struct {
	Timestamp          int
	UserCount          int
	Requests           int
	Failures           int
	ResponseTimes      []float64
	PassResponseTimes  []float64
	FailResponseTimes  []float64
	HandshakeTimes     []float64
	PassHandshakeTimes []float64
	FailHandshakeTimes []float64
	MessageTimes       []float64
	PassMessageTimes   []float64
	FailMessageTimes   []float64
}

func (a *runAccumulator) mergeHistory() map[int]*mergedHistory {
	merged := make(map[int]*mergedHistory)
	for i := range a.shards {
		s := &a.shards[i]
		s.mu.Lock()
		for ts, b := range s.history {
			m := merged[ts]
			if m == nil {
				m = &mergedHistory{Timestamp: ts}
				merged[ts] = m
			}
			m.Requests += b.Requests
			m.Failures += b.Failures
			if b.UserCount > m.UserCount {
				m.UserCount = b.UserCount
			}
			m.ResponseTimes = append(m.ResponseTimes, b.ResponseTimes.Data()...)
			m.PassResponseTimes = append(m.PassResponseTimes, b.PassResponseTimes.Data()...)
			m.FailResponseTimes = append(m.FailResponseTimes, b.FailResponseTimes.Data()...)
			m.HandshakeTimes = append(m.HandshakeTimes, b.HandshakeTimes.Data()...)
			m.PassHandshakeTimes = append(m.PassHandshakeTimes, b.PassHandshakeTimes.Data()...)
			m.FailHandshakeTimes = append(m.FailHandshakeTimes, b.FailHandshakeTimes.Data()...)
			m.MessageTimes = append(m.MessageTimes, b.MessageTimes.Data()...)
			m.PassMessageTimes = append(m.PassMessageTimes, b.PassMessageTimes.Data()...)
			m.FailMessageTimes = append(m.FailMessageTimes, b.FailMessageTimes.Data()...)
		}
		s.mu.Unlock()
	}
	return merged
}

// collectErrors concatenates every shard's error events, capped at maxStoredErrors.
func (a *runAccumulator) collectErrors() []domexec.ErrorEvent {
	var all []domexec.ErrorEvent
	for i := range a.shards {
		s := &a.shards[i]
		s.mu.Lock()
		all = append(all, s.errors...)
		s.mu.Unlock()
	}
	if len(all) > maxStoredErrors {
		all = all[len(all)-maxStoredErrors:]
	}
	return all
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

func (a *runAccumulator) recordHandshake(shard int, route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, opts recordOpts) {
	a.recordWithKind(shard, route, responseTimeMS, success, statusCode, contentLength, activeUsers, opts.RequestBody, opts.ActualURL, opts.ActualHeaders, opts.ResponseBody, opts.ResponseHeaders, true)
}

func (a *runAccumulator) recordMessage(shard int, route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, opts recordOpts) {
	a.recordWithKind(shard, route, responseTimeMS, success, statusCode, contentLength, activeUsers, opts.RequestBody, opts.ActualURL, opts.ActualHeaders, opts.ResponseBody, opts.ResponseHeaders, false)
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

func (a *runAccumulator) recordWithKind(shard int, route domexec.RouteDefinition, responseTimeMS float64, success bool, statusCode int, contentLength int, activeUsers int, requestBody, actualURL, actualHeaders, responseBody, responseHeaders string, isHandshake bool) {
	elapsed := time.Since(a.startedAt).Seconds()
	ts := math.Floor(elapsed) + 1
	maxTS := float64(a.durationSec)
	if ts > maxTS {
		ts = maxTS
	}

	key := injector.RouteKey(route)

	// Build the failure event's expensive fields (url.Parse + json.Marshal) BEFORE
	// taking the shard lock. Doing this work under the lock serializes worker
	// goroutines through a URL parse + JSON marshal on each error.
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

	s := &a.shards[uint(shard)%accumulatorShards]
	s.mu.Lock()
	defer s.mu.Unlock()

	routeMetrics := s.routes[key]
	// Dynamic routes (e.g., from variable injections or scenarios) may not exist in initial accumulator.
	// Lazily create accumulator on first record() call to support routes discovered at runtime.
	if routeMetrics == nil {
		routeMetrics = newRouteAccumulator(route.Method, route.Path, route.SLA)
		s.routes[key] = routeMetrics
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

		if len(s.errors) < maxStoredErrors {
			s.errors = append(s.errors, *errEvent)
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
	bucket, ok := s.history[tsInt]
	if !ok {
		bucket = newHistoryAccumulator(tsInt)
		s.history[tsInt] = bucket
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

	elapsed := int(time.Since(a.startedAt).Seconds())

	merged := a.mergeRoutes()
	routeInputs := make([]infraexec.RouteSnapshotInput, 0, len(merged))
	for _, r := range merged {
		routeInputs = append(routeInputs, infraexec.RouteSnapshotInput{
			Method:           r.Method,
			Path:             r.Path,
			Requests:         r.Requests,
			Failures:         r.Failures,
			ResponseTimesMS:  r.ResponseTimes,
			HandshakeTimesMS: r.HandshakeTimes,
			MessageTimesMS:   r.MessageTimes,
		})
	}
	mergedHist := a.mergeHistory()
	historyBuckets := make(map[int]*infraexec.HistoryBucketInput, len(mergedHist))
	for ts, b := range mergedHist {
		historyBuckets[ts] = &infraexec.HistoryBucketInput{
			UserCount:            b.UserCount,
			Requests:             b.Requests,
			Failures:             b.Failures,
			ResponseTimesMS:      b.ResponseTimes,
			PassResponseTimesMS:  b.PassResponseTimes,
			FailResponseTimesMS:  b.FailResponseTimes,
			HandshakeTimesMS:     b.HandshakeTimes,
			PassHandshakeTimesMS: b.PassHandshakeTimes,
			FailHandshakeTimesMS: b.FailHandshakeTimes,
			MessageTimesMS:       b.MessageTimes,
			PassMessageTimesMS:   b.PassMessageTimes,
			FailMessageTimesMS:   b.FailMessageTimes,
		}
	}
	recentErrors := a.collectErrors()
	if n := len(recentErrors); n > recentErrorsMax {
		recentErrors = append([]domexec.ErrorEvent(nil), recentErrors[n-recentErrorsMax:]...)
	}

	snapshot := infraexec.BuildSnapshot(elapsed, a.durationSec, routeInputs, historyBuckets)
	snapshot.RecentErrors = recentErrors
	return snapshot
}

func (a *runAccumulator) toResult() domexec.Result {
	errs := a.collectErrors()

	status := domanalytics.RunStatusCompleted
	if len(errs) > 0 {
		status = domanalytics.RunStatusCompletedWithErrors
	}

	merged := a.mergeRoutes()
	routes := make([]domexec.RouteResult, 0, len(merged))
	slaPassed := 0
	slaFailed := 0

	for _, routeMetrics := range merged {
		preferredTimes := infraexec.PreferredLatencyTimes(routeMetrics.MessageTimes, routeMetrics.HandshakeTimes, routeMetrics.ResponseTimes)
		result := domexec.RouteResult{
			Method:               routeMetrics.Method,
			Path:                 routeMetrics.Path,
			ScenarioRole:         routeMetrics.ScenarioRole,
			Requests:             routeMetrics.Requests,
			Failures:             routeMetrics.Failures,
			HandshakeCount:       routeMetrics.HandshakeRequests,
			MessageCount:         routeMetrics.MessageRequests,
			ResponseTimesMS:      routeMetrics.ResponseTimes,
			PassResponseTimesMS:  routeMetrics.PassResponseTimes,
			FailResponseTimesMS:  routeMetrics.FailResponseTimes,
			HandshakeTimesMS:     routeMetrics.HandshakeTimes,
			PassHandshakeTimesMS: routeMetrics.PassHandshakeTimes,
			FailHandshakeTimesMS: routeMetrics.FailHandshakeTimes,
			MessageTimesMS:       routeMetrics.MessageTimes,
			PassMessageTimesMS:   routeMetrics.PassMessageTimes,
			FailMessageTimesMS:   routeMetrics.FailMessageTimes,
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

	mergedHist := a.mergeHistory()
	history := make([]domexec.HistoryPoint, 0, len(mergedHist))
	for _, bucket := range mergedHist {
		history = append(history, domexec.HistoryPoint{
			Timestamp:            bucket.Timestamp,
			UserCount:            bucket.UserCount,
			Requests:             bucket.Requests,
			Failures:             bucket.Failures,
			ResponseTimesMS:      bucket.ResponseTimes,
			PassResponseTimesMS:  bucket.PassResponseTimes,
			FailResponseTimesMS:  bucket.FailResponseTimes,
			HandshakeTimesMS:     bucket.HandshakeTimes,
			PassHandshakeTimesMS: bucket.PassHandshakeTimes,
			FailHandshakeTimesMS: bucket.FailHandshakeTimes,
			MessageTimesMS:       bucket.MessageTimes,
			PassMessageTimesMS:   bucket.PassMessageTimes,
			FailMessageTimesMS:   bucket.FailMessageTimes,
		})
	}

	return domexec.Result{
		Status:      status,
		Routes:      routes,
		History:     history,
		ErrorEvents: errs,
		SLAPassed:   slaPassed,
		SLAFailed:   slaFailed,
	}
}

// normalizeMainRoutes marks all main routes in a websocket plan as WS.
//
// The plan kind already chooses the transport for main routes, but historical
// and manual API payloads can still send method GET to describe the upgrade
// request. The websocket runner uses Method == "WS" internally for dispatch
// and metric classification, so normalize only main routes here and leave
// pre/post scenarios untouched because they may contain real HTTP requests.
func normalizeMainRoutes(routes []domexec.RouteDefinition) []domexec.RouteDefinition {
	normalized := make([]domexec.RouteDefinition, len(routes))
	copy(normalized, routes)
	for i := range normalized {
		normalized[i].Method = "WS"
	}
	return normalized
}

func (r *Runner) executeWebSocketRun(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	durationSec := infraexec.MaxInt(plan.DurationSeconds, 1)
	rampUpSec := infraexec.MaxInt(plan.RampUpSeconds, 0)
	loadValue := infraexec.MaxInt(plan.LoadValue, 1)

	plan.Routes = normalizeMainRoutes(plan.Routes)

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

	// Run-scoped counters for pre-hook array round-robin, shared by every VU.
	preHookCounters := injector.NewPreHookCounters()

	// ── Global Pre-Hook (one-shot, before any VU) ──────────────────────
	preHookVars := plan.PreHookVars
	if preHookVars == nil {
		preHookVars = domexec.PreHookResult{}
	}
	if plan.GlobalPreHook != nil {
		hookClient := &http.Client{Timeout: time.Duration(plan.GlobalPreHook.TimeoutSeconds) * time.Second}
		if hookClient.Timeout == 0 {
			hookClient.Timeout = 30 * time.Second
		}
		var err error
		preHookVars, err = httprunner.ExecuteGlobalHook(ctx, hookClient, *plan.GlobalPreHook, nil)
		if err != nil && plan.GlobalPreHook.AbortOnFailure {
			return domexec.Result{}, fmt.Errorf("global pre-hook failed: %w", err)
		}
		plan.PreHookVars = preHookVars
	}
	// Resolve path_params, body_payload, headers, and query_params entries
	// that reference pre-hook variables into inline values/strategy envelopes.
	if len(preHookVars) > 0 {
		plan.Routes = injector.ResolvePreHookPathParams(plan.Routes, preHookVars)
		plan.Routes = injector.ResolvePreHookBodyPayload(plan.Routes, preHookVars)
		plan.Routes = injector.ResolvePreHookHeaders(plan.Routes, preHookVars)
		plan.Routes = injector.ResolvePreHookQueryParams(plan.Routes, preHookVars)
		for i, sc := range plan.Scenarios {
			plan.Scenarios[i].Routes = injector.ResolvePreHookPathParams(sc.Routes, preHookVars)
			plan.Scenarios[i].Routes = injector.ResolvePreHookBodyPayload(sc.Routes, preHookVars)
			plan.Scenarios[i].Routes = injector.ResolvePreHookHeaders(sc.Routes, preHookVars)
			plan.Scenarios[i].Routes = injector.ResolvePreHookQueryParams(sc.Routes, preHookVars)
		}
	}
	// ── End Global Pre-Hook ────────────────────────────────────────────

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

			ws := &workerState{id: vuID, transport: newWSTransport()}
			defer ws.transport.CloseIdleConnections()
			r.executeVU(ctx, plan, accumulator, &activeUsers, durationSec, ws, preHookCounters)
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

	// ── Global Post-Hook (one-shot, after all VUs) ─────────────────────
	if plan.GlobalPostHook != nil {
		hookClient := &http.Client{Timeout: time.Duration(plan.GlobalPostHook.TimeoutSeconds) * time.Second}
		if hookClient.Timeout == 0 {
			hookClient.Timeout = 30 * time.Second
		}
		// Post-hook failure is non-fatal.
		if _, err := httprunner.ExecuteGlobalHook(context.Background(), hookClient, *plan.GlobalPostHook, preHookVars); err != nil {
			log.Printf("global post-hook warning: %v", err)
		}
	}
	// ── End Global Post-Hook ───────────────────────────────────────────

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

// workerState carries per-VU state down the call chain: the metric shard id
// (so each VU records into one shard, avoiding cross-VU lock contention) and a
// reusable HTTP transport for dialing (avoids allocating a transport per dial).
type workerState struct {
	id        int
	transport *http.Transport
}

// newWSTransport builds the transport used for WebSocket upgrades. Idle
// connections are evicted after every dial (see dialWebSocket) so a fresh TCP
// socket is used for each handshake — required because servers reject a second
// WS upgrade on a reused socket (422) — while the transport object itself is
// reused across a VU's dials to avoid per-dial allocation/goroutine churn.
func newWSTransport() *http.Transport {
	return &http.Transport{
		ForceAttemptHTTP2: false,
		IdleConnTimeout:   time.Second,
	}
}

const (
	reconnectBackoffBase = 200 * time.Millisecond
	reconnectBackoffMax  = 5 * time.Second
)

// backoff produces an exponentially increasing delay (capped) for reconnect
// attempts. A rejected handshake will not succeed 200ms later, so backing off
// throttles the dial/connect/close syscall storm that dominates CPU when a large
// fraction of handshakes fail. reset() is called after a successful dial.
type backoff struct {
	attempt int
}

func (b *backoff) next() time.Duration {
	d := reconnectBackoffMax
	if b.attempt < 30 {
		d = reconnectBackoffBase << b.attempt
		if d > reconnectBackoffMax || d <= 0 {
			d = reconnectBackoffMax
		}
		b.attempt++
	}
	return d
}

func (b *backoff) reset() { b.attempt = 0 }

func (r *Runner) executeVU(ctx context.Context, plan domexec.Plan, acc *runAccumulator, activeUsers *atomic.Int32, durationSec int, ws *workerState, preHookCounters *injector.PreHookCounters) {
	vars := make(map[string]string)

	// Inject global pre-hook variables so that {{var_name}} placeholders in
	// text_body, headers, and other template fields resolve correctly.
	// Scalar values seed the map; array values use round-robin across calls.
	// The counter set is shared across all VUs of this run so the round-robin
	// distribution is isolated from other concurrent runs and starts at index 0.
	injector.InjectPreHookVars(vars, plan.PreHookVars, preHookCounters)

	// Execute pre-scenarios (setup/auth)
	for _, scenario := range plan.Scenarios {
		if scenario.Role == "pre" {
			targetURL := strings.TrimSpace(scenario.TargetURL)
			if targetURL == "" {
				targetURL = plan.TargetURL
			}
			for _, route := range scenario.Routes {
				r.executeScenarioRoute(ctx, route, vars, acc, activeUsers, targetURL, ws)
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
						r.executeWebSocketRouteWithPool(ctx, route, vars, acc, activeUsers, plan.TargetURL, durationSec, connPool, ws)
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
				r.executeScenarioRoute(ctx, route, vars, acc, activeUsers, targetURL, ws)
			}
		}
	}
}

func (r *Runner) executeScenarioRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, ws *workerState) {
	if strings.ToUpper(route.Method) == "WS" {
		r.executeScenarioWebSocketRoute(ctx, route, vars, acc, activeUsers, baseURL, ws)
	} else {
		r.executeScenarioHTTPRoute(ctx, route, vars, acc, activeUsers, baseURL, ws)
	}
}

func (r *Runner) executeScenarioHTTPRoute(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, ws *workerState) {
	client := &http.Client{}
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	targetURL, err := injector.BuildRouteURL(baseURL, route, injector.NoRotateIdx)
	if err != nil {
		acc.recordMessage(ws.id, route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
		return
	}
	bodyBytes, requestBody, bodyContentType, err := buildScenarioHTTPBody(route, 0)
	if err != nil {
		acc.recordMessage(ws.id, route, 0, false, http.StatusBadRequest, 0, int(activeUsers.Load()), recordOpts{ActualURL: targetURL})
		return
	}
	reqCtx := context.WithoutCancel(ctx)
	reqCtx, cancel := context.WithTimeout(reqCtx, infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS))
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, route.Method, targetURL, bytes.NewReader(bodyBytes))
	if err != nil {
		acc.recordMessage(ws.id, route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{RequestBody: requestBody, ActualURL: targetURL})
		return
	}
	for key, value := range route.Headers {
		req.Header.Set(key, fmt.Sprint(value))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		if bodyContentType == "" {
			bodyContentType = "application/json"
		}
		req.Header.Set("Content-Type", bodyContentType)
	}
	actualHeaders := marshalHeaders(req.Header)

	resp, err := client.Do(req)
	elapsed := float64(time.Since(start).Milliseconds())
	if err != nil || resp == nil {
		acc.recordMessage(ws.id, route, elapsed, false, httpStatusCode(err, resp), 0, int(activeUsers.Load()), recordOpts{RequestBody: requestBody, ActualURL: targetURL, ActualHeaders: actualHeaders})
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
	acc.recordMessage(ws.id, route, elapsed, success, resp.StatusCode, len(body), int(activeUsers.Load()), recordOpts{RequestBody: requestBody, ActualURL: targetURL, ActualHeaders: actualHeaders, ResponseBody: responseBody, ResponseHeaders: responseHeaders})
}

func buildScenarioHTTPBody(route domexec.RouteDefinition, iterationCount int) ([]byte, string, string, error) {
	// Precedence: BodyTemplate (if set) > BodyPayload (fallback)
	// Use cases:
	//   - BodyTemplate: dynamic content with variable substitution ($param per iteration)
	//   - BodyPayload: static JSON body sent for all iterations
	if strings.TrimSpace(route.BodyTemplate) != "" {
		renderedBody, err := renderBodyTemplate(route.BodyTemplate, route.BodyParams, iterationCount)
		if err != nil {
			return nil, "", "", err
		}
		return []byte(renderedBody), renderedBody, "", nil
	}

	bodyBytes, contentType, err := injector.BuildRequestBody(route)
	if err != nil {
		return nil, "", "", err
	}
	if len(bodyBytes) == 0 {
		return nil, "", "", nil
	}
	return bodyBytes, string(bodyBytes), contentType, nil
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
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, ws *workerState) {
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	targetURL, err := buildWebSocketRouteURL(baseURL, route, injector.NoRotateIdx)
	if err != nil {
		acc.recordHandshake(ws.id, route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
		return
	}

	// Extract the intended message body before dialling so it can be reported even on dial failure.
	bodyStableKey := route.Method + " " + route.Path + "|body"
	intendedMsg := injector.ExtractMessageText(route.BodyPayload, bodyStableKey, injector.NoRotateIdx)
	intendedMsg = domexec.ResolveTemplates(intendedMsg, vars)
	intendedMsg = applyInjections(intendedMsg, vars)

	conn, dialResp, reqHeaders, respHeaders, dialLatency, dialErr := dialWebSocket(ctx, targetURL, route, injector.NoRotateIdx, ws.transport)
	if dialErr != nil {
		acc.recordHandshake(ws.id, route, dialLatency, false, websocketStatusCode(dialErr, dialResp), 0, int(activeUsers.Load()), recordOpts{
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
			acc.recordMessage(ws.id, route, sendLatency, false, websocketStatusCode(err, nil), len(msg), int(activeUsers.Load()), recordOpts{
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
		acc.recordMessage(ws.id, route, recvLatency, true, 200, len(data), int(activeUsers.Load()), recordOpts{
			RequestBody:   msg,
			ActualURL:     targetURL,
			ActualHeaders: reqHeaders,
		})
	} else {
		if msg != "" {
			acc.recordMessage(ws.id, route, recvLatency, false, websocketStatusCode(err, nil), 0, int(activeUsers.Load()), recordOpts{
				RequestBody:   msg,
				ActualURL:     targetURL,
				ActualHeaders: reqHeaders,
			})
		} else {
			acc.recordHandshake(ws.id, route, recvLatency, false, websocketStatusCode(err, nil), 0, int(activeUsers.Load()), recordOpts{
				ActualURL:     targetURL,
				ActualHeaders: reqHeaders,
			})
		}
	}
}

func (r *Runner) executeWebSocketRouteWithPool(ctx context.Context, route domexec.RouteDefinition,
	vars map[string]string, acc *runAccumulator, activeUsers *atomic.Int32, baseURL string, durationSec int,
	connPool map[string]*websocket.Conn, ws *workerState) {
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	// When rotate_on_reconnect is false (default): resolve URL once; all reconnects reuse the same token.
	// When true: re-resolve on every dial so that round-robin counters advance per reconnect.
	var fixedTargetURL string
	if !route.RotateOnReconnect {
		var err error
		fixedTargetURL, err = buildWebSocketRouteURL(baseURL, route, injector.NoRotateIdx)
		if err != nil {
			acc.recordHandshake(ws.id, route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
			return
		}
	}

	endTime, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		endTime = time.Now().Add(time.Duration(durationSec) * time.Second)
	}

	// Exponential backoff for reconnects. A rejected/failed handshake won't
	// succeed again 200ms later, so backing off throttles the connect/close
	// syscall storm. Reset after a successful dial.
	var bo backoff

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
				acc.recordHandshake(ws.id, route, 0, false, 0, 0, int(activeUsers.Load()), recordOpts{})
				select {
				case <-ctx.Done():
					return
				case <-time.After(bo.next()):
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
			conn, dialResp, reqHeaders, respHeaders, dialLatency, dialErr = dialWebSocket(ctx, targetURL, route, dialRotateIdx, ws.transport)
			if dialErr != nil {
				bodyStableKey := route.Method + " " + route.Path + "|body"
				intendedMsg := injector.ExtractMessageText(route.BodyPayload, bodyStableKey, dialRotateIdx)
				intendedMsg = domexec.ResolveTemplates(intendedMsg, vars)
				intendedMsg = applyInjections(intendedMsg, vars)
				acc.recordHandshake(ws.id, route, dialLatency, false, websocketStatusCode(dialErr, dialResp), 0, int(activeUsers.Load()), recordOpts{
					RequestBody:     intendedMsg,
					ActualURL:       targetURL,
					ActualHeaders:   reqHeaders,
					ResponseHeaders: respHeaders,
				})
				// Exponentially back off before retrying to avoid tight reconnect loops.
				select {
				case <-ctx.Done():
					return
				case <-time.After(bo.next()):
				}
				continue
			}
			// Successful dial — reset the reconnect backoff.
			bo.reset()
			dialReqHeaders = reqHeaders
			connPool[targetURL] = conn
		}

		isNewConn := !exists || conn == nil
		switch r.executeMessageLoop(ctx, route, vars, acc, activeUsers, conn, endTime, targetURL, dialLatency, isNewConn, dialRotateIdx, dialReqHeaders, ws) {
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
			case <-time.After(bo.next()):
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
	conn *websocket.Conn, endTime time.Time, targetURL string, dialLatency float64, isNewConn bool, rotateIdx int64, dialReqHeaders string, ws *workerState) wsLoopResult {

	messageInterval := time.Duration(route.MessageIntervalMS) * time.Millisecond
	readTimeout := time.Duration(route.ReadTimeoutMS) * time.Millisecond
	if readTimeout == 0 {
		readTimeout = 5 * time.Second
	}
	receivedCount := 0

	// Hold mode holds the connection open until the run ends: the read always
	// blocks on the run deadline (never woken by the idle read-timeout, which in
	// coder/websocket would close the connection). A real close frame / network
	// error still reconnects (see the error branches below). Sending is orthogonal:
	//   - no payload           → send nothing (pure passive hold)
	//   - payload, no interval → holdSendOnce: main loop sends once, then holds
	//   - payload + interval   → holdPeriodic: a writer goroutine sends every
	//     message_interval concurrently with the held read (coder/websocket allows
	//     one reader + one writer); the main loop itself sends nothing.
	holdSendOnce := route.HoldConnection && len(route.BodyPayload) > 0 && messageInterval == 0
	holdPeriodic := route.HoldConnection && len(route.BodyPayload) > 0 && messageInterval > 0
	if holdPeriodic {
		writerCtx, cancelWriter := context.WithCancel(ctx)
		defer cancelWriter()
		go holdPeriodicWriter(writerCtx, route, vars, conn, messageInterval, rotateIdx)
	}

	// Determine close frame code/reason for this route.
	closeCode := websocket.StatusNormalClosure
	if route.CloseCode > 0 {
		closeCode = websocket.StatusCode(route.CloseCode)
	}
	closeReason := route.CloseReason

	// Record the successful handshake the instant the connection is established,
	// rather than waiting for the first message round-trip or read-timeout window.
	// Without this, passive routes (and routes whose server is slow to respond)
	// recorded nothing for the entire read-timeout window (default 5s), so the live
	// chart was blank for the first few seconds of every run. dialLatency is only
	// meaningful for a freshly dialled connection — pool-reused connections pass
	// isNewConn=false and must not skew the handshake distribution with a 0ms entry.
	if isNewConn && ctx.Err() == nil {
		hsStatus := route.SLA.ExpectedStatusCode
		if hsStatus == 0 {
			hsStatus = 200
		}
		acc.recordHandshake(ws.id, route, dialLatency, true, hsStatus, 0, int(activeUsers.Load()),
			recordOpts{ActualURL: targetURL, ActualHeaders: dialReqHeaders})
	}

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
		// In hold mode the main loop only sends in the send-once case; passive holds
		// send nothing and periodic holds send from the writer goroutine. Clearing
		// msg here also avoids putting a nil/empty BodyPayload's "null"/"{}"
		// marshalling artifact on the wire.
		if route.HoldConnection && !holdSendOnce {
			msg = ""
		}
		recordReadFailure := func(responseTimeMS float64, statusCode int) {
			if msg != "" || receivedCount > 0 {
				acc.recordMessage(ws.id, route, responseTimeMS, false, statusCode, 0, int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
				return
			}
			acc.recordHandshake(ws.id, route, responseTimeMS, false, statusCode, 0, int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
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
				acc.recordMessage(ws.id, route, sendLatency, false, websocketStatusCode(err, nil), len(msg), int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
				return wsLoopReconnect
			}
		}

		// Receive response with timeout. For a hold route, block the read on the run
		// deadline instead of the idle read-timeout so the connection is held open
		// until the run ends (or the server closes) rather than woken every read
		// window — coder/websocket closes the connection when a Read's context
		// expires, so a short read-timeout could not hold it. Any periodic sending
		// is done concurrently by the writer goroutine. coder/websocket auto-pongs
		// server pings while a Read is in flight, so the server won't drop us on
		// pong timeout. Because the read deadline then equals the run deadline, an
		// idle timeout only fires at end-of-run — where ctx.Err() is non-nil and we
		// return wsLoopDone below.
		effectiveReadTimeout := readTimeout
		if route.HoldConnection {
			if hold := time.Until(endTime) + time.Second; hold > effectiveReadTimeout {
				effectiveReadTimeout = hold
			}
		}
		readCtx, readCancel := ctxWithReadDeadline(ctx, effectiveReadTimeout)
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
					// Passive route received no app frame within the read window.
					// The successful handshake was already recorded at connect time,
					// so just decide whether to keep the run alive or reconnect.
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
					acc.recordMessage(ws.id, route, recvLatency, false, websocketStatusCode(err, nil), 0, int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders})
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
			acc.recordMessage(ws.id, route, recvLatency, valid, 200, len(data), int(activeUsers.Load()), recordOpts{RequestBody: msg, ActualURL: targetURL, ActualHeaders: dialReqHeaders, ResponseBody: responseBody})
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

		// Sleep for message interval.
		//
		// This paces the classic request/response loop, where this loop owns
		// sending: send → read reply → wait out the interval. It must NOT apply to
		// holdPeriodic, where sending belongs to holdPeriodicWriter and this loop
		// only reads — sleeping there clamps intake to one frame per interval
		// regardless of how fast the server pushes, which both understates inbound
		// throughput and turns the VU into a slow client whose buffered fan-out
		// eventually gets it dropped. The sleep predates hold mode (it comes from
		// the original request/response runner) and was simply never scoped to it.
		if messageInterval > 0 && !holdPeriodic {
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

// holdPeriodicWriter sends the route's message every interval on a held
// connection until ctx is cancelled (the run ended or the read loop returned) or
// a write fails. It runs concurrently with the main read loop — coder/websocket
// permits one reader plus one writer — enabling a heartbeat/keepalive while the
// connection is held open.
//
// vars is snapshotted and the message resolved once up front: the read loop may
// mutate vars via extractors concurrently, so the writer must not read the live
// map. Successful sends are not recorded (the read loop records on reply, as
// elsewhere); on a write failure the writer simply stops and lets the read side
// observe the broken connection and drive the reconnect.
func holdPeriodicWriter(ctx context.Context, route domexec.RouteDefinition, vars map[string]string, conn *websocket.Conn, interval time.Duration, rotateIdx int64) {
	bodyStableKey := route.Method + " " + route.Path + "|body"
	varsCopy := make(map[string]string, len(vars))
	for k, v := range vars {
		varsCopy[k] = v
	}
	msg := injector.ExtractMessageText(route.BodyPayload, bodyStableKey, rotateIdx)
	msg = domexec.ResolveTemplates(msg, varsCopy)
	msg = applyInjections(msg, varsCopy)
	if msg == "" {
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		writeCtx, cancel := ctxWithWriteDeadline(ctx, route.TimeoutMS)
		err := conn.Write(writeCtx, websocket.MessageText, []byte(msg))
		cancel()
		if err != nil {
			return
		}
	}
}

// dialWebSocket opens a WebSocket connection and returns the connection, HTTP upgrade response,
// the outgoing request headers (reqHeaders), the server response headers (respHeaders),
// dial latency, and any error.
func dialWebSocket(ctx context.Context, targetURL string, route domexec.RouteDefinition, rotateIdx int64, transport *http.Transport) (*websocket.Conn, *http.Response, string, string, float64, error) {
	dialTimeout := infraexec.CalculateRequestTimeout(ctx, 0)
	dialCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dialTimeout)
	defer cancel()

	headers := make(http.Header)
	for key, val := range route.Headers {
		stableKey := route.Method + " " + route.Path + "|header|" + key
		headers.Set(key, injector.ResolveHeaderValue(val, stableKey, rotateIdx))
	}
	reqHeaders := marshalHeaders(headers)

	// The caller's per-VU transport is reused across dials (avoids per-dial
	// allocation), but its idle connections are evicted right after every dial so
	// each upgrade still gets a brand-new TCP socket — servers like Blaze reject a
	// second WS handshake on a reused socket with 422. On success the WS conn is
	// hijacked out of the pool and survives; on failure the leftover connection is
	// evicted so its readLoop/writeLoop goroutines cannot leak (which, unbounded,
	// ballooned to tens of thousands of goroutines and pinned the CPU).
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
