package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// constPressure is a deterministic autoscale.Sampler for tests.
type constPressure struct{ p float64 }

func (c constPressure) Pressure() float64 { return c.p }

// TestExecuteGlobalHook_ResolvesHeaderEnvelope verifies that a hook-route header
// referencing a pre-hook variable resolves to the actual value rather than a
// stringified "map[...]" envelope (regression guard for the header-garbling bug).
func TestExecuteGlobalHook_ResolvesHeaderEnvelope(t *testing.T) {
	t.Parallel()

	var gotAuth atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.Store(r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	hook := domexec.GlobalHook{
		TargetURL: server.URL,
		Routes: []domexec.RouteDefinition{{
			Method: "GET",
			Path:   "/",
			Headers: map[string]any{
				"Authorization": map[string]any{
					"from":     "pre_hook",
					"var_name": "token",
					"strategy": "round-robin",
				},
			},
		}},
	}

	_, err := ExecuteGlobalHook(context.Background(), server.Client(), hook, domexec.PreHookResult{"token": "secret-abc"})
	require.NoError(t, err)
	assert.Equal(t, "secret-abc", gotAuth.Load(),
		"pre_hook header envelope must resolve to the value, not a map string")
}

// TestExecuteGlobalHook_ResolvesMultiValueHeaderEnvelope verifies a frontend
// {"values","strategy"} header envelope (no pre_hook) is picked correctly.
func TestExecuteGlobalHook_ResolvesMultiValueHeaderEnvelope(t *testing.T) {
	t.Parallel()

	var gotKey atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey.Store(r.Header.Get("X-Api-Key"))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	hook := domexec.GlobalHook{
		TargetURL: server.URL,
		Routes: []domexec.RouteDefinition{{
			Method: "GET",
			Path:   "/",
			Headers: map[string]any{
				"X-Api-Key": map[string]any{
					"values":   []any{"k1"},
					"strategy": "round-robin",
				},
			},
		}},
	}

	_, err := ExecuteGlobalHook(context.Background(), server.Client(), hook, nil)
	require.NoError(t, err)
	assert.Equal(t, "k1", gotKey.Load())
}

// TestExecuteHTTPRun_RPSAutoscalesDownUnderPressure drives an RPS run whose
// injected sampler reports constant maximum pressure, so the autoscaling
// controller collapses the live worker ceiling to its floor. Most workers must
// park (the gate's park branch) while the run still completes and records
// traffic without deadlocking.
func TestExecuteHTTPRun_RPSAutoscalesDownUnderPressure(t *testing.T) {
	t.Parallel()

	var served atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadMode:        domexec.LoadModeRPS,
		LoadValue:       200,
		MaxConcurrency:  200, // ceiling; controller floor is 20 (10%)
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	runner.pressureSampler = constPressure{p: 1.0}
	runner.autoscaleInterval = 5 * time.Millisecond

	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Positive(t, served.Load(), "parked workers must not starve the run entirely")
}

func TestExecuteHTTPRun(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SLA: domexec.RouteSLA{
					ExpectedStatusCode: 200,
					P99LatencyMS:       1000,
				},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)

	route := result.Routes[0]
	assert.NotZero(t, route.Requests, "expected requests to be recorded")
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.NotEmpty(t, result.History, "expected history samples")
}

func TestSetupRoute_BodyTemplate_JSONObject(t *testing.T) {
	t.Parallel()

	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:       "POST",
				Path:         "/",
				Weight:       100,
				BodyTemplate: `{"action":"login"}`,
				SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Contains(t, receivedBody, "action")
}

func TestSetupRoute_BodyTemplate_RawString(t *testing.T) {
	t.Parallel()

	rawBody := "grant_type=client_credentials&scope=read"
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:       "POST",
				Path:         "/",
				Weight:       100,
				BodyTemplate: rawBody,
				SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, rawBody, receivedBody)
}

func TestSetupRoute_BodyTemplate_JSONArray(t *testing.T) {
	t.Parallel()

	arrayBody := `["item1","item2"]`
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:       "POST",
				Path:         "/",
				Weight:       100,
				BodyTemplate: arrayBody,
				SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, arrayBody, receivedBody)
}

func TestResponseBodyCapturedOnFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET",
				Path:   "/protected",
				Weight: 100,
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.NotEmpty(t, result.ErrorEvents, "expected at least one error event")

	evt := result.ErrorEvents[0]
	assert.Equal(t, http.StatusUnauthorized, evt.StatusCode)
	assert.True(t, strings.Contains(evt.ResponseBody, "invalid_token"), "response body not captured: got %q", evt.ResponseBody)
}

// ── Regression: composite sub-run PreHookVars clobber ───────────────────────
// See docs/BUG_composite_prehookvars_clobber.md. A composite run injects
// pre-hook vars into Plan.PreHookVars and leaves Plan.GlobalPreHook nil (the
// composite runner owns hook execution). The HTTP sub-runner must not
// overwrite that field with an empty result when it has no hook of its own to
// run — otherwise Resolve*BodyPayload/PathParams/Headers/QueryParams never see
// the composite-injected values and "from":"pre_hook" envelopes never resolve.
func TestExecuteHTTPRun_CompositeInjectedPreHookVars_ResolveInBodyPayload(t *testing.T) {
	t.Parallel()

	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		// GlobalPreHook is nil, as the composite runner strips it from sub-plans —
		// it already ran the hook itself and propagates the result via PreHookVars.
		PreHookVars: domexec.PreHookResult{"chat_ids": "chat-42"},
		Routes: []domexec.RouteDefinition{
			{
				Method: "POST",
				Path:   "/",
				Weight: 100,
				BodyPayload: map[string]any{
					"content_type": "text",
					"text_body": map[string]any{
						"from":     "pre_hook",
						"var_name": "chat_ids",
						"strategy": "round-robin",
					},
				},
				SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, "chat-42", receivedBody,
		"composite-injected PreHookVars must resolve the pre_hook envelope — not be clobbered with an empty result")
}

func TestExecuteHTTPRun_GlobalPreHookPresent_OverridesInjectedPreHookVars(t *testing.T) {
	t.Parallel()

	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	hookServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"chat_ids":"from-hook"}`))
	}))
	defer hookServer.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		// A stale/irrelevant PreHookVars value must not survive when this runner
		// executes its own GlobalPreHook — the freshly-extracted value wins.
		PreHookVars: domexec.PreHookResult{"chat_ids": "stale-value"},
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      hookServer.URL,
			TimeoutSeconds: 5,
			Routes: []domexec.RouteDefinition{
				{
					Method: "GET",
					Path:   "/",
					Extractors: []domexec.Extractor{
						{Source: "body", Rule: "$.chat_ids", VarName: "chat_ids"},
					},
				},
			},
		},
		Routes: []domexec.RouteDefinition{
			{
				Method: "POST",
				Path:   "/",
				Weight: 100,
				BodyPayload: map[string]any{
					"content_type": "text",
					"text_body": map[string]any{
						"from":     "pre_hook",
						"var_name": "chat_ids",
						"strategy": "round-robin",
					},
				},
				SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, "from-hook", receivedBody, "this runner's own GlobalPreHook result must win over any pre-existing PreHookVars")
}
