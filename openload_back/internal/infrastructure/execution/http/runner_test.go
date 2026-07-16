package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
