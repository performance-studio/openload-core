package http

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	"openload-backend/internal/infrastructure/execution/autoscale"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
	"openload-backend/internal/infrastructure/execution/helpers/ramp"
	execstatus "openload-backend/internal/infrastructure/execution/helpers/status"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"
)

// workerParkPollInterval is how often an RPS worker parked by the autoscaling
// gate re-checks whether it has been reactivated.
const workerParkPollInterval = 200 * time.Millisecond

// routeRequestResult bundles the outcome of a single route execution.
// Replaces the 8-value return tuple from executeRouteRequest.
type routeRequestResult struct {
	recorded        bool
	responseTimeMS  float64
	success         bool
	statusCode      int
	contentLength   int
	bodyStr         string
	responseBody    string // server response body, captured for failed requests
	responseHeaders string // server response headers, captured for failed requests
	actualURL       string
	actualHeaders   string
}

// Runner implements domain/execution.Runner for HTTP load tests.
type Runner struct {
	progressRegistry *infraexec.ProgressRegistry
	// pressureSampler, when non-nil, overrides the default memory sampler used to
	// drive RPS worker autoscaling. Tests inject a deterministic sampler here.
	pressureSampler autoscale.Sampler
	// autoscaleInterval overrides the autoscaling control interval (default 1s
	// when zero). Tests set a small value to observe scaling within a short run.
	autoscaleInterval time.Duration
}

func New(reg *infraexec.ProgressRegistry) *Runner {
	return &Runner{progressRegistry: reg}
}

func (r *Runner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	if plan.Kind != domexec.ProtocolHTTP {
		return domexec.Result{}, fmt.Errorf("protocol %q not supported by HTTP runner", plan.Kind)
	}

	return r.executeHTTPRun(ctx, plan)
}

// Reservoir sizes cap memory and sort cost regardless of test duration or RPS.
// Route reservoir: 10K samples → sort in ~1ms, percentile error < 1% at p99.
// History reservoir: 500 samples per second → sort in ~0.05ms per bucket.
const routeReservoirSize = 10_000
const historyReservoirSize = 500

// reservoirSample implements Algorithm R.
// n is the 1-based ordinal of the current sample (total count after this one).
func reservoirSample(buf []float64, v float64, n, maxSize int) []float64 {
	if n <= maxSize {
		return append(buf, v)
	}
	j := rand.Intn(n)
	if j < maxSize {
		buf[j] = v
	}
	return buf
}

type routeAccumulator struct {
	Method              string
	Path                string
	ScenarioRole        string // "" (main), "pre", or "post"
	Requests            int
	Failures            int
	ResponseTimesMS     []float64 // all requests
	PassResponseTimesMS []float64 // successful requests only
	FailResponseTimesMS []float64 // failed requests only
	ContentSizeTotal    int64
	SLA                 domexec.RouteSLA
}

type historyAccumulator struct {
	Timestamp         int
	UserCount         int
	Requests          int
	Failures          int
	ResponseTimes     []float64
	PassResponseTimes []float64
	FailResponseTimes []float64
}

type runAccumulator struct {
	mu          sync.Mutex
	startedAt   time.Time
	durationSec int
	rampUpSec   int
	workers     int
	routes      map[string]*routeAccumulator
	history     map[int]*historyAccumulator
	errors      []domexec.ErrorEvent
	// Snapshot caching — avoids re-sorting millions of values on every poll.
	cachedSnapshot   *domexec.RunSnapshot
	lastSnapshotTime time.Time
}

func newRunAccumulator(
	routes []domexec.RouteDefinition,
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
		key := injector.RouteKey(route)
		result.routes[key] = &routeAccumulator{
			Method: route.Method,
			Path:   route.Path,
			SLA:    route.SLA,
		}
	}

	return result
}

// marshalRequestHeaders converts http.Header to a flat JSON string for error logging.
// Only includes values set on the request (not auto-injected transport headers).
func marshalRequestHeaders(h http.Header) string {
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

func (a *runAccumulator) record(
	route domexec.RouteDefinition,
	responseTimeMS float64,
	success bool,
	statusCode int,
	contentLength int,
	activeUsers int,
	requestBody, actualURL, actualHeaders, responseBody, responseHeaders string,
) {
	elapsed := time.Since(a.startedAt).Seconds()
	// Round up to nearest 1s bucket
	ts := math.Floor(elapsed) + 1
	maxTS := float64(a.durationSec)
	if ts > maxTS {
		ts = maxTS
	}

	key := injector.RouteKey(route)

	// Parse the error URL outside the lock (url.Parse + json.Marshal are costly).
	var resolvedPath, queryStr string
	if !success {
		resolvedPath, queryStr = parseErrorEventURL(actualURL, route.Path)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	routeMetrics := a.routes[key]
	routeMetrics.Requests++
	n := routeMetrics.Requests
	routeMetrics.ResponseTimesMS = reservoirSample(routeMetrics.ResponseTimesMS, responseTimeMS, n, routeReservoirSize)
	routeMetrics.ContentSizeTotal += int64(contentLength)
	if !success {
		routeMetrics.Failures++
		routeMetrics.FailResponseTimesMS = reservoirSample(routeMetrics.FailResponseTimesMS, responseTimeMS, routeMetrics.Failures, routeReservoirSize)
		appendError(a, ts, route, statusCode, responseTimeMS, requestBody, resolvedPath, queryStr, actualHeaders, responseBody, responseHeaders)
	} else {
		passN := n - routeMetrics.Failures
		routeMetrics.PassResponseTimesMS = reservoirSample(routeMetrics.PassResponseTimesMS, responseTimeMS, passN, routeReservoirSize)
	}

	tsInt := int(ts)
	bucket, ok := a.history[tsInt]
	if !ok {
		bucket = &historyAccumulator{Timestamp: tsInt}
		a.history[tsInt] = bucket
	}
	bucket.Requests++
	bucket.ResponseTimes = reservoirSample(bucket.ResponseTimes, responseTimeMS, bucket.Requests, historyReservoirSize)
	if !success {
		bucket.Failures++
		bucket.FailResponseTimes = reservoirSample(bucket.FailResponseTimes, responseTimeMS, bucket.Failures, historyReservoirSize)
	} else {
		passN := bucket.Requests - bucket.Failures
		bucket.PassResponseTimes = reservoirSample(bucket.PassResponseTimes, responseTimeMS, passN, historyReservoirSize)
	}
	if activeUsers > bucket.UserCount {
		bucket.UserCount = activeUsers
	}
}

// appendError adds a failed request error to the accumulator, capping at maxStoredErrors
// to prevent unbounded memory growth at very high error rates.
const maxStoredErrors = 10_000

// parseErrorEventURL extracts the path and JSON-encoded query-param map from a
// resolved request URL. Callers run this BEFORE taking the accumulator lock so
// url.Parse + json.Marshal don't serialize all worker goroutines through a.mu.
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

// appendError adds a failed request error to the accumulator, capping at maxStoredErrors
// to prevent unbounded memory growth at very high error rates.
// resolvedPath/queryStr must be pre-computed by the caller (via parseErrorEventURL)
// outside the lock; this function only does the append and must be called under a.mu.
func appendError(a *runAccumulator, ts float64, route domexec.RouteDefinition, statusCode int, responseTimeMS float64, requestBody, resolvedPath, queryStr, actualHeaders, responseBody, responseHeaders string) {
	a.errors = append(a.errors, domexec.ErrorEvent{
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
	})
	if len(a.errors) > maxStoredErrors {
		a.errors = a.errors[len(a.errors)-maxStoredErrors:]
	}
}

func (a *runAccumulator) recordWithRole(
	route domexec.RouteDefinition,
	responseTimeMS float64,
	success bool,
	statusCode int,
	contentLength int,
	activeUsers int,
	role string,
	requestBody, actualURL, actualHeaders, responseBody, responseHeaders string,
) {
	elapsed := time.Since(a.startedAt).Seconds()
	ts := math.Floor(elapsed) + 1
	maxTS := float64(a.durationSec)
	if ts > maxTS {
		ts = maxTS
	}

	key := injector.RouteKeyWithRole(route, role)

	// Parse the error URL outside the lock (url.Parse + json.Marshal are costly).
	var resolvedPath, queryStr string
	if !success {
		resolvedPath, queryStr = parseErrorEventURL(actualURL, route.Path)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	routeMetrics := a.routes[key]
	if routeMetrics == nil {
		routeMetrics = &routeAccumulator{
			Method:       route.Method,
			Path:         route.Path,
			ScenarioRole: role,
			SLA:          route.SLA,
		}
		a.routes[key] = routeMetrics
	}

	routeMetrics.Requests++
	n := routeMetrics.Requests
	routeMetrics.ResponseTimesMS = reservoirSample(routeMetrics.ResponseTimesMS, responseTimeMS, n, routeReservoirSize)
	routeMetrics.ContentSizeTotal += int64(contentLength)
	if !success {
		routeMetrics.Failures++
		routeMetrics.FailResponseTimesMS = reservoirSample(routeMetrics.FailResponseTimesMS, responseTimeMS, routeMetrics.Failures, routeReservoirSize)
		appendError(a, ts, route, statusCode, responseTimeMS, requestBody, resolvedPath, queryStr, actualHeaders, responseBody, responseHeaders)
	} else {
		passN := n - routeMetrics.Failures
		routeMetrics.PassResponseTimesMS = reservoirSample(routeMetrics.PassResponseTimesMS, responseTimeMS, passN, routeReservoirSize)
	}

	tsInt := int(ts)
	bucket, ok := a.history[tsInt]
	if !ok {
		bucket = &historyAccumulator{Timestamp: tsInt}
		a.history[tsInt] = bucket
	}
	bucket.Requests++
	bucket.ResponseTimes = reservoirSample(bucket.ResponseTimes, responseTimeMS, bucket.Requests, historyReservoirSize)
	if !success {
		bucket.Failures++
		bucket.FailResponseTimes = reservoirSample(bucket.FailResponseTimes, responseTimeMS, bucket.Failures, historyReservoirSize)
	} else {
		passN := bucket.Requests - bucket.Failures
		bucket.PassResponseTimes = reservoirSample(bucket.PassResponseTimes, responseTimeMS, passN, historyReservoirSize)
	}
	if activeUsers > bucket.UserCount {
		bucket.UserCount = activeUsers
	}
}

func (a *runAccumulator) Snapshot() domexec.RunSnapshot {
	const snapshotCacheTTL = 2 * time.Second
	const recentErrorsMax = 100

	a.mu.Lock()
	if a.cachedSnapshot != nil && time.Since(a.lastSnapshotTime) < snapshotCacheTTL {
		snapshot := *a.cachedSnapshot
		a.mu.Unlock()
		return snapshot
	}

	elapsed := int(time.Since(a.startedAt).Seconds())

	// Copy all mutable slices under the lock; sorting happens outside.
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
		times := append([]float64(nil), b.ResponseTimes...)
		passTimes := append([]float64(nil), b.PassResponseTimes...)
		failTimes := append([]float64(nil), b.FailResponseTimes...)
		historyBuckets[ts] = &infraexec.HistoryBucketInput{
			UserCount:           b.UserCount,
			Requests:            b.Requests,
			Failures:            b.Failures,
			ResponseTimesMS:     times,
			PassResponseTimesMS: passTimes,
			FailResponseTimesMS: failTimes,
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

	// BuildSnapshot sorts the copied slices — runs outside the lock so record() isn't blocked.
	snapshot := infraexec.BuildSnapshot(elapsed, a.durationSec, routeInputs, historyBuckets)
	snapshot.RecentErrors = recentErrors

	a.mu.Lock()
	a.cachedSnapshot = &snapshot
	a.lastSnapshotTime = time.Now()
	a.mu.Unlock()

	return snapshot
}

func (a *runAccumulator) finalize() domexec.Result {
	a.mu.Lock()
	defer a.mu.Unlock()

	allTimes := make([]float64, 0)
	totalRequests := 0
	totalFailures := 0
	failed := false

	routes := make([]domexec.RouteResult, 0, len(a.routes))
	routeKeys := make([]string, 0, len(a.routes))
	for key := range a.routes {
		routeKeys = append(routeKeys, key)
	}
	slices.Sort(routeKeys)

	slaPassed := 0
	slaFailed := 0

	for _, key := range routeKeys {
		metrics := a.routes[key]
		totalRequests += metrics.Requests
		totalFailures += metrics.Failures
		allTimes = append(allTimes, metrics.ResponseTimesMS...)

		p99 := infraexec.Percentile(metrics.ResponseTimesMS, 99)

		routes = append(routes, domexec.RouteResult{
			Method:              metrics.Method,
			Path:                metrics.Path,
			ScenarioRole:        metrics.ScenarioRole,
			Requests:            metrics.Requests,
			Failures:            metrics.Failures,
			ResponseTimesMS:     metrics.ResponseTimesMS,
			PassResponseTimesMS: metrics.PassResponseTimesMS,
			FailResponseTimesMS: metrics.FailResponseTimesMS,
			ContentSizeBytes:    metrics.ContentSizeTotal,
			SLA:                 metrics.SLA,
		})

		// P99LatencyMS==0 means no latency SLA is set; skip the latency check (only failures matter).
		latencyOK := metrics.SLA.P99LatencyMS == 0 || p99 <= float64(metrics.SLA.P99LatencyMS)
		routeSLAPassed := metrics.Requests > 0 && metrics.Failures == 0 && latencyOK
		if routeSLAPassed {
			slaPassed++
		} else {
			slaFailed++
		}

		if !routeSLAPassed {
			failed = true
		}
	}

	totalBuckets := infraexec.MaxInt(a.durationSec, 1)
	history := make([]domexec.HistoryPoint, 0, totalBuckets)
	for i := 1; i <= totalBuckets; i++ {
		bucket, ok := a.history[i]
		if !ok {
			bucket = &historyAccumulator{Timestamp: i}
		}
		if bucket.UserCount == 0 {
			bucket.UserCount = ramp.UsersAtSecond(i, a.workers, a.rampUpSec)
		}

		history = append(history, domexec.HistoryPoint{
			Timestamp:           bucket.Timestamp,
			UserCount:           bucket.UserCount,
			Requests:            bucket.Requests,
			Failures:            bucket.Failures,
			ResponseTimesMS:     bucket.ResponseTimes,
			PassResponseTimesMS: bucket.PassResponseTimes,
			FailResponseTimesMS: bucket.FailResponseTimes,
		})
	}

	status := domanalytics.RunStatusCompleted
	if failed {
		status = domanalytics.RunStatusFailed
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

func (r *Runner) executeHTTPRun(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	durationSec := infraexec.MaxInt(plan.DurationSeconds, 1)
	rampUpSec := infraexec.MaxInt(plan.RampUpSeconds, 1)
	loadValue := infraexec.MaxInt(plan.LoadValue, 1)
	warmupDurationSec := infraexec.MaxInt(plan.WarmupDurationSec, 0)
	warmupRPS := plan.WarmupRPS
	warmupWorkers := plan.WarmupWorkers

	// Calculate warmup RPS: if not specified, use 2 or 10% of LoadValue
	if warmupDurationSec > 0 && warmupRPS <= 0 {
		warmupRPS = loadValue / 10
		if warmupRPS < 2 {
			warmupRPS = 2
		}
	}

	// Calculate warmup workers: if not specified, use 2 or 10% of LoadValue
	if warmupDurationSec > 0 && warmupWorkers <= 0 {
		warmupWorkers = loadValue / 10
		if warmupWorkers < 2 {
			warmupWorkers = 2
		}
	}

	// Context deadline is extended beyond the nominal test window to give in-flight requests
	// time to complete. Metrics are only recorded while time.Now() is before testEndTime.
	// Requests that started just before the end but complete after it are silently discarded.
	totalDurationSec := durationSec + warmupDurationSec
	maxRouteTimeoutSec := infraexec.CalculateMaxRouteTimeoutSec(plan)
	testEndTime := time.Now().Add(time.Duration(totalDurationSec) * time.Second)
	contextTimeoutSec := totalDurationSec + maxRouteTimeoutSec
	ctx, cancel := context.WithTimeout(ctx, time.Duration(contextTimeoutSec)*time.Second)
	defer cancel()
	defer r.progressRegistry.Deregister(plan.RunID)

	activeUsers := atomic.Int32{}

	// Size the connection pool based on expected concurrency.
	// Workers mode: pool = number of workers (each goroutine holds at most one connection).
	// RPS mode: pool proportional to RPS — at 1ms avg latency, 1000 RPS needs ~1000 connections.
	// The body-drain fix means connections are always returned to the pool after use.
	poolSize := plan.LoadValue
	if plan.LoadMode == "" || plan.LoadMode == "workers" {
		// Workers mode: one idle conn per worker is enough
		if poolSize < 10 {
			poolSize = 10
		}
	} else {
		// RPS mode: one idle conn per worker, since that is the real in-flight
		// ceiling. Sizing off LoadValue instead would starve the pool whenever
		// MaxConcurrency raises the worker count above the target RPS.
		poolSize = domexec.ResolveRPSWorkers(plan.LoadValue, plan.MaxConcurrency)
		if poolSize < 50 {
			poolSize = 50
		}
	}
	sharedTransport := &http.Transport{
		MaxIdleConns:        poolSize,
		MaxIdleConnsPerHost: poolSize,
		MaxConnsPerHost:     0, // unlimited — let pool manage reuse
		IdleConnTimeout:     90 * time.Second,
		DisableKeepAlives:   false,
	}
	defaultClient := &http.Client{Transport: sharedTransport}
	httpOneClient := &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        poolSize,
			MaxIdleConnsPerHost: poolSize,
			MaxConnsPerHost:     0,
			IdleConnTimeout:     90 * time.Second,
			DisableKeepAlives:   false,
			ForceAttemptHTTP2:   false,
		},
	}

	// Determine load mode (default to workers for backwards compatibility)
	loadMode := plan.LoadMode
	if loadMode == "" {
		loadMode = "workers"
	}

	// Track warmup phase end time
	warmupEndTime := time.Now().Add(time.Duration(warmupDurationSec) * time.Second)

	// Set up accumulator that tracks both warmup and main test metrics
	var accumulator *runAccumulator
	var numWorkers int
	var initialWorkers int // Workers to spawn during warmup
	if loadMode == "rps" {
		// For RPS mode, use loadValue (target RPS) for accumulator tracking
		// For warmup graph: total duration = warmup + main test
		accumulator = newRunAccumulator(plan.Routes, loadValue, rampUpSec, warmupDurationSec+durationSec)
		r.progressRegistry.Register(plan.RunID, accumulator)
		// Pool size is the in-flight ceiling: the limiter caps the rate from
		// above, but only workers/latency decides whether the target is
		// reachable at all. See domexec.ResolveRPSWorkers.
		numWorkers = domexec.ResolveRPSWorkers(loadValue, plan.MaxConcurrency)
		initialWorkers = numWorkers
	} else {
		// Workers mode: loadValue is the worker count
		numWorkers = loadValue
		// For warmup: start with fewer workers (warmupWorkers calculated above)
		initialWorkers = numWorkers
		if warmupDurationSec > 0 && warmupWorkers > 0 {
			initialWorkers = warmupWorkers
		}
		// For warmup graph: total duration = warmup + main test
		accumulator = newRunAccumulator(plan.Routes, numWorkers, rampUpSec, warmupDurationSec+durationSec)
		r.progressRegistry.Register(plan.RunID, accumulator)
	}

	// Set up rate limiter for RPS mode
	var limiter *rate.Limiter
	if loadMode == "rps" {
		// Calculate initial rate based on whether we have warmup
		var initialRate float64
		if warmupDurationSec > 0 {
			// With warmup: start at warmup RPS
			initialRate = float64(warmupRPS)
		} else if rampUpSec > 1 {
			// Without warmup, ramp-up: start at 1/rampUpSec of target
			initialRate = float64(loadValue) / float64(rampUpSec)
			if initialRate < 0.1 {
				initialRate = 0.1 // Minimum 0.1 RPS to avoid blocking
			}
		} else {
			// No ramp-up: start at full load
			initialRate = float64(loadValue)
		}
		// Use burst=1 to prevent spikes, ensuring steady RPS
		limiter = rate.NewLimiter(rate.Limit(initialRate), 1)

		// Spawn ramp-up goroutine to gradually increase rate
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()

			// If warmup is enabled, wait for warmup to finish then ramp from warmupRPS to loadValue
			if warmupDurationSec > 0 {
			warmupWait:
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						if time.Now().After(warmupEndTime) {
							break warmupWait
						}
					}
				}
				// Ramp from warmupRPS to loadValue over rampUpSec seconds
				for i := 1; i <= rampUpSec; i++ {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						// Linear ramp from warmupRPS to loadValue
						currentRate := float64(warmupRPS) + (float64(loadValue)-float64(warmupRPS))*float64(i)/float64(rampUpSec)
						limiter.SetLimit(rate.Limit(currentRate))
					}
				}
				// Ensure we hit the target rate exactly
				limiter.SetLimit(rate.Limit(loadValue))
			} else if rampUpSec > 1 {
				// No warmup: ramp from initial rate to loadValue
				for i := 1; i <= rampUpSec; i++ {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						// Linear ramp: increase rate linearly from initial to target
						currentRate := float64(loadValue) * float64(i) / float64(rampUpSec)
						limiter.SetLimit(rate.Limit(currentRate))
					}
				}
				// Ensure we hit the target rate exactly
				limiter.SetLimit(rate.Limit(loadValue))
			}
		}()
	}

	var workersGroup sync.WaitGroup
	var metricsLock sync.Mutex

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
		preHookVars, err = ExecuteGlobalHook(ctx, hookClient, *plan.GlobalPreHook, nil)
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
		// Also resolve in per-VU scenarios.
		for i, sc := range plan.Scenarios {
			plan.Scenarios[i].Routes = injector.ResolvePreHookPathParams(sc.Routes, preHookVars)
			plan.Scenarios[i].Routes = injector.ResolvePreHookBodyPayload(sc.Routes, preHookVars)
			plan.Scenarios[i].Routes = injector.ResolvePreHookHeaders(sc.Routes, preHookVars)
			plan.Scenarios[i].Routes = injector.ResolvePreHookQueryParams(sc.Routes, preHookVars)
		}
	}
	// ── End Global Pre-Hook ────────────────────────────────────────────

	// The chooser and scenario groupings must be built from plan.Routes /
	// plan.Scenarios only after pre-hook resolution above, so weighted route
	// selection and pre/post scenario dispatch see resolved values/strategy
	// envelopes rather than stale "from":"pre_hook" references.
	chooser := ramp.NewWeightedRouteChooser(plan.Routes)

	// Separate pre/post scenarios sorted by Order
	var preScenarios, postScenarios []domexec.Scenario
	for _, s := range plan.Scenarios {
		switch s.Role {
		case domexec.RolePre:
			preScenarios = append(preScenarios, s)
		case domexec.RolePost:
			postScenarios = append(postScenarios, s)
		}
	}
	slices.SortFunc(preScenarios, func(a, b domexec.Scenario) int { return cmp.Compare(a.Order, b.Order) })
	slices.SortFunc(postScenarios, func(a, b domexec.Scenario) int { return cmp.Compare(a.Order, b.Order) })

	// RPS autoscaling: numWorkers is the ceiling requested (target RPS or an
	// explicit MaxConcurrency). activeWorkers is the *live* in-flight ceiling: a
	// background controller lowers it when the load generator itself is under
	// memory/CPU pressure and raises it back toward numWorkers once pressure
	// clears. Workers with index >= activeWorkers park (see the gate in the loop)
	// rather than being torn down, so per-VU state survives a scale-down/up cycle.
	// In workers mode the gate is inert (activeWorkers stays pinned at numWorkers).
	var activeWorkers atomic.Int32
	activeWorkers.Store(int32(numWorkers))
	if loadMode == "rps" {
		sampler := r.pressureSampler
		if sampler == nil {
			sampler = autoscale.NewMemorySampler(autoscale.DetectMemoryLimit())
		}
		controller := autoscale.NewController(numWorkers)
		go autoscale.Run(ctx, controller, sampler, r.autoscaleInterval, func(w int) {
			activeWorkers.Store(int32(w))
		})
	}

	for workerIndex := 0; workerIndex < numWorkers; workerIndex++ {
		workersGroup.Add(1)
		go func(index int) {
			defer workersGroup.Done()

			// For workers mode, apply staggered start delay; for RPS mode, no delay
			if loadMode == "workers" {
				// If warmup is enabled: only spawn initialWorkers during warmup
				// Others wait until warmup ends, then start with staggered delays
				if warmupDurationSec > 0 && initialWorkers > 0 && index >= initialWorkers {
					// This worker is extra (beyond initialWorkers); wait for warmup to end
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Until(warmupEndTime)):
						// Warmup ended; now apply staggered delay for remaining ramp-up
					}
				} else if warmupDurationSec <= 0 || initialWorkers <= 0 {
					// No warmup: use standard staggered delay
					delay := ramp.WorkerStartDelay(index, numWorkers, rampUpSec)
					if delay > 0 {
						select {
						case <-ctx.Done():
							return
						case <-time.After(delay):
						}
					}
				}
				// Warmup mode with this worker in initialWorkers: start immediately
			}

			activeUsers.Add(1)
			defer activeUsers.Add(-1)

			// Each VU maintains its own variable scope (map) across all iterations.
			// Variables extracted in pre-scenarios persist across iterations until overwritten.
			// This enables stateful test flows like: create resource → extract ID → use in main → cleanup in post.
			vars := make(map[string]string)
			// Seed dataset variables: VU-N gets rows[N % len] so each VU works with a distinct row.
			if len(plan.DatasetRows) > 0 {
				row := plan.DatasetRows[index%len(plan.DatasetRows)]
				for k, v := range row {
					vars[k] = v
				}
			}
			iterationCount := 0

			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				// RPS autoscaling gate: a worker whose index is at or above the
				// live ceiling parks briefly and skips this iteration, so the
				// in-flight count follows activeWorkers without spawning or
				// killing goroutines. It never holds a limiter token while parked.
				if loadMode == "rps" && index >= int(activeWorkers.Load()) {
					select {
					case <-ctx.Done():
						return
					case <-time.After(workerParkPollInterval):
					}
					continue
				}

				// Warmup metrics are now recorded along with main test metrics

				// Run pre scenario routes: extract variables, track failures.
				// If any pre-route fails, the entire iteration is marked failed (preSuccess=false).
				// This failure cascades to the main request metric: if pre fails, main is marked failed even if main route succeeds.
				preSuccess := true
				for _, scenario := range preScenarios {
					targetURL := scenario.TargetURL
					if targetURL == "" {
						targetURL = plan.TargetURL
					}
					for _, preRoute := range scenario.Routes {
						preMS, preOK, preURL, preHeaders, preReqBody, preRespBody, preRespHeaders, preCode := executeSetupRouteWithMetrics(ctx, defaultClient, httpOneClient, targetURL, preRoute, vars)
						if !preOK {
							preSuccess = false
						}
						if time.Now().Before(testEndTime) {
							metricsLock.Lock()
							accumulator.recordWithRole(preRoute, preMS, preOK, preCode, 0, int(activeUsers.Load()), "pre", preReqBody, preURL, preHeaders, preRespBody, preRespHeaders)
							metricsLock.Unlock()
						}
					}
				}

				// For RPS mode, wait for rate limiter token
				if loadMode == "rps" {
					if err := limiter.Wait(ctx); err != nil {
						return
					}
				}

				route := chooser.Next()
				client := defaultClient
				if route.HTTPVersion != nil && *route.HTTPVersion == "1.1" {
					client = httpOneClient
				}

				res := executeRouteRequest(
					ctx,
					client,
					plan.TargetURL,
					route,
					vars,
					iterationCount,
				)
				if !res.recorded {
					continue
				}
				iterationCount++

				// Discard this iteration's results if it completed after the nominal test window.
				// The context deadline is extended so requests complete without status 0 errors,
				// but only iterations that finish within testEndTime contribute to metrics.
				withinWindow := time.Now().Before(testEndTime)

				// Run post scenario routes: apply injections, track failures
				postSuccess := true
				for _, scenario := range postScenarios {
					targetURL := scenario.TargetURL
					if targetURL == "" {
						targetURL = plan.TargetURL
					}
					for _, postRoute := range scenario.Routes {
						postMS, postOK, postURL, postHeaders, postReqBody, postRespBody, postRespHeaders, postCode := executeSetupRouteWithMetrics(ctx, defaultClient, httpOneClient, targetURL, postRoute, vars)
						if !postOK {
							postSuccess = false
						}
						if withinWindow {
							metricsLock.Lock()
							accumulator.recordWithRole(postRoute, postMS, postOK, postCode, 0, int(activeUsers.Load()), "post", postReqBody, postURL, postHeaders, postRespBody, postRespHeaders)
							metricsLock.Unlock()
						}
					}
				}

				if withinWindow {
					// Mark request as failed if any pre/post route failed, or if main route failed
					finalSuccess := res.success && preSuccess && postSuccess
					accumulator.record(
						route,
						res.responseTimeMS,
						finalSuccess,
						res.statusCode,
						res.contentLength,
						int(activeUsers.Load()),
						res.bodyStr,
						res.actualURL,
						res.actualHeaders,
						res.responseBody,
						res.responseHeaders,
					)
				}
			}
		}(workerIndex)
	}

	workersGroup.Wait()

	// ── Global Post-Hook (one-shot, after all VUs) ─────────────────────
	if plan.GlobalPostHook != nil {
		hookClient := &http.Client{Timeout: time.Duration(plan.GlobalPostHook.TimeoutSeconds) * time.Second}
		if hookClient.Timeout == 0 {
			hookClient.Timeout = 30 * time.Second
		}
		// Post-hook failure is non-fatal — log but don't abort. Run it on a
		// detached context (bounded by hookClient.Timeout) so cleanup still
		// happens when the run's own context was cancelled by a force-stop —
		// consistent with the WebSocket and composite runners.
		if _, err := ExecuteGlobalHook(context.Background(), hookClient, *plan.GlobalPostHook, preHookVars); err != nil {
			log.Printf("global post-hook warning: %v", err)
		}
	}
	// ── End Global Post-Hook ───────────────────────────────────────────

	return accumulator.finalize(), nil
}

// executeSetupRoute executes a single pre/post scenario route without recording metrics.
// It applies injections from vars, then runs extractors against the response, mutating vars.
// Returns true if the route succeeded, false otherwise.
func executeSetupRoute(ctx context.Context, defaultClient, httpOneClient *http.Client, targetURL string, route domexec.RouteDefinition, vars map[string]string) bool {
	_, success, _, _, _, _, _, _ := executeSetupRouteWithMetrics(ctx, defaultClient, httpOneClient, targetURL, route, vars)
	return success
}

func executeSetupRouteWithMetrics(
	ctx context.Context,
	defaultClient, httpOneClient *http.Client,
	targetURL string,
	route domexec.RouteDefinition,
	vars map[string]string,
) (responseTimeMS float64, success bool, actualURL, actualHeaders, requestBody, responseBody, responseHeaders string, statusCode int) {
	start := time.Now()
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)

	// Try to merge BodyTemplate into BodyPayload as a JSON object.
	// If it's not a JSON object (array, string, etc.), we'll send the raw template bytes.
	var rawTemplateBody []byte
	if len(route.BodyPayload) == 0 && route.BodyTemplate != "" {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(route.BodyTemplate), &parsed); err == nil {
			route.BodyPayload = parsed
		} else {
			rawTemplateBody = []byte(route.BodyTemplate)
		}
	}

	requestURL, err := injector.BuildRouteURL(targetURL, route, injector.NoRotateIdx)
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, "", "", "", "", "", 400
	}

	bodyBytes, bodyContentType, err := injector.BuildRequestBody(route)
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, requestURL, "", "", "", "", 400
	}
	// Fall back to raw template bytes for non-JSON-object body templates.
	if len(bodyBytes) == 0 && len(rawTemplateBody) > 0 {
		bodyBytes = rawTemplateBody
	}
	bodyStr := string(bodyBytes)

	// Decouple from parent deadline to prevent context deadline collision.
	// Use adaptive timeout based on route-specific timeout or remaining test duration.
	reqCtx := context.WithoutCancel(ctx)
	reqCtx, cancel := context.WithTimeout(reqCtx, infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS))
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, route.Method, requestURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, requestURL, "", bodyStr, "", "", 400
	}

	for key, value := range route.Headers {
		stableKey := route.Method + " " + route.Path + "|header|" + key
		req.Header.Set(key, injector.ResolveHeaderValue(value, stableKey, injector.NoRotateIdx))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", bodyContentTypeOrDefault(bodyContentType))
	}

	hdrs := marshalRequestHeaders(req.Header)

	client := defaultClient
	if route.HTTPVersion != nil && *route.HTTPVersion == "1.1" {
		client = httpOneClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, requestURL, hdrs, bodyStr, "", "", execstatus.NetworkStatusCode(err)
	}
	defer resp.Body.Close()

	ok := resp.StatusCode == route.SLA.ExpectedStatusCode
	code := resp.StatusCode
	respHdrs := marshalRequestHeaders(resp.Header)

	const maxRespBody = 4096
	respBody := ""
	if len(route.Extractors) > 0 {
		body, _ := io.ReadAll(resp.Body)
		extractVars(route, resp.StatusCode, resp.Header, body, vars)
		if !ok {
			if len(body) > maxRespBody {
				body = body[:maxRespBody]
			}
			respBody = string(body)
		}
	} else if !ok {
		lr := &io.LimitedReader{R: resp.Body, N: maxRespBody}
		body, _ := io.ReadAll(lr)
		respBody = string(body)
		io.Copy(io.Discard, resp.Body) //nolint:errcheck
	} else {
		io.Copy(io.Discard, resp.Body) //nolint:errcheck
	}

	elapsed := time.Since(start).Seconds() * 1000
	return elapsed, ok, requestURL, hdrs, bodyStr, respBody, respHdrs, code
}

// bodyContentTypeOrDefault returns the body's Content-Type, defaulting to
// application/json when the body carries no explicit type (bare JSON object or
// a raw template body).
func bodyContentTypeOrDefault(contentType string) string {
	if contentType == "" {
		return "application/json"
	}
	return contentType
}

// extractVars runs all route extractors against the response, writing non-empty results into vars.
// Extraction errors are silently skipped; configure extractors with valid rules at test creation time.
func extractVars(route domexec.RouteDefinition, statusCode int, header http.Header, body []byte, vars map[string]string) {
	for _, ext := range route.Extractors {
		seqExt := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
		val, err := seqExt.Extract(statusCode, header, body)
		if err != nil || val == "" {
			continue
		}
		vars[ext.VarName] = val
	}
}

func executeRouteRequest(
	ctx context.Context,
	client *http.Client,
	targetURL string,
	route domexec.RouteDefinition,
	vars map[string]string,
	iterationCount int,
) routeRequestResult {
	route = domexec.ResolveRouteTemplates(route, vars)
	route = domexec.ApplyInjections(route, vars)
	route = injector.ApplyBodyParams(route, iterationCount)

	// Try to parse BodyTemplate as JSON object; fall back to raw bytes for arrays/strings.
	var rawTemplateBody []byte
	if len(route.BodyPayload) == 0 && route.BodyTemplate != "" {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(route.BodyTemplate), &parsed); err == nil {
			route.BodyPayload = parsed
		} else {
			rawTemplateBody = []byte(route.BodyTemplate)
		}
	}

	startedAt := time.Now()

	requestURL, err := injector.BuildRouteURL(targetURL, route, injector.NoRotateIdx)
	if err != nil {
		return routeRequestResult{recorded: true, responseTimeMS: elapsedMilliseconds(startedAt), statusCode: 400}
	}

	bodyBytes, bodyContentType, err := injector.BuildRequestBody(route)
	if err != nil {
		return routeRequestResult{recorded: true, responseTimeMS: elapsedMilliseconds(startedAt), statusCode: 400, actualURL: requestURL}
	}
	if len(bodyBytes) == 0 && len(rawTemplateBody) > 0 {
		bodyBytes = rawTemplateBody
	}

	// Decouple from parent deadline to prevent context deadline collision.
	// Use adaptive timeout based on route-specific timeout or remaining test duration.
	reqCtx := context.WithoutCancel(ctx)
	reqCtx, cancel := context.WithTimeout(reqCtx, infraexec.CalculateRequestTimeout(ctx, route.TimeoutMS))
	defer cancel()

	req, err := http.NewRequestWithContext(
		reqCtx,
		route.Method,
		requestURL,
		bytes.NewReader(bodyBytes),
	)
	if err != nil {
		return routeRequestResult{recorded: true}
	}

	for key, value := range route.Headers {
		stableKey := route.Method + " " + route.Path + "|header|" + key
		req.Header.Set(key, injector.ResolveHeaderValue(value, stableKey, injector.NoRotateIdx))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", bodyContentTypeOrDefault(bodyContentType))
	}

	startedAt = time.Now()
	response, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return routeRequestResult{}
		}
		// Failure path: marshal request headers and body only now (not on the hot
		// success path where they would be discarded).
		return routeRequestResult{
			recorded:       true,
			responseTimeMS: elapsedMilliseconds(startedAt),
			success:        false,
			statusCode:     execstatus.NetworkStatusCode(err),
			bodyStr:        renderBodyStr(route, rawTemplateBody),
			actualURL:      requestURL,
			actualHeaders:  marshalRequestHeaders(req.Header),
		}
	}
	defer response.Body.Close()

	contentLength := int(response.ContentLength)
	needsBody := len(route.Extractors) > 0 || len(route.Validators) > 0
	if needsBody {
		body, _ := io.ReadAll(response.Body)
		if contentLength < 0 {
			contentLength = len(body)
		}
		if len(route.Extractors) > 0 {
			extractVars(route, response.StatusCode, response.Header, body, vars)
		}
		responseTimeMS := elapsedMilliseconds(startedAt)
		statusOK := response.StatusCode == route.SLA.ExpectedStatusCode
		validatorOK := infraexec.ValidateResponse(route, body)
		success := statusOK && validatorOK
		capturedRespBody := ""
		capturedRespHeaders := ""
		errBodyStr := ""
		errActualHeaders := ""
		if !success {
			capturedRespBody = string(body)
			capturedRespHeaders = marshalRequestHeaders(response.Header)
			errBodyStr = renderBodyStr(route, rawTemplateBody)
			errActualHeaders = marshalRequestHeaders(req.Header)
		}
		return routeRequestResult{
			recorded:        true,
			responseTimeMS:  responseTimeMS,
			success:         success,
			statusCode:      response.StatusCode,
			contentLength:   contentLength,
			bodyStr:         errBodyStr,
			responseBody:    capturedRespBody,
			responseHeaders: capturedRespHeaders,
			actualURL:       requestURL,
			actualHeaders:   errActualHeaders,
		}
	}

	statusOK := response.StatusCode == route.SLA.ExpectedStatusCode
	responseTimeMS := elapsedMilliseconds(startedAt)

	// For failed requests, capture the response body (capped at 4KB) to surface the
	// server's error message in the Failed Requests Log.
	var capturedResponseBody string
	var capturedResponseHeaders string
	errBodyStr := ""
	errActualHeaders := ""
	if !statusOK {
		const maxResponseBodyBytes = 4096
		limitedReader := io.LimitedReader{R: response.Body, N: maxResponseBodyBytes}
		bodyBytes, _ := io.ReadAll(&limitedReader)
		if contentLength < 0 {
			contentLength = len(bodyBytes)
		}
		capturedResponseBody = string(bodyBytes)
		capturedResponseHeaders = marshalRequestHeaders(response.Header)
		errBodyStr = renderBodyStr(route, rawTemplateBody)
		errActualHeaders = marshalRequestHeaders(req.Header)
		// Drain any remaining body so the connection can be reused.
		io.Copy(io.Discard, response.Body) //nolint:errcheck
	} else {
		// Always drain body so the transport can reuse the TCP connection (keep-alive).
		n, _ := io.Copy(io.Discard, response.Body)
		if contentLength < 0 {
			contentLength = int(n)
		}
	}

	return routeRequestResult{
		recorded:        true,
		responseTimeMS:  responseTimeMS,
		success:         statusOK,
		statusCode:      response.StatusCode,
		contentLength:   contentLength,
		bodyStr:         errBodyStr,
		responseBody:    capturedResponseBody,
		responseHeaders: capturedResponseHeaders,
		actualURL:       requestURL,
		actualHeaders:   errActualHeaders,
	}
}

// renderBodyStr produces the request-body string used only for failed-request
// error logging. It is intentionally called on the failure path only — on the
// hot success path the marshaled body would be discarded.
func renderBodyStr(route domexec.RouteDefinition, rawTemplateBody []byte) string {
	if len(route.BodyPayload) > 0 {
		if b, err := json.Marshal(route.BodyPayload); err == nil {
			return string(b)
		}
	} else if len(rawTemplateBody) > 0 {
		return string(rawTemplateBody)
	}
	return ""
}

func elapsedMilliseconds(startedAt time.Time) float64 {
	return float64(time.Since(startedAt).Microseconds()) / 1000.0
}

// ExecuteGlobalHook runs all routes in a GlobalHook once, serially.
// It extracts variables from responses using the route's extractors and returns
// a PreHookResult (map[string]any). Scalar extractor values are stored as strings;
// JSONPath results that are arrays are stored as []any for path-params round-robin.
//
// preHookVars, when non-nil, seeds the per-hook vars map — used by global
// post-hooks that need to reference variables extracted by the global pre-hook
// (e.g. for cleanup requests).
func ExecuteGlobalHook(ctx context.Context, client *http.Client, hook domexec.GlobalHook, preHookVars domexec.PreHookResult) (domexec.PreHookResult, error) {
	result := domexec.PreHookResult{}
	vars := make(map[string]string) // used for {{var}} template resolution between hook routes

	// Seed with pre-hook variables so post-hooks can reference pre-hook values.
	// Hook routes run serially in this single goroutine, so a local counter set
	// is sufficient (and keeps this hook's round-robin independent of the run).
	injector.InjectPreHookVars(vars, preHookVars, injector.NewPreHookCounters())

	// Resolve from: pre_hook references in hook routes (path_params, body_payload,
	// headers, query_params) into values/strategy envelopes. This is the same
	// resolution applied to main routes and scenarios in executeHTTPRun.
	if len(preHookVars) > 0 {
		hook.Routes = injector.ResolvePreHookPathParams(hook.Routes, preHookVars)
		hook.Routes = injector.ResolvePreHookBodyPayload(hook.Routes, preHookVars)
		hook.Routes = injector.ResolvePreHookHeaders(hook.Routes, preHookVars)
		hook.Routes = injector.ResolvePreHookQueryParams(hook.Routes, preHookVars)
	}

	for _, route := range hook.Routes {
		route = domexec.ResolveRouteTemplates(route, vars)
		route = domexec.ApplyInjections(route, vars)

		targetURL := hook.TargetURL
		requestURL, err := injector.BuildRouteURL(targetURL, route, injector.NoRotateIdx)
		if err != nil {
			return result, fmt.Errorf("global hook route %s %s: %w", route.Method, route.Path, err)
		}

		var rawTemplateBody []byte
		if len(route.BodyPayload) == 0 && route.BodyTemplate != "" {
			var parsed map[string]any
			if jsonErr := json.Unmarshal([]byte(route.BodyTemplate), &parsed); jsonErr == nil {
				route.BodyPayload = parsed
			} else {
				rawTemplateBody = []byte(route.BodyTemplate)
			}
		}

		bodyBytes, contentType, err := injector.BuildRequestBody(route)
		if err != nil {
			return result, fmt.Errorf("global hook route %s %s: %w", route.Method, route.Path, err)
		}
		if len(bodyBytes) == 0 && len(rawTemplateBody) > 0 {
			bodyBytes = rawTemplateBody
		}

		req, err := http.NewRequestWithContext(ctx, route.Method, requestURL, bytes.NewReader(bodyBytes))
		if err != nil {
			return result, fmt.Errorf("global hook route %s %s: %w", route.Method, route.Path, err)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		} else if len(bodyBytes) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range route.Headers {
			// Resolve the {"values":[...],"strategy":...} envelope (produced by
			// ResolvePreHookHeaders or a frontend multi-value header) the same way
			// the main runner does, then substitute {{var}} placeholders from
			// prior hook routes. Using fmt.Sprint(v) directly would stringify an
			// envelope map into "map[strategy:... values:...]" garbage.
			stableKey := route.Method + " " + route.Path + "|header|" + k
			resolved := domexec.ResolveTemplates(injector.ResolveHeaderValue(v, stableKey, injector.NoRotateIdx), vars)
			req.Header.Set(k, resolved)
		}

		resp, err := client.Do(req)
		if err != nil {
			return result, fmt.Errorf("global hook route %s %s: %w", route.Method, route.Path, err)
		}

		bodyBytes, _ = io.ReadAll(&io.LimitedReader{R: resp.Body, N: 1 << 20}) // 1 MB max
		resp.Body.Close()

		// Run extractors against the response.
		for _, ext := range route.Extractors {
			val := extractHookVar(ext, resp.StatusCode, resp.Header, bodyBytes)
			if val != nil {
				result[ext.VarName] = val
				// Also store as string for {{var}} template resolution.
				switch v := val.(type) {
				case string:
					vars[ext.VarName] = v
				case float64:
					vars[ext.VarName] = fmt.Sprintf("%v", v)
				case bool:
					vars[ext.VarName] = fmt.Sprintf("%v", v)
				case []interface{}:
					if len(v) > 0 {
						if s, ok := v[0].(string); ok {
							vars[ext.VarName] = s
						} else {
							vars[ext.VarName] = fmt.Sprintf("%v", v[0])
						}
					}
				default:
					vars[ext.VarName] = fmt.Sprintf("%v", v)
				}
			}
		}

		// Check expected status code.
		if route.SLA.ExpectedStatusCode > 0 && resp.StatusCode != route.SLA.ExpectedStatusCode {
			return result, fmt.Errorf("global hook route %s %s: expected %d, got %d", route.Method, route.Path, route.SLA.ExpectedStatusCode, resp.StatusCode)
		}
	}

	return result, nil
}

// extractHookVar runs a single extractor against a global hook response.
// Unlike extractVars (which stringifies everything), this preserves JSONPath arrays
// as []interface{} so they can be used for round-robin path_params.
func extractHookVar(ext domexec.Extractor, statusCode int, headers http.Header, body []byte) any {
	switch ext.Source {
	case domexec.ExtractorSourceStatus:
		return statusCode
	case domexec.ExtractorSourceHeader:
		return headers.Get(ext.Rule)
	case domexec.ExtractorSourceBody:
		// Use the sequence package's JSONPath extraction (falls back to regex).
		seqExt := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
		// For JSONPath sources the ValidateRule call is optional — body extraction
		// tries JSONPath first (no compiled regex needed), then falls back to regex.
		_ = seqExt.ValidateRule() // best-effort; non-regex rules are fine
		val, err := seqExt.Extract(statusCode, headers, body)
		if err == nil && val != "" {
			// stringify() in the sequence package JSON-encodes slices/arrays.
			// Detect a JSON array string and parse it back into []interface{}
			// so ResolvePreHookPathParams can iterate individual elements.
			if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
				var arr []interface{}
				if json.Unmarshal([]byte(val), &arr) == nil {
					return arr
				}
			}
			return val
		}
		return nil
	}
	return nil
}
