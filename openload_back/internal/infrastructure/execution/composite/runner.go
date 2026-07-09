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
	httprunner "openload-backend/internal/infrastructure/execution/http"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
)

// Runner orchestrates multiple protocol-specific sub-runs as a single composite
// load test. It executes global pre/post hooks once for the entire run, then
// dispatches each sub-run to the appropriate protocol runner via the registry.
type Runner struct {
	registry *infraexec.Registry
}

// New creates a composite Runner backed by the given runner registry.
func New(registry *infraexec.Registry) *Runner {
	return &Runner{registry: registry}
}

// subRunResult bundles the outcome of a single sub-run execution.
type subRunResult struct {
	Name   string
	Result domexec.Result
	Err    error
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
	preHookVars := domexec.PreHookResult{}
	if plan.GlobalPreHook != nil {
		hookClient := &http.Client{Timeout: time.Duration(plan.GlobalPreHook.TimeoutSeconds) * time.Second}
		if hookClient.Timeout == 0 {
			hookClient.Timeout = 30 * time.Second
		}
		var err error
		preHookVars, err = httprunner.ExecuteGlobalHook(ctx, hookClient, *plan.GlobalPreHook)
		if err != nil && plan.GlobalPreHook.AbortOnFailure {
			return domexec.Result{}, fmt.Errorf("global pre-hook failed: %w", err)
		}
	}
	plan.PreHookVars = preHookVars
	// ── End Global Pre-Hook ────────────────────────────────────────────

	// Resolve pre-hook path params in each sub-run's routes before dispatch.
	for i := range plan.SubRuns {
		if len(preHookVars) > 0 {
			plan.SubRuns[i].Routes = injector.ResolvePreHookPathParams(plan.SubRuns[i].Routes, preHookVars)
			for j := range plan.SubRuns[i].Scenarios {
				plan.SubRuns[i].Scenarios[j].Routes = injector.ResolvePreHookPathParams(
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
				RunID:                      plan.RunID,
				Kind:                       sub.Kind,
				TargetURL:                  sub.TargetURL,
				LoadMode:                   sub.LoadMode,
				LoadValue:                  sub.LoadValue,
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
		if _, err := httprunner.ExecuteGlobalHook(ctx, hookClient, *plan.GlobalPostHook); err != nil {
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
				Path:                 r.Name + "::" + route.Path,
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
		merged.ErrorEvents = append(merged.ErrorEvents, r.Result.ErrorEvents...)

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
			if point.UserCount > merged.UserCount {
				merged.UserCount = point.UserCount
			}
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
