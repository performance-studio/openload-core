// Package composite implements a Runner that orchestrates multiple sub-runs
// (of different protocols) with staggered start delays and shared global hooks.
package composite

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
	httprunner "openload-backend/internal/infrastructure/execution/http"
)

// Runner orchestrates multiple protocol-specific sub-runs as a single composite
// load test. It executes global pre/post hooks once for the entire run, then
// dispatches each sub-run to the appropriate protocol runner via the registry.
type Runner struct {
	registry         *infraexec.Registry
	progressRegistry *infraexec.ProgressRegistry
}

// New creates a composite Runner backed by the given runner registry.
func New(registry *infraexec.Registry, progressRegistry ...*infraexec.ProgressRegistry) *Runner {
	var sharedProgressRegistry *infraexec.ProgressRegistry
	if len(progressRegistry) > 0 {
		sharedProgressRegistry = progressRegistry[0]
	}
	return &Runner{registry: registry, progressRegistry: sharedProgressRegistry}
}

// subRunResult bundles the outcome of a single sub-run execution.
type subRunResult struct {
	Name   string
	Result domexec.Result
	Err    error
}

type progressSubRun struct {
	name  string
	runID string
}

type namedSnapshot struct {
	name     string
	snapshot domexec.RunSnapshot
}

type compositeProgressProvider struct {
	progressRegistry *infraexec.ProgressRegistry
	startedAt        time.Time
	durationSec      int
	subRuns          []progressSubRun
	state            *compositeProgressState
}

type compositeProgressState struct {
	mu        sync.Mutex
	completed map[string]domexec.RunSnapshot
}

func newCompositeProgressState() *compositeProgressState {
	return &compositeProgressState{completed: make(map[string]domexec.RunSnapshot)}
}

func (s *compositeProgressState) store(runID string, snapshot domexec.RunSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.completed[runID] = snapshot
}

func (s *compositeProgressState) get(runID string) (domexec.RunSnapshot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot, ok := s.completed[runID]
	return snapshot, ok
}

func (p *compositeProgressProvider) Snapshot() domexec.RunSnapshot {
	mergedSnapshots := make([]namedSnapshot, 0, len(p.subRuns))
	var subRunSnapshots []domexec.SubRunSnapshot
	elapsedSec := int(time.Since(p.startedAt).Seconds())
	activeRunIDs := make(map[string]struct{}, len(p.subRuns))
	for _, subRun := range p.subRuns {
		snapshot, ok := p.progressRegistry.GetSnapshot(subRun.runID)
		if !ok {
			continue
		}
		activeRunIDs[subRun.runID] = struct{}{}
		if snapshot.ElapsedSec > elapsedSec {
			elapsedSec = snapshot.ElapsedSec
		}
		mergedSnapshots = append(mergedSnapshots, namedSnapshot{name: subRun.name, snapshot: snapshot})
		subRunSnapshots = append(subRunSnapshots, domexec.SubRunSnapshot{
			Name:          subRun.name,
			ElapsedSec:    snapshot.ElapsedSec,
			DurationSec:   snapshot.DurationSec,
			TotalRequests: snapshot.TotalRequests,
			TotalFailures: snapshot.TotalFailures,
			History:       snapshot.History,
			Routes:        snapshot.Routes,
			RecentErrors:  snapshot.RecentErrors,
		})
	}
	for _, subRun := range p.subRuns {
		if _, ok := activeRunIDs[subRun.runID]; ok {
			continue
		}
		if p.state == nil {
			continue
		}
		snapshot, ok := p.state.get(subRun.runID)
		if !ok {
			continue
		}
		if snapshot.ElapsedSec > elapsedSec {
			elapsedSec = snapshot.ElapsedSec
		}
		mergedSnapshots = append(mergedSnapshots, namedSnapshot{name: subRun.name, snapshot: snapshot})
		subRunSnapshots = append(subRunSnapshots, domexec.SubRunSnapshot{
			Name:          subRun.name,
			ElapsedSec:    snapshot.ElapsedSec,
			DurationSec:   snapshot.DurationSec,
			TotalRequests: snapshot.TotalRequests,
			TotalFailures: snapshot.TotalFailures,
			History:       snapshot.History,
			Routes:        snapshot.Routes,
			RecentErrors:  snapshot.RecentErrors,
		})
	}
	result := mergeProgressSnapshots(elapsedSec, p.durationSec, mergedSnapshots)
	result.SubRunSnapshots = subRunSnapshots
	return result
}

// Execute runs the composite plan: global pre-hook → sub-runs (staggered) → global post-hook.
func (r *Runner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	if plan.Kind != domexec.KindComposite {
		return domexec.Result{}, fmt.Errorf("composite runner: unsupported kind %q", plan.Kind)
	}
	if len(plan.SubRuns) == 0 {
		return domexec.Result{}, fmt.Errorf("composite runner: no sub-runs defined")
	}

	// ── Global Pre-Hook ────────────────────────────────────────────────
	//
	// Seeded from the plan, NOT from an empty map. A distributed shard arrives
	// with GlobalPreHook stripped and PreHookVars already filled in by the
	// master, which ran the hook once for the whole run. Starting empty here
	// discarded them, so every `from: pre_hook` reference in the shard — the
	// chat ids used by history, the writers, markAsRead and every typing
	// sub-run — resolved to nothing. The HTTP runner already had this guard;
	// the composite one did not.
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
	}
	plan.PreHookVars = preHookVars
	// ── End Global Pre-Hook ────────────────────────────────────────────

	subRunProgress := make([]progressSubRun, len(plan.SubRuns))
	progressState := newCompositeProgressState()
	for i, subRun := range plan.SubRuns {
		subRunProgress[i] = progressSubRun{
			name:  subRun.Name,
			runID: compositeSubRunRunID(plan.RunID, i),
		}
	}

	if r.progressRegistry != nil && plan.RunID != "" {
		r.progressRegistry.Register(plan.RunID, &compositeProgressProvider{
			progressRegistry: r.progressRegistry,
			startedAt:        time.Now(),
			durationSec:      compositeDurationSec(plan),
			subRuns:          subRunProgress,
			state:            progressState,
		})
		defer r.progressRegistry.Deregister(plan.RunID)
	}

	// Resolve pre-hook params (path, body, headers, query) in each sub-run's routes before dispatch.
	for i := range plan.SubRuns {
		if len(preHookVars) > 0 {
			plan.SubRuns[i].Routes = injector.ResolvePreHookPathParams(plan.SubRuns[i].Routes, preHookVars)
			plan.SubRuns[i].Routes = injector.ResolvePreHookBodyPayload(plan.SubRuns[i].Routes, preHookVars)
			plan.SubRuns[i].Routes = injector.ResolvePreHookHeaders(plan.SubRuns[i].Routes, preHookVars)
			plan.SubRuns[i].Routes = injector.ResolvePreHookQueryParams(plan.SubRuns[i].Routes, preHookVars)
			for j := range plan.SubRuns[i].Scenarios {
				plan.SubRuns[i].Scenarios[j].Routes = injector.ResolvePreHookPathParams(
					plan.SubRuns[i].Scenarios[j].Routes, preHookVars,
				)
				plan.SubRuns[i].Scenarios[j].Routes = injector.ResolvePreHookBodyPayload(
					plan.SubRuns[i].Scenarios[j].Routes, preHookVars,
				)
				plan.SubRuns[i].Scenarios[j].Routes = injector.ResolvePreHookHeaders(
					plan.SubRuns[i].Scenarios[j].Routes, preHookVars,
				)
				plan.SubRuns[i].Scenarios[j].Routes = injector.ResolvePreHookQueryParams(
					plan.SubRuns[i].Scenarios[j].Routes, preHookVars,
				)
			}
		}
	}

	// ── Execute sub-runs with staggered start ──────────────────────────

	results := make([]subRunResult, len(plan.SubRuns))
	var wg sync.WaitGroup

	for i, sr := range plan.SubRuns {
		wg.Add(1)
		go func(idx int, sub domexec.SubRun) {
			defer wg.Done()

			// Staggered start delay.
			if sub.StartAfterSeconds > 0 {
				select {
				case <-ctx.Done():
					results[idx].Err = ctx.Err()
					return
				case <-time.After(time.Duration(sub.StartAfterSeconds) * time.Second):
				}
			}

			// Look up protocol runner.
			runner, ok := r.registry.Get(sub.Kind)
			if !ok {
				results[idx].Err = fmt.Errorf("composite: no runner for kind %q", sub.Kind)
				return
			}

			// Build a Plan for the sub-run (no global hooks — already handled above).
			subPlan := domexec.Plan{
				RunID:                      subRunProgress[idx].runID,
				Kind:                       sub.Kind,
				TargetURL:                  sub.TargetURL,
				LoadMode:                   sub.LoadMode,
				LoadValue:                  sub.LoadValue,
				MaxConcurrency:             sub.MaxConcurrency,
				RampUpSeconds:              sub.RampUpSeconds,
				DurationSeconds:            sub.DurationSeconds,
				WarmupDurationSec:          sub.WarmupDurationSec,
				WarmupRPS:                  sub.WarmupRPS,
				WarmupWorkers:              sub.WarmupWorkers,
				WebSocketFailurePercentage: sub.WebSocketFailurePercentage,
				Routes:                     sub.Routes,
				Scenarios:                  sub.Scenarios,
				DatasetRows:                plan.DatasetRows,
				// No GlobalPreHook/GlobalPostHook — composite handles those.
				PreHookVars: preHookVars,
			}

			res, err := runner.Execute(ctx, subPlan)
			if err == nil && r.progressRegistry != nil && plan.RunID != "" {
				progressState.store(subRunProgress[idx].runID, snapshotFromResult(sub.DurationSeconds+sub.WarmupDurationSec, res))
			}
			results[idx] = subRunResult{Name: sub.Name, Result: res, Err: err}
		}(i, sr)
	}

	wg.Wait()
	// ── End sub-runs ──────────────────────────────────────────────────

	// ── Global Post-Hook ───────────────────────────────────────────────
	if plan.GlobalPostHook != nil {
		hookClient := &http.Client{Timeout: time.Duration(plan.GlobalPostHook.TimeoutSeconds) * time.Second}
		if hookClient.Timeout == 0 {
			hookClient.Timeout = 30 * time.Second
		}
		// Detached context (bounded by hookClient.Timeout) so cleanup still runs
		// when the composite run's context was cancelled — consistent with the
		// HTTP and WebSocket runners.
		if _, err := httprunner.ExecuteGlobalHook(context.Background(), hookClient, *plan.GlobalPostHook, preHookVars); err != nil {
			log.Printf("global post-hook warning: %v", err)
		}
	}
	// ── End Global Post-Hook ───────────────────────────────────────────

	return mergeResults(results), nil
}

// mergeResults aggregates all sub-run results into a single composite Result.
func mergeResults(results []subRunResult) domexec.Result {
	merged := domexec.Result{
		Status: domanalytics.RunStatusCompleted,
	}

	for _, r := range results {
		if r.Err != nil {
			merged.Status = domanalytics.RunStatusFailed
			continue
		}
		if r.Result.Status == domanalytics.RunStatusFailed {
			merged.Status = domanalytics.RunStatusFailed
		}

		// Merge routes — prefix path with sub-run name for disambiguation.
		for _, route := range r.Result.Routes {
			merged.Routes = append(merged.Routes, domexec.RouteResult{
				Method:               route.Method,
				Path:                 prefixSubRunPath(r.Name, route.Path),
				ScenarioRole:         route.ScenarioRole,
				Requests:             route.Requests,
				Failures:             route.Failures,
				ResponseTimesMS:      route.ResponseTimesMS,
				PassResponseTimesMS:  route.PassResponseTimesMS,
				FailResponseTimesMS:  route.FailResponseTimesMS,
				ContentSizeBytes:     route.ContentSizeBytes,
				SLA:                  route.SLA,
				HandshakeCount:       route.HandshakeCount,
				MessageCount:         route.MessageCount,
				HandshakeTimesMS:     route.HandshakeTimesMS,
				PassHandshakeTimesMS: route.PassHandshakeTimesMS,
				FailHandshakeTimesMS: route.FailHandshakeTimesMS,
				MessageTimesMS:       route.MessageTimesMS,
				PassMessageTimesMS:   route.PassMessageTimesMS,
				FailMessageTimesMS:   route.FailMessageTimesMS,
			})
		}

		// Merge history by timestamp across sub-runs.
		merged.History = mergeHistory(merged.History, r.Result.History)

		// Merge error events.
		merged.ErrorEvents = append(merged.ErrorEvents, prefixErrorEvents(r.Name, r.Result.ErrorEvents)...)

		merged.SLAPassed += r.Result.SLAPassed
		merged.SLAFailed += r.Result.SLAFailed
	}

	return merged
}

func mergeHistory(existing, incoming []domexec.HistoryPoint) []domexec.HistoryPoint {
	if len(existing) == 0 {
		return append([]domexec.HistoryPoint(nil), incoming...)
	}
	if len(incoming) == 0 {
		return existing
	}

	byTimestamp := make(map[int]*domexec.HistoryPoint, len(existing)+len(incoming))
	add := func(points []domexec.HistoryPoint) {
		for _, point := range points {
			merged, ok := byTimestamp[point.Timestamp]
			if !ok {
				copyPoint := point
				byTimestamp[point.Timestamp] = &copyPoint
				continue
			}
			merged.UserCount += point.UserCount
			merged.Requests += point.Requests
			merged.Failures += point.Failures
			merged.ResponseTimesMS = append(merged.ResponseTimesMS, point.ResponseTimesMS...)
			merged.PassResponseTimesMS = append(merged.PassResponseTimesMS, point.PassResponseTimesMS...)
			merged.FailResponseTimesMS = append(merged.FailResponseTimesMS, point.FailResponseTimesMS...)
			merged.HandshakeTimesMS = append(merged.HandshakeTimesMS, point.HandshakeTimesMS...)
			merged.PassHandshakeTimesMS = append(merged.PassHandshakeTimesMS, point.PassHandshakeTimesMS...)
			merged.FailHandshakeTimesMS = append(merged.FailHandshakeTimesMS, point.FailHandshakeTimesMS...)
			merged.MessageTimesMS = append(merged.MessageTimesMS, point.MessageTimesMS...)
			merged.PassMessageTimesMS = append(merged.PassMessageTimesMS, point.PassMessageTimesMS...)
			merged.FailMessageTimesMS = append(merged.FailMessageTimesMS, point.FailMessageTimesMS...)
		}
	}

	add(existing)
	add(incoming)

	keys := make([]int, 0, len(byTimestamp))
	for ts := range byTimestamp {
		keys = append(keys, ts)
	}
	slices.Sort(keys)

	merged := make([]domexec.HistoryPoint, 0, len(keys))
	for _, ts := range keys {
		merged = append(merged, *byTimestamp[ts])
	}
	return merged
}

func compositeSubRunRunID(parentRunID string, index int) string {
	if parentRunID == "" {
		return fmt.Sprintf("composite-subrun-%d", index)
	}
	return fmt.Sprintf("%s::subrun:%d", parentRunID, index)
}

func compositeDurationSec(plan domexec.Plan) int {
	maxDuration := 0
	for _, subRun := range plan.SubRuns {
		endAt := subRun.StartAfterSeconds + subRun.DurationSeconds + subRun.WarmupDurationSec
		if endAt > maxDuration {
			maxDuration = endAt
		}
	}
	if maxDuration <= 0 {
		return 1
	}
	return maxDuration
}

func prefixSubRunPath(name, path string) string {
	if name == "" {
		return path
	}
	return name + "::" + path
}

func prefixErrorEvents(name string, events []domexec.ErrorEvent) []domexec.ErrorEvent {
	if name == "" || len(events) == 0 {
		return append([]domexec.ErrorEvent(nil), events...)
	}
	prefixed := make([]domexec.ErrorEvent, 0, len(events))
	for _, event := range events {
		event.Path = prefixSubRunPath(name, event.Path)
		prefixed = append(prefixed, event)
	}
	return prefixed
}

func mergeProgressSnapshots(elapsedSec, durationSec int, snapshots []namedSnapshot) domexec.RunSnapshot {
	result := domexec.RunSnapshot{
		ElapsedSec:  elapsedSec,
		DurationSec: durationSec,
	}

	routeByKey := make(map[string]*domexec.RouteSnapshotStat)
	historyByTimestamp := make(map[int]*domexec.HistorySnapshotPoint)
	for _, named := range snapshots {
		result.TotalRequests += named.snapshot.TotalRequests
		result.TotalFailures += named.snapshot.TotalFailures

		for _, route := range named.snapshot.Routes {
			prefixedPath := prefixSubRunPath(named.name, route.Path)
			key := route.Method + " " + prefixedPath
			merged, ok := routeByKey[key]
			if !ok {
				copyRoute := route
				copyRoute.Path = prefixedPath
				routeByKey[key] = &copyRoute
				continue
			}
			merged.Requests += route.Requests
			merged.Failures += route.Failures
			merged.HandshakeCount += route.HandshakeCount
			merged.MessageCount += route.MessageCount
			merged.P99 = maxFloat64(merged.P99, route.P99)
			merged.HandshakeP99 = maxFloat64(merged.HandshakeP99, route.HandshakeP99)
			merged.MessageP99 = maxFloat64(merged.MessageP99, route.MessageP99)
		}

		for _, point := range named.snapshot.History {
			merged, ok := historyByTimestamp[point.Timestamp]
			if !ok {
				copyPoint := point
				historyByTimestamp[point.Timestamp] = &copyPoint
				continue
			}
			merged.UserCount += point.UserCount
			merged.ReqPerSec += point.ReqPerSec
			merged.FailuresPerSec += point.FailuresPerSec
			mergeSnapshotPercentiles(merged, point)
		}

		result.RecentErrors = append(result.RecentErrors, prefixErrorEvents(named.name, named.snapshot.RecentErrors)...)
	}

	if len(result.RecentErrors) > 100 {
		result.RecentErrors = append([]domexec.ErrorEvent(nil), result.RecentErrors[len(result.RecentErrors)-100:]...)
	}

	routeKeys := make([]string, 0, len(routeByKey))
	for key := range routeByKey {
		routeKeys = append(routeKeys, key)
	}
	slices.Sort(routeKeys)
	result.Routes = make([]domexec.RouteSnapshotStat, 0, len(routeKeys))
	for _, key := range routeKeys {
		result.Routes = append(result.Routes, *routeByKey[key])
	}

	historyKeys := make([]int, 0, len(historyByTimestamp))
	for timestamp := range historyByTimestamp {
		historyKeys = append(historyKeys, timestamp)
	}
	slices.Sort(historyKeys)
	result.History = make([]domexec.HistorySnapshotPoint, 0, len(historyKeys))
	for _, timestamp := range historyKeys {
		result.History = append(result.History, *historyByTimestamp[timestamp])
	}

	return result
}

func snapshotFromResult(durationSec int, result domexec.Result) domexec.RunSnapshot {
	routeInputs := make([]infraexec.RouteSnapshotInput, 0, len(result.Routes))
	for _, route := range result.Routes {
		routeInputs = append(routeInputs, infraexec.RouteSnapshotInput{
			Method:           route.Method,
			Path:             route.Path,
			Requests:         route.Requests,
			Failures:         route.Failures,
			ResponseTimesMS:  route.ResponseTimesMS,
			HandshakeTimesMS: route.HandshakeTimesMS,
			MessageTimesMS:   route.MessageTimesMS,
		})
	}
	historyBuckets := make(map[int]*infraexec.HistoryBucketInput, len(result.History))
	maxTimestamp := 0
	for _, point := range result.History {
		historyBuckets[point.Timestamp] = &infraexec.HistoryBucketInput{
			UserCount:            point.UserCount,
			Requests:             point.Requests,
			Failures:             point.Failures,
			ResponseTimesMS:      point.ResponseTimesMS,
			PassResponseTimesMS:  point.PassResponseTimesMS,
			FailResponseTimesMS:  point.FailResponseTimesMS,
			HandshakeTimesMS:     point.HandshakeTimesMS,
			PassHandshakeTimesMS: point.PassHandshakeTimesMS,
			FailHandshakeTimesMS: point.FailHandshakeTimesMS,
			MessageTimesMS:       point.MessageTimesMS,
			PassMessageTimesMS:   point.PassMessageTimesMS,
			FailMessageTimesMS:   point.FailMessageTimesMS,
		}
		if point.Timestamp > maxTimestamp {
			maxTimestamp = point.Timestamp
		}
	}
	if durationSec <= 0 {
		durationSec = maxTimestamp
	}
	if durationSec <= 0 {
		durationSec = 1
	}
	snapshot := infraexec.BuildSnapshot(durationSec, durationSec, routeInputs, historyBuckets)
	if len(result.ErrorEvents) > 100 {
		snapshot.RecentErrors = append([]domexec.ErrorEvent(nil), result.ErrorEvents[len(result.ErrorEvents)-100:]...)
	} else {
		snapshot.RecentErrors = append([]domexec.ErrorEvent(nil), result.ErrorEvents...)
	}
	return snapshot
}

func mergeSnapshotPercentiles(dst *domexec.HistorySnapshotPoint, src domexec.HistorySnapshotPoint) {
	dst.P50 = maxFloat64(dst.P50, src.P50)
	dst.P75 = maxFloat64(dst.P75, src.P75)
	dst.P95 = maxFloat64(dst.P95, src.P95)
	dst.P99 = maxFloat64(dst.P99, src.P99)
	dst.PassP50 = maxFloat64(dst.PassP50, src.PassP50)
	dst.PassP75 = maxFloat64(dst.PassP75, src.PassP75)
	dst.PassP95 = maxFloat64(dst.PassP95, src.PassP95)
	dst.PassP99 = maxFloat64(dst.PassP99, src.PassP99)
	dst.FailP50 = maxFloat64(dst.FailP50, src.FailP50)
	dst.FailP75 = maxFloat64(dst.FailP75, src.FailP75)
	dst.FailP95 = maxFloat64(dst.FailP95, src.FailP95)
	dst.FailP99 = maxFloat64(dst.FailP99, src.FailP99)
	dst.HandshakeP50 = maxFloat64(dst.HandshakeP50, src.HandshakeP50)
	dst.HandshakeP75 = maxFloat64(dst.HandshakeP75, src.HandshakeP75)
	dst.HandshakeP95 = maxFloat64(dst.HandshakeP95, src.HandshakeP95)
	dst.HandshakeP99 = maxFloat64(dst.HandshakeP99, src.HandshakeP99)
	dst.HandshakePassP50 = maxFloat64(dst.HandshakePassP50, src.HandshakePassP50)
	dst.HandshakePassP75 = maxFloat64(dst.HandshakePassP75, src.HandshakePassP75)
	dst.HandshakePassP95 = maxFloat64(dst.HandshakePassP95, src.HandshakePassP95)
	dst.HandshakePassP99 = maxFloat64(dst.HandshakePassP99, src.HandshakePassP99)
	dst.HandshakeFailP50 = maxFloat64(dst.HandshakeFailP50, src.HandshakeFailP50)
	dst.HandshakeFailP75 = maxFloat64(dst.HandshakeFailP75, src.HandshakeFailP75)
	dst.HandshakeFailP95 = maxFloat64(dst.HandshakeFailP95, src.HandshakeFailP95)
	dst.HandshakeFailP99 = maxFloat64(dst.HandshakeFailP99, src.HandshakeFailP99)
	dst.MessageP50 = maxFloat64(dst.MessageP50, src.MessageP50)
	dst.MessageP75 = maxFloat64(dst.MessageP75, src.MessageP75)
	dst.MessageP95 = maxFloat64(dst.MessageP95, src.MessageP95)
	dst.MessageP99 = maxFloat64(dst.MessageP99, src.MessageP99)
	dst.MessagePassP50 = maxFloat64(dst.MessagePassP50, src.MessagePassP50)
	dst.MessagePassP75 = maxFloat64(dst.MessagePassP75, src.MessagePassP75)
	dst.MessagePassP95 = maxFloat64(dst.MessagePassP95, src.MessagePassP95)
	dst.MessagePassP99 = maxFloat64(dst.MessagePassP99, src.MessagePassP99)
	dst.MessageFailP50 = maxFloat64(dst.MessageFailP50, src.MessageFailP50)
	dst.MessageFailP75 = maxFloat64(dst.MessageFailP75, src.MessageFailP75)
	dst.MessageFailP95 = maxFloat64(dst.MessageFailP95, src.MessageFailP95)
	dst.MessageFailP99 = maxFloat64(dst.MessageFailP99, src.MessageFailP99)
}

func maxFloat64(left, right float64) float64 {
	if right > left {
		return right
	}
	return left
}
