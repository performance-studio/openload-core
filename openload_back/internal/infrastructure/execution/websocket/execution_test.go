package websocket

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// newTestRunner builds a Runner suitable for unit tests.
func newTestRunner() *Runner {
	return New(infraexec.NewProgressRegistry())
}

func jsonServer(payload any) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(payload)
	}))
}

// -- executeScenarioRoute -----------------------------------------------------

func TestExecuteScenarioRoute_HTTPMethod_RecordsMessage(t *testing.T) {
	t.Parallel()
	srv := jsonServer(map[string]any{"ok": true})
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, 1, result.Routes[0].Requests)
}

func TestExecuteScenarioRoute_POSTMethod_RecordsMessage(t *testing.T) {
	t.Parallel()
	srv := jsonServer(map[string]any{"created": true})
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method:      "POST",
		Path:        "/items",
		BodyPayload: map[string]any{"name": "test"},
		SLA:         domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, 1, result.Routes[0].Requests)
}

// -- executeScenarioHTTPRoute -------------------------------------------------

func TestExecuteScenarioHTTPRoute_SuccessfulRequest(t *testing.T) {
	t.Parallel()
	srv := jsonServer(map[string]any{"status": "ok"})
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, 1, result.Routes[0].Requests)
	assert.Equal(t, 0, result.Routes[0].Failures) // 200 == ExpectedStatusCode → success
}

func TestExecuteScenarioHTTPRoute_NonSuccessStatus_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioHTTPRoute_InvalidURL_RecordsFailure(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	// Bad URL — buildRouteURL will fail or the request will fail.
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/test",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, "http://127.0.0.1:0", testWorker()) // port 0 - connection refused

	result := acc.toResult()
	// Should record one failed request (connection refused).
	require.Len(t, result.Routes, 1)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioHTTPRoute_WithStaticHeader(t *testing.T) {
	t.Parallel()
	var gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("Authorization")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method:  "GET",
		Path:    "/",
		Headers: map[string]any{"Authorization": "Bearer static-token"},
		SLA:     domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

	assert.Equal(t, "Bearer static-token", gotToken)
}

func TestExecuteScenarioRoute_WSMethod_DispatchesToWS(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "ws-dispatch"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeScenarioRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes, "WS route should be recorded via executeScenarioRoute")
}

func TestExecuteScenarioHTTPRoute_WithBodyTemplate_SendsBody(t *testing.T) {
	t.Parallel()
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method:       "POST",
		Path:         "/",
		BodyTemplate: `{"name":"Alice"}`,
		BodyParams:   []domexec.BodyParam{},
		SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
	}
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

	assert.Contains(t, string(gotBody), "Alice")
}

// -- executeVU ----------------------------------------------------------------

func TestExecuteVU_PreScenarioHTTP_RecordsRequests(t *testing.T) {
	t.Parallel()
	srv := jsonServer(map[string]any{"token": "tok123"})
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	plan := domexec.Plan{
		TargetURL: srv.URL,
		Routes:    []domexec.RouteDefinition{}, // no WS routes; VU exits without looping
		Scenarios: []domexec.Scenario{
			{
				Role:      "pre",
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/auth", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1, testWorker())

	result := acc.toResult()
	require.Len(t, result.Routes, 1, "pre-scenario route should be recorded")
	assert.Equal(t, 1, result.Routes[0].Requests)
}

func TestExecuteVU_PostScenarioHTTP_RecordsRequests(t *testing.T) {
	t.Parallel()
	var postCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cleanup" {
			postCalled = true
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	plan := domexec.Plan{
		TargetURL: srv.URL,
		Routes:    []domexec.RouteDefinition{},
		Scenarios: []domexec.Scenario{
			{
				Role:      "post",
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/cleanup", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1, testWorker())

	assert.True(t, postCalled, "post-scenario cleanup route should have been called")
}

func TestExecuteVU_NoScenarios_ExitsCleanly(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	plan := domexec.Plan{
		TargetURL: "http://example.com",
		Routes:    []domexec.RouteDefinition{},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1, testWorker()) // should return immediately with no routes

	result := acc.toResult()
	assert.Len(t, result.Routes, 0)
}

// -- executeWebSocketRun ------------------------------------------------------

func TestExecuteWebSocketRun_HTTPScenariosOnly_ReturnsCompleted(t *testing.T) {
	srv := jsonServer(map[string]any{"ok": true})
	defer srv.Close()

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "ws-run-http-only",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		LoadValue:       1,
		Routes:          []domexec.RouteDefinition{},
		Scenarios: []domexec.Scenario{
			{
				Role:      "pre",
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/setup", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
		WebSocketFailurePercentage: 5,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestExecuteWebSocketRun_MultipleWorkers_AllComplete(t *testing.T) {
	srv := jsonServer(map[string]any{"ok": true})
	defer srv.Close()

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "ws-run-multi",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		LoadValue:       2, // 2 workers
		Routes:          []domexec.RouteDefinition{},
		WebSocketFailurePercentage: 5,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

// -- Execute (top-level) ------------------------------------------------------

func TestExecute_WrongKind_ReturnsError(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	plan := domexec.Plan{Kind: "http"} // wrong kind for WS runner
	_, err := r.Execute(context.Background(), plan)
	assert.Error(t, err)
}

func TestExecute_WebSocketKind_WithHTTPScenariosOnly_ReturnsResult(t *testing.T) {
	srv := jsonServer(map[string]any{"ping": "pong"})
	defer srv.Close()

	r := newTestRunner()
	plan := domexec.Plan{
		Kind:            domexec.KindWebSocket,
		RunID:           "exec-test-1",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		LoadValue:       1,
		Routes:          []domexec.RouteDefinition{},
		Scenarios: []domexec.Scenario{
			{
				Role:      "pre",
				TargetURL: srv.URL,
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
		WebSocketFailurePercentage: 5,
	}

	result, err := r.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

// -- regression: no false 1006 in multi-VU run at test end -------------------

// TestExecuteWebSocketRun_MultiWorker_NoFalse1006AtTestEnd is an integration
// regression test for the N-1-second 1006 spike.
//
// An echo server responds to every message immediately, so all reads succeed
// during the run. At the end of the 2-second duration the run context fires;
// after the ctxWithReadDeadline fix, readCtx inherits the cancellation and the
// ctx.Err() guard returns wsLoopDone without recording any failure. With 5 VUs
// there is enough timing pressure to expose the race that existed before the fix.
func TestExecuteWebSocketRun_MultiWorker_NoFalse1006AtTestEnd(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "regression-no-false-1006",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       5, // 5 concurrent VUs for timing pressure
		Routes: []domexec.RouteDefinition{
			{
				Method:            "WS",
				Path:              "/",
				ReadTimeoutMS:     500,
				MessageIntervalMS: 50,
				BodyPayload:       map[string]any{"text_body": "ping"},
			},
		},
		WebSocketFailurePercentage: 100, // don't let failure-% change the status
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)

	for _, rr := range result.Routes {
		assert.Equal(t, 0, rr.Failures,
			"route %s %s: no false 1006 failures should appear at test end", rr.Method, rr.Path)
	}
}
