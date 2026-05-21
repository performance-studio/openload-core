package http

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"
)

// routeRequestResult bundles the outcome of a single route execution.
// Replaces the 8-value return tuple from executeRouteRequest.
type routeRequestResult struct {
	recorded       bool
	responseTimeMS float64
	success        bool
	statusCode     int
	contentLength  int
	bodyStr         string
	responseBody    string // server response body, captured for failed requests
	responseHeaders string // server response headers, captured for failed requests
	actualURL       string
	actualHeaders   string
}

// Runner implements domain/execution.Runner for HTTP load tests.
type Runner struct {
	progressRegistry *infraexec.ProgressRegistry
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
		key := routeKey(route)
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

// networkStatusCode maps a transport-level error to a synthetic HTTP status code.
// Used when client.Do returns an error with no HTTP response (no status from server).
func networkStatusCode(err error) int {
	if err == nil {
		return 0
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "timeout") || strings.Contains(msg, "i/o timeout") || strings.Contains(msg, "deadline exceeded") {
		return 504 // Gateway Timeout
	}
	if strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") || strings.Contains(msg, "dial") {
		return 502 // Bad Gateway — could not reach upstream
	}
	return 502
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

	key := routeKey(route)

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
		appendError(a, ts, route, statusCode, responseTimeMS, requestBody, actualURL, actualHeaders, responseBody, responseHeaders)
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

func appendError(a *runAccumulator, ts float64, route domexec.RouteDefinition, statusCode int, responseTimeMS float64, requestBody, actualURL, actualHeaders, responseBody, responseHeaders string) {
	// Parse actual path and query params from the resolved URL (post-injection).
	// Query params are serialized as JSON so the frontend can syntax-highlight them.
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

	key := routeKeyWithRole(route, role)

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
		appendError(a, ts, route, statusCode, responseTimeMS, requestBody, actualURL, actualHeaders, responseBody, responseHeaders)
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
			bucket.UserCount = usersAtSecond(i, a.workers, a.rampUpSec)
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

	chooser := newWeightedRouteChooser(plan.Routes)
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
		// RPS mode: estimate based on target RPS; cap at 2000 to avoid fd exhaustion
		if poolSize < 50 {
			poolSize = 50
		}
		if poolSize > 2000 {
			poolSize = 2000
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
		// Spawn enough workers to sustain RPS (cap at 100)
		numWorkers = loadValue
		if numWorkers > 100 {
			numWorkers = 100
		}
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
					delay := workerStartDelay(index, numWorkers, rampUpSec)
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

	requestURL, err := buildRouteURL(targetURL, route)
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, "", "", "", "", "", 400
	}

	bodyBytes, err := buildRequestBody(route)
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, requestURL, "", "", "", "", 400
	}
	// Fall back to raw template bytes for non-JSON-object body templates.
	if len(bodyBytes) == 0 && len(rawTemplateBody) > 0 {
		bodyBytes = rawTemplateBody
	}
	bodyStr := ""
	if len(route.BodyPayload) > 0 {
		if b, err := json.Marshal(route.BodyPayload); err == nil {
			bodyStr = string(b)
		}
	} else if len(rawTemplateBody) > 0 {
		bodyStr = string(rawTemplateBody)
	}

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
		req.Header.Set(key, resolveHeaderValue(value, stableKey))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	hdrs := marshalRequestHeaders(req.Header)

	client := defaultClient
	if route.HTTPVersion != nil && *route.HTTPVersion == "1.1" {
		client = httpOneClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return time.Since(start).Seconds() * 1000, false, requestURL, hdrs, bodyStr, "", "", networkStatusCode(err)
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
	route = applyBodyParams(route, iterationCount)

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

	requestURL, err := buildRouteURL(targetURL, route)
	if err != nil {
		return routeRequestResult{recorded: true, responseTimeMS: elapsedMilliseconds(startedAt), statusCode: 400}
	}

	bodyBytes, err := buildRequestBody(route)
	if err != nil {
		return routeRequestResult{recorded: true, responseTimeMS: elapsedMilliseconds(startedAt), statusCode: 400, actualURL: requestURL}
	}
	if len(bodyBytes) == 0 && len(rawTemplateBody) > 0 {
		bodyBytes = rawTemplateBody
	}

	// Capture the rendered body string for error logging
	bodyStr := ""
	if len(route.BodyPayload) > 0 {
		if b, err := json.Marshal(route.BodyPayload); err == nil {
			bodyStr = string(b)
		}
	} else if len(rawTemplateBody) > 0 {
		bodyStr = string(rawTemplateBody)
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
		req.Header.Set(key, resolveHeaderValue(value, stableKey))
	}
	if len(bodyBytes) > 0 && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	// Capture actual request data after all headers are set (post-injection + auto-added).
	actualHeaders := marshalRequestHeaders(req.Header)

	startedAt = time.Now()
	response, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return routeRequestResult{}
		}
		return routeRequestResult{
			recorded:       true,
			responseTimeMS: elapsedMilliseconds(startedAt),
			success:        false,
			statusCode:     networkStatusCode(err),
			bodyStr:        bodyStr,
			actualURL:      requestURL,
			actualHeaders:  actualHeaders,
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
		if !success {
			capturedRespBody = string(body)
			capturedRespHeaders = marshalRequestHeaders(response.Header)
		}
		return routeRequestResult{
			recorded:        true,
			responseTimeMS:  responseTimeMS,
			success:         success,
			statusCode:      response.StatusCode,
			contentLength:   contentLength,
			bodyStr:         bodyStr,
			responseBody:    capturedRespBody,
			responseHeaders: capturedRespHeaders,
			actualURL:       requestURL,
			actualHeaders:   actualHeaders,
		}
	}

	statusOK := response.StatusCode == route.SLA.ExpectedStatusCode
	responseTimeMS := elapsedMilliseconds(startedAt)

	// For failed requests, capture the response body (capped at 4KB) to surface the
	// server's error message in the Failed Requests Log.
	var capturedResponseBody string
	var capturedResponseHeaders string
	if !statusOK {
		const maxResponseBodyBytes = 4096
		limitedReader := io.LimitedReader{R: response.Body, N: maxResponseBodyBytes}
		bodyBytes, _ := io.ReadAll(&limitedReader)
		if contentLength < 0 {
			contentLength = len(bodyBytes)
		}
		capturedResponseBody = string(bodyBytes)
		capturedResponseHeaders = marshalRequestHeaders(response.Header)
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
		bodyStr:         bodyStr,
		responseBody:    capturedResponseBody,
		responseHeaders: capturedResponseHeaders,
		actualURL:       requestURL,
		actualHeaders:   actualHeaders,
	}
}

func elapsedMilliseconds(startedAt time.Time) float64 {
	return float64(time.Since(startedAt).Microseconds()) / 1000.0
}

func buildRouteURL(targetURL string, route domexec.RouteDefinition) (string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil {
		return "", err
	}

	// Substitute path parameters: keys are like "{id}" or "id", values replace {key} in path.
	resolvedPath := route.Path
	for key, val := range route.PathParams {
		placeholder := key
		// Support both "{id}" and bare "id" as the map key.
		if !strings.HasPrefix(placeholder, "{") {
			placeholder = "{" + placeholder + "}"
		}
		stableKey := route.Method + " " + route.Path + "|path|" + key
		resolvedPath = strings.ReplaceAll(resolvedPath, placeholder, resolveParamValue(val, stableKey))
	}

	parsedURL.Path = strings.TrimRight(parsedURL.Path, "/") + resolvedPath
	if route.Scheme != nil && strings.TrimSpace(*route.Scheme) != "" {
		parsedURL.Scheme = strings.TrimSpace(*route.Scheme)
	}

	queryValues := parsedURL.Query()
	for key, value := range route.QueryParams {
		stableKey := route.Method + " " + route.Path + "|query|" + key
		queryValues.Set(key, resolveParamValue(value, stableKey))
	}
	parsedURL.RawQuery = queryValues.Encode()
	return parsedURL.String(), nil
}

// isAllDigits returns true if s is a non-empty sequence of ASCII digits (0-9),
// optionally prefixed with a single '-' for negative integers.
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	start := 0
	if s[0] == '-' {
		start = 1
		if len(s) == 1 {
			return false
		}
	}
	for i := start; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// jsonEncodeValue auto-resolves a raw string value to its JSON representation:
// - All-digit values (integers) → substituted as-is (JSON number, no quotes)
// - "true", "false", "null" → substituted as-is (JSON literals)
// - Everything else → JSON-encoded as a string (quoted + escaped)
func jsonEncodeValue(raw string) string {
	if isAllDigits(raw) {
		return raw
	}
	if raw == "true" || raw == "false" || raw == "null" {
		return raw
	}
	b, _ := json.Marshal(raw)
	return string(b)
}

// applyBodyParams substitutes $varname placeholders in BodyTemplate and parses the result into BodyPayload.
// Each param's value is selected round-robin using iterationCount % len(values).
// Uses json.Decoder with UseNumber to preserve integer representation through unmarshal/marshal
// (prevents float64 round-trip from corrupting e.g. large integer IDs).
func applyBodyParams(route domexec.RouteDefinition, iterationCount int) domexec.RouteDefinition {
	if len(route.BodyParams) == 0 || route.BodyTemplate == "" {
		return route
	}

	pairs := make([]string, 0, len(route.BodyParams)*2)
	for _, param := range route.BodyParams {
		if len(param.Values) == 0 {
			continue
		}
		value := param.Values[iterationCount%len(param.Values)]
		pairs = append(pairs, "$"+param.Name, jsonEncodeValue(value))
	}

	body := strings.NewReplacer(pairs...).Replace(route.BodyTemplate)
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var parsed map[string]any
	if err := dec.Decode(&parsed); err == nil {
		route.BodyPayload = parsed
	}
	return route
}

func buildRequestBody(route domexec.RouteDefinition) ([]byte, error) {
	if len(route.BodyPayload) == 0 {
		return nil, nil
	}

	return json.Marshal(route.BodyPayload)
}

type weightedRouteChooser struct {
	routes      []domexec.RouteDefinition
	totalWeight int
}

func newWeightedRouteChooser(routes []domexec.RouteDefinition) weightedRouteChooser {
	totalWeight := 0
	for _, route := range routes {
		totalWeight += infraexec.MaxInt(route.Weight, 1)
	}

	return weightedRouteChooser{routes: routes, totalWeight: totalWeight}
}

func (c weightedRouteChooser) Next() domexec.RouteDefinition {
	if len(c.routes) == 1 {
		return c.routes[0]
	}

	pick := rand.Intn(infraexec.MaxInt(c.totalWeight, 1))
	running := 0
	for _, route := range c.routes {
		running += infraexec.MaxInt(route.Weight, 1)
		if pick < running {
			return route
		}
	}

	panic("unreachable: pick is always < totalWeight")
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

// autoDetectType parses a string value and returns the most specific Go type:
// boolean → bool, integer → int64, float → float64, otherwise the original string.
func autoDetectType(s string) any {
	t := strings.TrimSpace(s)
	// Boolean
	switch strings.ToLower(t) {
	case "true":
		return true
	case "false":
		return false
	}
	// Integer (no decimal point, no exponent-only notation)
	if !strings.ContainsAny(t, ".eE") {
		if n, err := strconv.ParseInt(t, 10, 64); err == nil {
			return n
		}
	}
	// Float
	if f, err := strconv.ParseFloat(t, 64); err == nil {
		return f
	}
	return s
}

// resolveParamValue extracts a typed value from a param.
// The frontend sends either a plain string or a structured map:
//
//	{"values": ["1","2","3"], "strategy": "round-robin"}
//
// stableKey must uniquely identify the param across requests (e.g. "GET /pet/{id}|path|{id}")
// so that the round-robin counter persists correctly across goroutine invocations.
// The returned string is used for URL substitution; type detection happens at JSON body level.
var roundRobinCounters sync.Map // stableKey → *atomic.Int64

func resolveParamValue(val any, stableKey string) string {
	m, ok := val.(map[string]any)
	if !ok {
		// Plain value — auto-detect type then convert to string for URL use
		raw := fmt.Sprint(autoDetectType(fmt.Sprint(val)))
		return domexec.ResolveTemplates(raw, nil)
	}

	rawValues, hasValues := m["values"]
	if !hasValues {
		return fmt.Sprint(val)
	}

	var values []string
	switch v := rawValues.(type) {
	case []any:
		for _, item := range v {
			values = append(values, fmt.Sprint(item))
		}
	case []string:
		values = v
	}
	if len(values) == 0 {
		return ""
	}
	if len(values) == 1 {
		return domexec.ResolveTemplates(values[0], nil)
	}

	strategy, _ := m["strategy"].(string)
	selected := values[0]
	switch strategy {
	case "random":
		selected = values[rand.Intn(len(values))]
	case "round-robin":
		actual, _ := roundRobinCounters.LoadOrStore(stableKey, new(atomic.Int64))
		counter := actual.(*atomic.Int64)
		idx := int(counter.Add(1)-1) % len(values)
		selected = values[idx]
	}

	return domexec.ResolveTemplates(selected, nil)
}

func resolveHeaderValue(val any, stableKey string) string {
	m, ok := val.(map[string]any)
	if !ok {
		return domexec.ResolveTemplates(fmt.Sprint(val), nil)
	}

	rawValues, hasValues := m["values"]
	if !hasValues {
		return domexec.ResolveTemplates(fmt.Sprint(val), nil)
	}

	var values []string
	switch v := rawValues.(type) {
	case []any:
		for _, item := range v {
			values = append(values, fmt.Sprint(item))
		}
	case []string:
		values = v
	}
	if len(values) == 0 {
		return ""
	}
	if len(values) == 1 {
		return domexec.ResolveTemplates(values[0], nil)
	}

	strategy, _ := m["strategy"].(string)
	selected := values[0]
	switch strategy {
	case "random":
		selected = values[rand.Intn(len(values))]
	case "round-robin":
		actual, _ := roundRobinCounters.LoadOrStore(stableKey, new(atomic.Int64))
		counter := actual.(*atomic.Int64)
		idx := int(counter.Add(1)-1) % len(values)
		selected = values[idx]
	}

	return domexec.ResolveTemplates(selected, nil)
}

func routeKey(route domexec.RouteDefinition) string {
	return fmt.Sprintf("%s %s", route.Method, route.Path)
}

func routeKeyWithRole(route domexec.RouteDefinition, role string) string {
	if role == "" {
		return routeKey(route)
	}
	return fmt.Sprintf("%s %s [%s]", route.Method, route.Path, role)
}
