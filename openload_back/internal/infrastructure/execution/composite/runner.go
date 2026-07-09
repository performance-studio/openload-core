// Package composite implements a Runner that orchestrates multiple sub-runs
// (of different protocols) with staggered start delays and shared global hooks.
package composite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
	seqpkg "openload-backend/internal/infrastructure/execution/sequence"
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
		var err error
		preHookVars, err = executeGlobalHook(ctx, *plan.GlobalPreHook)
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
				RunID:      plan.RunID,
				Kind:       sub.Kind,
				TargetURL:  sub.TargetURL,
				LoadMode:   sub.LoadMode,
				LoadValue:  sub.LoadValue,
				RampUpSeconds:     sub.RampUpSeconds,
				DurationSeconds:   sub.DurationSeconds,
				Routes:     sub.Routes,
				Scenarios:  sub.Scenarios,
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
		hookCtx, hookCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer hookCancel()
		if plan.GlobalPostHook.TimeoutSeconds > 0 {
			hookCtx, hookCancel = context.WithTimeout(context.Background(),
				time.Duration(plan.GlobalPostHook.TimeoutSeconds)*time.Second)
			defer hookCancel()
		}
		if _, err := executeGlobalHook(hookCtx, *plan.GlobalPostHook); err != nil {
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

		// Merge history.
		merged.History = append(merged.History, r.Result.History...)

		// Merge error events.
		merged.ErrorEvents = append(merged.ErrorEvents, r.Result.ErrorEvents...)

		merged.SLAPassed += r.Result.SLAPassed
		merged.SLAFailed += r.Result.SLAFailed
	}

	return merged
}

// executeGlobalHook runs all routes in a GlobalHook once, serially, and returns
// extracted variables as a PreHookResult. This mirrors executeGlobalHook in
// the HTTP runner.
func executeGlobalHook(ctx context.Context, hook domexec.GlobalHook) (domexec.PreHookResult, error) {
	client := &http.Client{}
	if hook.TimeoutSeconds > 0 {
		client.Timeout = time.Duration(hook.TimeoutSeconds) * time.Second
	} else {
		client.Timeout = 30 * time.Second
	}

	result := domexec.PreHookResult{}
	vars := make(map[string]string)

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
			resolved := domexec.ResolveTemplates(fmt.Sprint(v), vars)
			req.Header.Set(k, resolved)
		}

		resp, err := client.Do(req)
		if err != nil {
			return result, fmt.Errorf("global hook route %s %s: %w", route.Method, route.Path, err)
		}

		bodyBytes, _ = io.ReadAll(&io.LimitedReader{R: resp.Body, N: 1 << 20})
		resp.Body.Close()

		// Run extractors.
		for _, ext := range route.Extractors {
			seqExt := seqpkg.Extractor{Source: ext.Source, Rule: ext.Rule, VarName: ext.VarName}
			_ = seqExt.ValidateRule()
			val, extractErr := seqExt.Extract(resp.StatusCode, resp.Header, bodyBytes)
			if extractErr == nil && val != "" {
				result[ext.VarName] = val
				vars[ext.VarName] = val
			}
		}

		if route.SLA.ExpectedStatusCode > 0 && resp.StatusCode != route.SLA.ExpectedStatusCode {
			return result, fmt.Errorf("global hook route %s %s: expected %d, got %d",
				route.Method, route.Path, route.SLA.ExpectedStatusCode, resp.StatusCode)
		}
	}

	return result, nil
}
