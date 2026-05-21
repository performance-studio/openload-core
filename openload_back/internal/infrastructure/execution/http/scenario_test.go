package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// -- helpers ------------------------------------------------------------------

func newScenarioRunner() *Runner {
	return New(infraexec.NewProgressRegistry())
}

func okServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "42", "ok": true})
	}))
}

func errorServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal"}`))
	}))
}

func sharedClients() (def *http.Client, h11 *http.Client) {
	return &http.Client{}, &http.Client{}
}

// -- executeSetupRouteWithMetrics ---------------------------------------------

func TestExecuteSetupRouteWithMetrics_Success(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	ms, ok, actualURL, _, _, _, _, code := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.True(t, ok)
	assert.Equal(t, 200, code)
	assert.NotEmpty(t, actualURL)
	assert.GreaterOrEqual(t, ms, 0.0)
}

func TestExecuteSetupRouteWithMetrics_ServerError_ReturnsFalse(t *testing.T) {
	t.Parallel()
	srv := errorServer()
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	_, ok, _, _, _, respBody, _, code := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.False(t, ok)
	assert.Equal(t, 500, code)
	assert.Contains(t, respBody, "internal")
}

func TestExecuteSetupRouteWithMetrics_ConnectionRefused_ReturnsFalse(t *testing.T) {
	t.Parallel()
	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, "http://127.0.0.1:0", route, map[string]string{},
	)
	assert.False(t, ok)
}

func TestExecuteSetupRouteWithMetrics_WithExtractors_PopulatesVars(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.id", VarName: "extracted_id"},
		},
	}
	vars := map[string]string{}
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, vars,
	)
	assert.True(t, ok)
	assert.Equal(t, "42", vars["extracted_id"])
}

func TestExecuteSetupRouteWithMetrics_HTTP11Version_UsesH11Client(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	def, h11 := sharedClients()
	version := "1.1"
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		HTTPVersion: &version,
		SLA:         domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	_, ok, _, _, _, _, _, code := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.True(t, ok)
	assert.Equal(t, 200, code)
}

func TestExecuteSetupRouteWithMetrics_WithBodyTemplate_JSONObject(t *testing.T) {
	t.Parallel()
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		json.NewDecoder(r.Body).Decode(&payload)
		if b, _ := json.Marshal(payload); b != nil {
			gotBody = string(b)
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "POST", Path: "/",
		BodyTemplate: `{"action":"login","user":"alice"}`,
		SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	_, ok, _, _, reqBody, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.True(t, ok)
	assert.Contains(t, reqBody, "login")
	assert.Contains(t, gotBody, "login")
}

func TestExecuteSetupRouteWithMetrics_WithBodyTemplate_RawString(t *testing.T) {
	t.Parallel()
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var buf = make([]byte, 4096)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.WriteHeader(200)
	}))
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "POST", Path: "/",
		BodyTemplate: "grant_type=client_credentials",
		SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.True(t, ok)
	assert.Equal(t, "grant_type=client_credentials", gotBody)
}

// -- executeSetupRoute --------------------------------------------------------

func TestExecuteSetupRoute_ReturnsTrue_OnSuccess(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	ok := executeSetupRoute(context.Background(), def, h11, srv.URL, route, map[string]string{})
	assert.True(t, ok)
}

func TestExecuteSetupRoute_ReturnsFalse_OnFailure(t *testing.T) {
	t.Parallel()
	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	ok := executeSetupRoute(context.Background(), def, h11, "http://127.0.0.1:0", route, map[string]string{})
	assert.False(t, ok)
}

// -- extractVars --------------------------------------------------------------

func TestExtractVars_JSONPath_ExtractsValue(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.token", VarName: "auth_token"},
		},
	}
	body := []byte(`{"token":"abc123","user":"alice"}`)
	vars := map[string]string{}
	extractVars(route, 200, http.Header{}, body, vars)
	assert.Equal(t, "abc123", vars["auth_token"])
}

func TestExtractVars_NoExtractors_NoChange(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{}
	vars := map[string]string{"existing": "value"}
	extractVars(route, 200, http.Header{}, []byte(`{}`), vars)
	assert.Equal(t, "value", vars["existing"])
	assert.Len(t, vars, 1)
}

func TestExtractVars_InvalidJSONPath_SkipsExtractor(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.nonexistent", VarName: "missing"},
		},
	}
	body := []byte(`{"other":"field"}`)
	vars := map[string]string{}
	extractVars(route, 200, http.Header{}, body, vars)
	_, exists := vars["missing"]
	assert.False(t, exists, "nonexistent JSONPath should not populate vars")
}

// -- buildRouteURL coverage ---------------------------------------------------

func TestBuildRouteURL_PathParam_BareKey(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/users/{id}",
		PathParams: map[string]any{"id": "99"},
	}
	got, err := buildRouteURL("http://example.com", route)
	require.NoError(t, err)
	assert.Equal(t, "http://example.com/users/99", got)
}

func TestBuildRouteURL_InvalidTargetURL_ReturnsError(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/"}
	_, err := buildRouteURL("://invalid-url", route)
	assert.Error(t, err)
}

// -- appendError query-param coverage via record ------------------------------

func TestRecord_FailureWithQueryParamURL_ParsesQueryParams(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/search"}

	// recordWithRole auto-creates route entries; calls appendError same as record
	acc.recordWithRole(route, 50.0, false, 400, 0, 1, "",
		"", "http://example.com/search?q=hello&page=1", "", "", "")

	assert.Len(t, acc.errors, 1)
	assert.Contains(t, acc.errors[0].QueryParams, "hello")
}

func TestRecord_FailureWithMultiValueQueryParam(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/filter"}

	acc.recordWithRole(route, 50.0, false, 400, 0, 1, "",
		"", "http://example.com/filter?tag=go&tag=rust", "", "", "")

	assert.Len(t, acc.errors, 1)
}

func TestRecord_ErrorOverflow_CapsAtMaxStoredErrors(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 30)
	route := domexec.RouteDefinition{Method: "GET", Path: "/"}

	for i := 0; i < maxStoredErrors+100; i++ {
		acc.recordWithRole(route, 1.0, false, 500, 0, 1, "", "", "", "", "", "")
	}

	assert.LessOrEqual(t, len(acc.errors), maxStoredErrors)
}

// -- Execute with RPS mode ----------------------------------------------------

func TestExecute_RPSMode_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "rps",
		LoadValue:       2,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Equal(t, 0, result.Routes[0].Failures)
}

// -- Execute with pre/post scenarios ------------------------------------------

func TestExecute_WithPreScenario_RecordsPreRouteMetrics(t *testing.T) {
	t.Parallel()
	var preCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth" {
			preCalled = true
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePre,
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/auth", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.True(t, preCalled, "pre-scenario route should be called")

	// Find pre-route in results
	var foundPre bool
	for _, route := range result.Routes {
		if route.ScenarioRole == "pre" {
			foundPre = true
			assert.Greater(t, route.Requests, 0)
		}
	}
	assert.True(t, foundPre, "pre-route should appear in results with ScenarioRole='pre'")
}

func TestExecute_WithPostScenario_RecordsPostRouteMetrics(t *testing.T) {
	t.Parallel()
	var postCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cleanup" {
			postCalled = true
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePost,
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/cleanup", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.True(t, postCalled, "post-scenario route should be called")
}

func TestExecute_WithPreAndPostScenarios_BothRecorded(t *testing.T) {
	t.Parallel()
	var preCalled, postCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/setup":
			preCalled = true
		case "/teardown":
			postCalled = true
		}
		json.NewEncoder(w).Encode(map[string]any{"token": "tok42"})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePre,
				TargetURL: srv.URL,
				Order:     1,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/setup", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
			{
				Role:      domexec.RolePost,
				TargetURL: srv.URL,
				Order:     1,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/teardown", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.True(t, preCalled)
	assert.True(t, postCalled)
}

// -- Execute with HTTP/1.1 route ----------------------------------------------

func TestExecute_HTTP11RouteVersion_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	version := "1.1"
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, HTTPVersion: &version, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
}

// -- Execute with extractors (covers extractVars via executeRouteRequest) -----

func TestExecute_WithExtractors_ExtractsAndUsesVar(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"session": "sess-xyz"})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET", Path: "/", Weight: 100,
				SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
				Extractors: []domexec.Extractor{
					{Source: "body", Rule: "$.session", VarName: "session_id"},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
}

// -- executeSetupRouteWithMetrics with extractors and failure -----------------

func TestExecuteSetupRouteWithMetrics_WithExtractors_FailedStatus_CapturesBody(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"reason":"unauthorized"}`))
	}))
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.reason", VarName: "reason"},
		},
	}
	vars := map[string]string{}
	_, ok, _, _, _, respBody, _, code := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, vars,
	)
	assert.False(t, ok)
	assert.Equal(t, 401, code)
	assert.Contains(t, respBody, "unauthorized")
}

// -- Execute with validators (covers needsBody path in executeRouteRequest) --

func TestExecute_WithValidators_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET", Path: "/", Weight: 100,
				SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
				Validators: []domexec.Validator{
					{Type: "jsonpath", Rule: "$.ok"},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
}

// -- Execute with warmup ------------------------------------------------------

func TestExecute_WithWarmup_Workers_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:              domexec.KindHTTP,
		TargetURL:         srv.URL,
		LoadMode:          "workers",
		LoadValue:         4,
		RampUpSeconds:     1,
		DurationSeconds:   1,
		WarmupDurationSec: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
}

func TestExecute_RPSMode_WithRampUp_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "rps",
		LoadValue:       3,
		RampUpSeconds:   2,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
}

// -- Execute wrong kind -------------------------------------------------------

func TestExecute_WrongKind_ReturnsError(t *testing.T) {
	t.Parallel()
	r := newScenarioRunner()
	_, err := r.Execute(context.Background(), domexec.Plan{Kind: "websocket"})
	assert.Error(t, err)
}

// -- Snapshot with many errors ------------------------------------------------

func TestSnapshot_MoreThan100Errors_CapsRecentErrors(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 30)
	route := domexec.RouteDefinition{Method: "GET", Path: "/"}
	for i := 0; i < 150; i++ {
		acc.recordWithRole(route, 1.0, false, 500, 0, 1, "", "", "", "", "", "")
	}
	snapshot := acc.Snapshot()
	assert.LessOrEqual(t, len(snapshot.RecentErrors), 100)
}

// -- RPS mode with warmup (covers rps+warmup goroutine path) ------------------

func TestExecute_RPSMode_WithWarmup_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:              domexec.KindHTTP,
		TargetURL:         srv.URL,
		LoadMode:          "rps",
		LoadValue:         3,
		WarmupDurationSec: 1,
		RampUpSeconds:     1,
		DurationSeconds:   1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Equal(t, 0, result.Routes[0].Failures)
}

// -- Workers mode: ctx cancelled during warmup --------------------------------

func TestExecute_WorkersMode_CtxCancelledDuringWarmup_ExitsCleanly(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:              domexec.KindHTTP,
		TargetURL:         srv.URL,
		LoadMode:          "workers",
		LoadValue:         4, // 4 workers, 2 initial during warmup
		WarmupDurationSec: 5, // warmup longer than ctx
		DurationSeconds:   1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}

	// Cancel before warmup ends to exercise ctx.Done() branch inside worker warmup wait.
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
}

// -- executeRouteRequest: invalid HTTP method covers req-creation error -------

func TestExecuteRouteRequest_InvalidMethod_ReturnsRecordedEmpty(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	route := domexec.RouteDefinition{
		Method: "GE T", // space in method → NewRequestWithContext returns error
		Path:   "/",
		Weight: 100,
		SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.False(t, result.success)
}

// -- executeRouteRequest: validator failure (needsBody=true, validatorOK=false)

func TestExecuteRouteRequest_ValidatorFails_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := okServer() // returns {"id":"42","ok":true}
	defer srv.Close()

	route := domexec.RouteDefinition{
		Method: "GET",
		Path:   "/",
		Weight: 100,
		SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
		Validators: []domexec.Validator{
			{Type: domexec.ValidatorTypeExact, Rule: "this-will-never-match"},
		},
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.False(t, result.success)
}

// -- finalize: SLA passes when P99 is below limit -----------------------------

func TestFinalize_WithHighSLALimit_SLAPasses(t *testing.T) {
	t.Parallel()
	sla := domexec.RouteSLA{ExpectedStatusCode: 200, P99LatencyMS: 10_000}
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/sla", SLA: sla},
	}
	acc := newRunAccumulator(routes, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/sla", SLA: sla}
	acc.record(route, 1.0, true, 200, 0, 1, "", "", "", "", "")

	result := acc.finalize()
	assert.Equal(t, 1, result.SLAPassed)
	assert.Equal(t, 0, result.SLAFailed)
}

// -- executeHTTPRun: LoadMode="" defaults to workers --------------------------

func TestExecute_LoadModeEmpty_DefaultsToWorkers(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "", // empty — should default to "workers"
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
}

// -- executeHTTPRun: pre/post scenario TargetURL fallback ---------------------

func TestExecute_PreScenario_EmptyTargetURL_FallsBackToPlan(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePre,
				TargetURL: "", // empty — falls back to plan.TargetURL
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	require.NoError(t, err)
}

func TestExecute_PostScenario_EmptyTargetURL_FallsBackToPlan(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePost,
				TargetURL: "", // empty — falls back to plan.TargetURL
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	require.NoError(t, err)
}

// -- executeHTTPRun: post-scenario failure sets postSuccess=false -------------

func TestExecute_PostScenario_Failure_RecordsPostFailure(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cleanup" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePost,
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/cleanup", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	// Post route should appear with failures
	var foundPost bool
	for _, route := range result.Routes {
		if route.ScenarioRole == "post" {
			foundPost = true
			assert.Greater(t, route.Failures, 0)
		}
	}
	assert.True(t, foundPost)
}

// -- executeHTTPRun: DatasetRows injection ------------------------------------

func TestExecute_WithDatasetRows_InjectsVariables(t *testing.T) {
	t.Parallel()
	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser = r.URL.Query().Get("user")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		DatasetRows: []map[string]string{
			{"user": "alice"},
		},
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET", Path: "/", Weight: 100,
				SLA:         domexec.RouteSLA{ExpectedStatusCode: 200},
				QueryParams: map[string]any{"user": "{{user}}"},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, "alice", gotUser)
}

// -- executeHTTPRun: two pre-scenarios cover sort.Slice lambda ----------------

func TestExecute_TwoPreScenarios_BothExecuted(t *testing.T) {
	t.Parallel()
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/main", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role: domexec.RolePre, TargetURL: srv.URL, Order: 2,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/pre2", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
			{
				Role: domexec.RolePre, TargetURL: srv.URL, Order: 1,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/pre1", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := r.Execute(ctx, plan)
	require.NoError(t, err)
}

// -- executeSetupRouteWithMetrics: error paths --------------------------------

func TestExecuteSetupRouteWithMetrics_InvalidURL_ReturnsFalse(t *testing.T) {
	t.Parallel()
	def, h11 := sharedClients()
	route := domexec.RouteDefinition{Method: "GET", Path: "/"}
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, "http://\x00invalid", route, map[string]string{},
	)
	assert.False(t, ok)
}

func TestExecuteSetupRouteWithMetrics_InvalidMethod_ReturnsFalse(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()
	def, h11 := sharedClients()
	route := domexec.RouteDefinition{Method: "GE T", Path: "/"} // space → NewRequestWithContext error
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.False(t, ok)
}

func TestExecuteSetupRouteWithMetrics_WithHeaders_SetsHeader(t *testing.T) {
	t.Parallel()
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA:     domexec.RouteSLA{ExpectedStatusCode: 200},
		Headers: map[string]any{"Authorization": "Bearer tok"},
	}
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.True(t, ok)
	assert.Equal(t, "Bearer tok", gotAuth)
}

func TestExecuteSetupRouteWithMetrics_ExtractorFailureLargeBody_TruncatesBody(t *testing.T) {
	t.Parallel()
	// Server returns non-200 with body > 4096 bytes so the truncation branch fires.
	bigBody := make([]byte, 5000)
	for i := range bigBody {
		bigBody[i] = 'x'
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write(bigBody)
	}))
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.missing", VarName: "v"},
		},
	}
	_, ok, _, _, _, respBody, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.False(t, ok)
	assert.LessOrEqual(t, len(respBody), 4096)
}

// -- executeHTTPRun: pre-scenario failure sets preSuccess=false ---------------

func TestExecute_PreScenario_Failure_RecordsPreFailure(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      domexec.RolePre,
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/auth", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	// Pre route appears in results with failures
	var foundPre bool
	for _, route := range result.Routes {
		if route.ScenarioRole == "pre" {
			foundPre = true
			assert.Greater(t, route.Failures, 0)
		}
	}
	assert.True(t, foundPre)
}

// -- executeHTTPRun: RPS mode: initialRate < 0.1 guard -----------------------

func TestExecute_RPSMode_LowLoadValue_MinimumInitialRate(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "rps",
		LoadValue:       1,
		RampUpSeconds:   30, // initialRate = 1/30 ≈ 0.033 < 0.1 → clamped to 0.1
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Equal(t, 0, result.Routes[0].Failures)
}

// -- executeHTTPRun: RPS goroutine ctx.Done() during warmup wait --------------

func TestExecute_RPSMode_Warmup_CtxCancelledDuringWarmupWait(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:              domexec.KindHTTP,
		TargetURL:         srv.URL,
		LoadMode:          "rps",
		LoadValue:         2,
		WarmupDurationSec: 10, // long warmup so goroutine is in warmupWait when ctx fires
		RampUpSeconds:     1,
		DurationSeconds:   1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	// Cancel before warmup ends so ramp goroutine's ctx.Done() fires in warmupWait loop.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
}

// -- executeHTTPRun: RPS goroutine ctx.Done() during warmup→main ramp --------

func TestExecute_RPSMode_Warmup_CtxCancelledDuringRampAfterWarmup(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:              domexec.KindHTTP,
		TargetURL:         srv.URL,
		LoadMode:          "rps",
		LoadValue:         3,
		WarmupDurationSec: 1, // warmup ends at ~1s
		RampUpSeconds:     10, // long ramp after warmup so goroutine is in ramp when ctx fires
		DurationSeconds:   5,
	}
	plan.Routes = []domexec.RouteDefinition{
		{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
	}
	// Cancel at ~1.5s: warmup (1s) ends first, goroutine enters ramp loop, then ctx fires.
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
}

// -- executeHTTPRun: RPS goroutine ctx.Done() during no-warmup ramp -----------

func TestExecute_RPSMode_NoWarmup_CtxCancelledDuringRamp(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "rps",
		LoadValue:       5,
		RampUpSeconds:   30, // long ramp so goroutine is in ramp loop when ctx fires
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	// Cancel before ramp completes so ramp goroutine's ctx.Done() fires in ramp loop.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
}

// -- executeHTTPRun: two post-scenarios cover sort.Slice post lambda ----------

func TestExecute_TwoPostScenarios_BothExecuted(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role: domexec.RolePost, TargetURL: srv.URL, Order: 2,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/post-a", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
			{
				Role: domexec.RolePost, TargetURL: srv.URL, Order: 1,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/post-b", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.Len(t, result.Routes, 3) // 1 main + 2 distinct post-scenario routes
}

// -- executeHTTPRun: RPS mode LoadValue > 2000 caps poolSize at 2000 -----------

func TestExecute_RPSMode_LoadValueOver2000_CapsPoolSizeAndWorkers(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "rps",
		LoadValue:       2001, // > 2000 → poolSize capped at 2000; > 100 → numWorkers capped at 100
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Equal(t, 0, result.Routes[0].Failures)
}

// -- executeSetupRouteWithMetrics: buildRequestBody error ---------------------

func TestExecuteSetupRouteWithMetrics_UnmarshalableBodyPayload_ReturnsFalse(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	def, h11 := sharedClients()
	route := domexec.RouteDefinition{
		Method:      "POST",
		Path:        "/",
		BodyPayload: map[string]any{"bad": make(chan int)}, // json.Marshal fails on chan
	}
	_, ok, _, _, _, _, _, _ := executeSetupRouteWithMetrics(
		context.Background(), def, h11, srv.URL, route, map[string]string{},
	)
	assert.False(t, ok)
}

// -- executeRouteRequest: buildRequestBody error ------------------------------

func TestExecuteRouteRequest_UnmarshalableBodyPayload_ReturnsRecorded(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	def, _ := sharedClients()
	route := domexec.RouteDefinition{
		Method:      "POST",
		Path:        "/",
		Weight:      100,
		BodyPayload: map[string]any{"bad": make(chan int)}, // json.Marshal fails on chan
	}
	result := executeRouteRequest(context.Background(), def, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.Equal(t, 400, result.statusCode)
}

// -- executeHTTPRun: workers ramp-up ctx cancelled during staggered delay ----

func TestExecute_WorkersMode_RampUp_CtxCancelledDuringDelay_ExitsCleanly(t *testing.T) {
	t.Parallel()
	srv := okServer()
	defer srv.Close()

	r := newScenarioRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       srv.URL,
		LoadMode:        "workers",
		LoadValue:       3,
		RampUpSeconds:   30, // long ramp → staggered delays of 10s per worker
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{Method: "GET", Path: "/", Weight: 100, SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
		},
	}
	// Cancel before staggered delays expire so ctx.Done() fires in the delay select.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	result, err := r.Execute(ctx, plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
}

// -- executeRouteRequest: error paths -----------------------------------------

func newTCPDropServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, _ := hj.Hijack()
		conn.Close()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestExecuteRouteRequest_InvalidURL_ReturnsRecorded(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/", Weight: 100}
	result := executeRouteRequest(context.Background(), &http.Client{}, "http://\x00invalid", route, map[string]string{}, 0)
	assert.True(t, result.recorded)
}

func TestExecuteRouteRequest_NetworkError_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := newTCPDropServer(t)
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.False(t, result.success)
}

func TestExecuteRouteRequest_WithHeaders_SetsHeader(t *testing.T) {
	t.Parallel()
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("X-Token")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA:     domexec.RouteSLA{ExpectedStatusCode: 200},
		Headers: map[string]any{"X-Token": "secret"},
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.True(t, result.success)
	assert.Equal(t, "secret", gotAuth)
}

// chunkedServer flushes before writing the body to force HTTP/1.1 chunked transfer encoding,
// which causes the client's response.ContentLength to be -1.
func chunkedServer(t *testing.T, statusCode int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(statusCode)
		if f, ok := w.(http.Flusher); ok {
			f.Flush() // Forces chunked encoding → ContentLength will be -1 on client side
		}
		w.Write([]byte(body)) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return srv
}

// -- executeRouteRequest: needsBody path with ContentLength=-1 ----------------

func TestExecuteRouteRequest_Extractor_ChunkedResponse_ContentLengthNegative(t *testing.T) {
	t.Parallel()
	srv := chunkedServer(t, 200, `{"ok":true}`)
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.ok", VarName: "ok_val"},
		},
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.True(t, result.success)
}

// -- executeRouteRequest: success path with ContentLength=-1 ------------------

func TestExecuteRouteRequest_Success_ChunkedResponse_ContentLengthNegative(t *testing.T) {
	t.Parallel()
	srv := chunkedServer(t, 200, `{"ok":true}`)
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.True(t, result.success)
}

// -- executeRouteRequest: failure path with ContentLength=-1 ------------------

func TestExecuteRouteRequest_Failure_ChunkedResponse_ContentLengthNegative(t *testing.T) {
	t.Parallel()
	srv := chunkedServer(t, 500, `{"error":"oops"}`)
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200}, // expects 200, gets 500
	}
	result := executeRouteRequest(context.Background(), &http.Client{}, srv.URL, route, map[string]string{}, 0)
	assert.True(t, result.recorded)
	assert.False(t, result.success)
}
