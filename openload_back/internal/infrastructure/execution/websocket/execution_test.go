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

func TestExecuteWebSocketRun_GETMainRoute_ExecutesAsWebSocket(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "ws-run-get-main-route",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		LoadValue:       1,
		Routes: []domexec.RouteDefinition{{
			Method:            "GET",
			Path:              "/",
			ReadTimeoutMS:     500,
			MessageIntervalMS: 10,
			BodyPayload:       map[string]any{"text_body": "ping"},
		}},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Equal(t, "WS", result.Routes[0].Method)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Greater(t, result.Routes[0].HandshakeCount, 0)
	assert.Greater(t, result.Routes[0].MessageCount, 0)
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

// TestExecuteWebSocketRun_HoldConnection_PassiveRoute_NoReconnectChurn verifies
// the "hold to end" mode: a passive route (no outbound message) with
// HoldConnection set must dial once per VU and hold the idle connection open for
// the whole run instead of reconnecting every read window. The acceptance
// criterion is total ≈ N (one handshake per VU), zero idle failures, and no
// per-idle-cycle message records inflating the count.
func TestExecuteWebSocketRun_HoldConnection_PassiveRoute_NoReconnectChurn(t *testing.T) {
	srv := newPassiveWSServer(t)

	const numVUs = 4
	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "hold-connection-passive",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       numVUs,
		Routes: []domexec.RouteDefinition{
			{
				Method:         "WS",
				Path:           "/",
				ReadTimeoutMS:  200, // short read window that WOULD churn without hold
				HoldConnection: true,
				// No BodyPayload → passive route.
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)

	rr := result.Routes[0]
	// One handshake per VU, held for the whole run — not N×(duration/readTimeout).
	assert.Equal(t, numVUs, rr.Requests, "held passive route should record exactly one handshake per VU")
	assert.Equal(t, numVUs, rr.HandshakeCount, "each held connection counts once")
	assert.Equal(t, 0, rr.MessageCount, "idle held connection should record no messages")
	assert.Equal(t, 0, rr.Failures, "idle read on a held connection must not be a failure")
}

// TestExecuteWebSocketRun_HoldConnection_LiveFramesStillRecorded verifies that a
// held connection which *does* receive server frames still records those frames
// as messages (so validators keep working) — hold mode only suppresses the idle
// reconnect, it does not drop real inbound traffic.
func TestExecuteWebSocketRun_HoldConnection_LiveFramesStillRecorded(t *testing.T) {
	srv := newPushNThenPassiveServer(t, 3) // push 3 frames, then hold open

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "hold-connection-live",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       1,
		Routes: []domexec.RouteDefinition{
			{
				Method:         "WS",
				Path:           "/",
				ReadTimeoutMS:  200,
				HoldConnection: true,
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)

	rr := result.Routes[0]
	assert.Equal(t, 1, rr.HandshakeCount, "single held connection, one handshake")
	assert.Equal(t, 3, rr.MessageCount, "all pushed frames recorded on the held connection")
	assert.Equal(t, 0, rr.Failures, "pushed frames validate and holding to end is not a failure")
}

// TestExecuteWebSocketRun_HoldConnection_SendsConfiguredMessage verifies that
// hold mode still sends a configured payload (e.g. a subscribe frame) once and
// then holds the socket open — holding and sending are independent concerns, so
// hold mode does not suppress an intended outbound message.
func TestExecuteWebSocketRun_HoldConnection_SendsConfiguredMessage(t *testing.T) {
	srv, got := newExpectMessageThenHoldServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "hold-connection-send",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       1,
		Routes: []domexec.RouteDefinition{
			{
				Method:         "WS",
				Path:           "/",
				ReadTimeoutMS:  200,
				HoldConnection: true,
				BodyPayload:    map[string]any{"text_body": "subscribe"},
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)

	select {
	case msg := <-got:
		assert.Equal(t, "subscribe", msg, "hold mode must still send the configured payload")
	default:
		t.Fatal("server never received the configured message — hold mode wrongly suppressed the send")
	}

	require.Len(t, result.Routes, 1)
	rr := result.Routes[0]
	assert.Equal(t, 1, rr.HandshakeCount, "one held connection")
	assert.Equal(t, 0, rr.Failures, "send-once-then-hold to end is not a failure")
}

// TestExecuteWebSocketRun_HoldConnection_PeriodicSend verifies periodic
// send-while-holding: hold + a payload + message_interval_ms sends a message on
// each interval for the whole run over a single held connection (no reconnect),
// and idle reads between sends are not failures.
func TestExecuteWebSocketRun_HoldConnection_PeriodicSend(t *testing.T) {
	srv, count := newCountMessagesThenHoldServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "hold-connection-periodic",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       1,
		Routes: []domexec.RouteDefinition{
			{
				Method:            "WS",
				Path:              "/",
				ReadTimeoutMS:     100,
				MessageIntervalMS: 300, // send roughly every 300ms
				HoldConnection:    true,
				BodyPayload:       map[string]any{"text_body": "ping"},
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)

	// ~2s / 300ms ⇒ several messages; assert clearly-periodic (>=3) but tolerant.
	assert.GreaterOrEqual(t, count.Load(), int64(3), "hold+interval should keep sending on cadence")
	require.Len(t, result.Routes, 1)
	rr := result.Routes[0]
	assert.Equal(t, 1, rr.HandshakeCount, "periodic send holds a single connection — no reconnect churn")
	assert.Equal(t, 0, rr.Failures, "idle reads between periodic sends are not failures")
}

// TestExecuteWebSocketRun_HoldConnection_ReconnectsOnServerClose verifies that
// hold mode still reconnects on a *real* server close (here a 1008 policy
// violation), so a VU keeps trying to maintain its held connection for the whole
// run — hold only absorbs idle reads, not genuine disconnects.
func TestExecuteWebSocketRun_HoldConnection_ReconnectsOnServerClose(t *testing.T) {
	srv := newPolicyViolationServer(t) // closes every connection with 1008

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "hold-connection-reconnect",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       1,
		Routes: []domexec.RouteDefinition{
			{
				Method:         "WS",
				Path:           "/",
				ReadTimeoutMS:  200,
				HoldConnection: true,
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)

	rr := result.Routes[0]
	// The server closes each connection, so the VU must redial repeatedly
	// (throttled by backoff) rather than give up — more than one handshake.
	assert.GreaterOrEqual(t, rr.HandshakeCount, 2, "VU should reconnect on real server close to maintain load")
}

// ── Regression: composite sub-run PreHookVars clobber ───────────────────────
// See docs/BUG_composite_prehookvars_clobber.md. A composite run injects
// pre-hook vars into Plan.PreHookVars and leaves Plan.GlobalPreHook nil (the
// composite runner owns hook execution). The WS sub-runner must not overwrite
// that field with an empty result when it has no hook of its own to run.

func TestExecuteWebSocketRun_CompositeInjectedPreHookVars_ResolveInTextBody(t *testing.T) {
	srv, got := newExpectMessageThenHoldServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "composite-subrun-prehookvars",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       1,
		// GlobalPreHook is nil, as the composite runner strips it from sub-plans —
		// it already ran the hook itself and propagates the result via PreHookVars.
		PreHookVars: domexec.PreHookResult{"chat_ids": "chat-42"},
		Routes: []domexec.RouteDefinition{
			{
				Method:         "WS",
				Path:           "/",
				ReadTimeoutMS:  200,
				HoldConnection: true,
				BodyPayload:    map[string]any{"text_body": `{"type":"sendUserTyping","payload":{"chatId":"{{chat_ids}}"}}`},
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)

	select {
	case msg := <-got:
		assert.Equal(t, `{"type":"sendUserTyping","payload":{"chatId":"chat-42"}}`, msg,
			"composite-injected PreHookVars must resolve {{chat_ids}} — not be clobbered with an empty result")
	default:
		t.Fatal("server never received the configured message")
	}

	require.Len(t, result.Routes, 1)
	assert.Equal(t, 0, result.Routes[0].Failures)
}

func TestExecuteWebSocketRun_GlobalPreHookPresent_OverridesInjectedPreHookVars(t *testing.T) {
	srv, got := newExpectMessageThenHoldServer(t)

	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"chat_ids":"from-hook"}`))
	}))
	defer hookSrv.Close()

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "standalone-ws-global-prehook",
		TargetURL:       srv.URL,
		DurationSeconds: 2,
		LoadValue:       1,
		// A stale/irrelevant PreHookVars value must not survive when this runner
		// executes its own GlobalPreHook — the freshly-extracted value wins.
		PreHookVars: domexec.PreHookResult{"chat_ids": "stale-value"},
		GlobalPreHook: &domexec.GlobalHook{
			Routes: []domexec.RouteDefinition{
				{
					Method: "GET",
					Path:   "/",
					Extractors: []domexec.Extractor{
						{Source: "body", Rule: "$.chat_ids", VarName: "chat_ids"},
					},
				},
			},
			TimeoutSeconds: 5,
			TargetURL:      hookSrv.URL,
		},
		Routes: []domexec.RouteDefinition{
			{
				Method:         "WS",
				Path:           "/",
				ReadTimeoutMS:  200,
				HoldConnection: true,
				BodyPayload:    map[string]any{"text_body": "chat={{chat_ids}}"},
			},
		},
		WebSocketFailurePercentage: 100,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)

	select {
	case msg := <-got:
		assert.Equal(t, "chat=from-hook", msg, "this runner's own GlobalPreHook result must win over any pre-existing PreHookVars")
	default:
		t.Fatal("server never received the configured message")
	}

	require.Len(t, result.Routes, 1)
	assert.Equal(t, 0, result.Routes[0].Failures)
}
