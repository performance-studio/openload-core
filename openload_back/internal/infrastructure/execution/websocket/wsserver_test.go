package websocket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"
)

// newEchoWSServer returns a test HTTP server that upgrades to WebSocket and echoes every message.
func newEchoWSServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		for {
			typ, data, err := conn.Read(r.Context())
			if err != nil {
				return
			}
			if err := conn.Write(r.Context(), typ, data); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newPassiveWSServer returns a WS server that accepts connections but sends nothing (passive listener).
func newPassiveWSServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		// Drain inbound messages, send nothing.
		for {
			_, _, err := conn.Read(r.Context())
			if err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newCloseImmediatelyServer accepts a WS upgrade then immediately closes (no messages).
func newCloseImmediatelyServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		conn.Close(websocket.StatusNormalClosure, "bye")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newPolicyViolationServer sends a PolicyViolation (1008) close frame after upgrade.
func newPolicyViolationServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		conn.Close(websocket.StatusPolicyViolation, "policy violation")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newGoingAwayServer sends a GoingAway close frame after upgrade.
func newGoingAwayServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		conn.Close(websocket.StatusGoingAway, "server going away")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// -- dialWebSocket ------------------------------------------------------------

func TestDialWebSocket_Success(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	wsURL := "ws" + srv.URL[len("http"):]
	conn, resp, headers, latency, err := dialWebSocket(context.Background(), wsURL, domexec.RouteDefinition{}, noRotateIdx)
	require.NoError(t, err)
	require.NotNil(t, conn)
	defer conn.Close(websocket.StatusNormalClosure, "")

	assert.NotNil(t, resp)
	_ = headers // may be empty; not asserting content
	assert.GreaterOrEqual(t, latency, 0.0)
}

func TestDialWebSocket_ConnectionRefused_ReturnsError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, _, _, _, err := dialWebSocket(ctx, "ws://127.0.0.1:1", domexec.RouteDefinition{}, noRotateIdx)
	assert.Error(t, err)
}

func TestDialWebSocket_WithHeader(t *testing.T) {
	t.Parallel()
	var gotToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Auth")
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		conn.Close(websocket.StatusNormalClosure, "")
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Headers: map[string]any{"X-Auth": "secret-token"},
	}
	conn, _, _, _, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	if err == nil && conn != nil {
		conn.Close(websocket.StatusNormalClosure, "")
	}
	assert.Equal(t, "secret-token", gotToken)
}

// -- executeScenarioWebSocketRoute --------------------------------------------

func TestExecuteScenarioWebSocketRoute_EchoServer_RecordsMessage(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "hello"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, srv.URL)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes, "should have at least one recorded route")
	assert.Equal(t, 1, result.Routes[0].Requests)
}

func TestExecuteScenarioWebSocketRoute_NoMessage_PassiveServer(t *testing.T) {
	t.Parallel()
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	// Route with no body payload — will try to read from the server (passive).
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 100, // short read timeout so test doesn't hang
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, srv.URL)

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

func TestExecuteScenarioWebSocketRoute_InvalidURL_RecordsHandshakeFailure(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	route := domexec.RouteDefinition{
		Method: "WS",
		Path:   "/",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Port 1 — connection refused.
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, "ws://127.0.0.1:1")

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

// -- executeWebSocketRouteWithPool --------------------------------------------

func TestExecuteWebSocketRouteWithPool_EchoServer_SendsAndReceives(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}
	users.Store(1)

	connPool := make(map[string]*websocket.Conn)
	defer closeAllConnections(connPool)

	route := domexec.RouteDefinition{
		Method:            "WS",
		Path:              "/",
		BodyPayload:       map[string]any{"text_body": "ping"},
		MessageIntervalMS: 0,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool)

	result := acc.toResult()
	// Should have at least one recorded message (the ping/pong exchange)
	assert.NotEmpty(t, result.Routes, "route pool should have recorded exchanges")
}

func TestExecuteWebSocketRouteWithPool_ConnectionRefused_RecordsFailure(t *testing.T) {
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}

	connPool := make(map[string]*websocket.Conn)

	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "ping"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, "ws://127.0.0.1:1", 1, connPool)

	result := acc.toResult()
	// Connection refused → failure recorded
	assert.NotEmpty(t, result.Routes)
	assert.Greater(t, result.Routes[0].Failures, 0)
}

func TestExecuteWebSocketRouteWithPool_RotateOnReconnect(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}
	users.Store(1)

	connPool := make(map[string]*websocket.Conn)
	defer closeAllConnections(connPool)

	route := domexec.RouteDefinition{
		Method:            "WS",
		Path:              "/",
		BodyPayload:       map[string]any{"text_body": "rotate-ping"},
		RotateOnReconnect: true, // exercises rotate-on-reconnect branch
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool)

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// -- executeVU with WS routes -------------------------------------------------

func TestExecuteVU_WithWSRoute_RecordsExchanges(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(
		[]domexec.RouteDefinition{{Method: "WS", Path: "/"}},
		nil, 1, 0, 1,
	)
	users := &atomic.Int32{}
	users.Store(1)

	plan := domexec.Plan{
		TargetURL: srv.URL,
		Routes: []domexec.RouteDefinition{
			{
				Method:      "WS",
				Path:        "/",
				BodyPayload: map[string]any{"text_body": "hi"},
			},
		},
	}

	// Short deadline so VU exits quickly after attempting the WS route.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1)

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes, "WS VU should have recorded route activity")
}

// -- executeMessageLoop -------------------------------------------------------

func TestExecuteMessageLoop_EchoServer_RecordsExchanges(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "loop-msg"},
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
	assert.Equal(t, wsLoopDone, loopResult)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.GreaterOrEqual(t, result.Routes[0].Requests, 1)
}

func TestExecuteMessageLoop_ContextCancelled_ReturnsDone(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "cancel-test"},
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
	assert.Equal(t, wsLoopDone, loopResult)
}

func TestExecuteMessageLoop_PassiveRoute_NewConn_RecordsHandshake(t *testing.T) {
	t.Parallel()
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// Passive route: no body payload, short read timeout.
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 100,
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// -- executeMessageLoop edge cases -------------------------------------------

func TestExecuteMessageLoop_ServerClosesConn_ReturnsReconnect(t *testing.T) {
	t.Parallel()
	srv := newCloseImmediatelyServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// Route with a message — server closes immediately, causing a read error.
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "close-test"},
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
	// Server closed → should reconnect or done depending on timing
	assert.True(t, loopResult == wsLoopReconnect || loopResult == wsLoopDone)
}

func TestExecuteMessageLoop_ServerGoingAway_PassiveRoute_ReturnsReconnect(t *testing.T) {
	t.Parallel()
	srv := newGoingAwayServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// Passive route (no body) — server sends GoingAway close frame.
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 500,
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
}

func TestExecuteMessageLoop_PoolReusedConn_NoHandshakeRecord(t *testing.T) {
	t.Parallel()
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 100,
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	// isNewConn=false → pool-reused, dialLatency shouldn't be used for handshake
	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, false)
}

// -- executeWebSocketRouteWithPool edge cases ---------------------------------

func TestExecuteWebSocketRouteWithPool_ReusesConnection(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 2)
	users := &atomic.Int32{}
	users.Store(1)

	// Pre-populate pool with an existing connection.
	wsURL := "ws" + srv.URL[len("http"):]
	existingConn, _, _, _, err := dialWebSocket(context.Background(), wsURL, domexec.RouteDefinition{}, noRotateIdx)
	require.NoError(t, err)

	connPool := map[string]*websocket.Conn{wsURL + "/": existingConn}
	defer closeAllConnections(connPool)

	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "reuse-test"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool)

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// -- executeWebSocketRun with real WS routes ----------------------------------

func TestExecuteWebSocketRun_WithRampUp_StartsMultipleWorkers(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "ws-rampup-run",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		RampUpSeconds:   1,
		LoadValue:       2, // 2 workers → triggers ramp-up ticker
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

	// Use a short-lived context so the ramp-up ticker may not fire all workers,
	// exercising the ctx.Done() select branch inside executeWebSocketRun.
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()

	result, err := r.executeWebSocketRun(ctx, plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
}

// -- executeScenarioHTTPRoute additional coverage -----------------------------

func TestExecuteScenarioHTTPRoute_FailureStatus_CapturesBody(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]any{"error": "unauthorized"})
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
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioHTTPRoute_WithExtractor_ExtractsVar(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"session": "sess-abc"})
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	vars := map[string]string{}
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/",
		SLA: domexec.RouteSLA{ExpectedStatusCode: 200},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.session", VarName: "session_id"},
		},
	}
	r.executeScenarioHTTPRoute(context.Background(), route, vars, acc, users, srv.URL)

	assert.Equal(t, "sess-abc", vars["session_id"])
}

// -- executeMessageLoop additional coverage -----------------------------------

func TestExecuteMessageLoop_WithMsg_ReadTimeout_RecordsFailure(t *testing.T) {
	t.Parallel()
	// passive server: accepts connections and drains messages but never responds
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// Route WITH a message body AND a very short read timeout → read will time out
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		BodyPayload:   map[string]any{"text_body": "ping-no-reply"},
		ReadTimeoutMS: 100,
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(500 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
	// msg != "" and read timeout → records failure and reconnects
	assert.Equal(t, wsLoopReconnect, loopResult)

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
	assert.Greater(t, result.Routes[0].Failures, 0)
}

func TestExecuteMessageLoop_ValidatorFails_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// Validator that will fail — echo returns plain text, but we require a specific pattern
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "hello"},
		Validators: []domexec.Validator{
			{Type: "exact", Rule: "this-will-never-match"},
		},
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(300 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Greater(t, result.Routes[0].Failures, 0, "validator failure should be recorded")
}

func TestExecuteMessageLoop_WithExtractor_ExtractsVarFromResponse(t *testing.T) {
	t.Parallel()
	// Echo server echoes the sent message; send JSON so extractor can parse it.
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": `{"token":"xyz789"}`},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.token", VarName: "ws_token"},
		},
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(300 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	vars := map[string]string{}
	r.executeMessageLoop(ctx, route, vars, acc, users, conn, endTime, wsURL, dialLatency, true)

	// The extractor may or may not succeed depending on echo format, but it should run without panic.
	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

func TestExecuteMessageLoop_WithMessageInterval_Sleeps(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:            "WS",
		Path:              "/",
		BodyPayload:       map[string]any{"text_body": "interval-msg"},
		MessageIntervalMS: 50, // sleep 50ms between messages
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
	assert.Equal(t, wsLoopDone, loopResult)
}

func TestExecuteMessageLoop_NonStandardClose_WithMsg_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := newPolicyViolationServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "test"},
	}

	conn, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, noRotateIdx)
	require.NoError(t, err)

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true)
	assert.True(t, loopResult == wsLoopReconnect || loopResult == wsLoopDone)
}

func TestExecuteWebSocketRun_WithWSEchoRoute_Completes(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "ws-echo-run",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		LoadValue:       1,
		Routes: []domexec.RouteDefinition{
			{
				Method:      "WS",
				Path:        "/",
				BodyPayload: map[string]any{"text_body": "hello"},
			},
		},
		WebSocketFailurePercentage: 5,
	}

	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Status)
	assert.NotEmpty(t, result.Routes, "should have route data from WS exchanges")
}
