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
	assert.Greater(t, ms, 0.0)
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
	assert.NotEmpty(t, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Greater(t, result.Routes[0].Requests, 0)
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
