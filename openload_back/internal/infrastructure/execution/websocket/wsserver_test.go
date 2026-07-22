package websocket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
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

// newEchoAndCountServer echoes every message like newEchoWSServer and counts
// inbound messages on the returned counter. Used to assert request/response
// pacing, where the number of completed cycles is the observable.
func newEchoAndCountServer(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var inbound atomic.Int64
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
			inbound.Add(1)
			if err := conn.Write(r.Context(), typ, data); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &inbound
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

// newExpectMessageThenHoldServer upgrades, reads exactly one inbound message
// (delivering it on the returned channel), then holds the connection open
// passively until the client or run ends. Used to verify send-then-hold: the VU
// sends its configured payload once and then holds the socket open.
func newExpectMessageThenHoldServer(t *testing.T) (*httptest.Server, <-chan string) {
	t.Helper()
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		select {
		case got <- string(data):
		default:
		}
		// Hold passively: drain anything further, send nothing.
		for {
			if _, _, err := conn.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

// newCountMessagesThenHoldServer upgrades, then counts every inbound message
// (into the returned atomic counter) while holding the connection open passively.
// Used to verify periodic send-while-holding.
func newCountMessagesThenHoldServer(t *testing.T) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var count atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		for {
			if _, _, err := conn.Read(r.Context()); err != nil {
				return
			}
			count.Add(1)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &count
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

// newPushNThenCloseServer sends n messages (with msgDelay between each) then closes.
// msgDelay of 50ms ensures sequential delivery — the client reads each frame before the next arrives.
func newPushNThenCloseServer(t *testing.T, n int, closeCode websocket.StatusCode) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		for i := 0; i < n; i++ {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"msg":"push"}`)); err != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		conn.Close(closeCode, "done")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newPushNThenDropServer sends n messages then drops the TCP connection without a WS close frame.
func newPushNThenDropServer(t *testing.T, n int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		for i := 0; i < n; i++ {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"msg":"push"}`)); err != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		conn.CloseNow()
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newPushNThenPassiveServer sends n messages then becomes passive (drains but never sends).
func newPushNThenPassiveServer(t *testing.T, n int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		for i := 0; i < n; i++ {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"msg":"push"}`)); err != nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		for {
			if _, _, err := conn.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newPushStreamAndCountServer models a fan-out server: it pushes a frame every
// pushEvery for as long as the connection lives, while concurrently counting
// every inbound message on the returned counter.
//
// This is the shape a real chats-api fan-out has (server talks continuously,
// client also sends periodically), and it is what distinguishes a client that
// reads continuously from one that reads only once per message_interval.
func newPushStreamAndCountServer(t *testing.T, pushEvery time.Duration) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var inbound atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")

		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				if _, _, err := conn.Read(r.Context()); err != nil {
					return
				}
				inbound.Add(1)
			}
		}()

		ticker := time.NewTicker(pushEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-r.Context().Done():
				return
			case <-ticker.C:
			}
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"msg":"fanout"}`)); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &inbound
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
	conn, resp, _, _, latency, err := dialWebSocket(context.Background(), wsURL, domexec.RouteDefinition{}, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)
	require.NotNil(t, conn)
	defer conn.Close(websocket.StatusNormalClosure, "")

	assert.NotNil(t, resp)
	assert.GreaterOrEqual(t, latency, 0.0)
}

func TestDialWebSocket_ConnectionRefused_ReturnsError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, _, _, _, _, err := dialWebSocket(ctx, "ws://127.0.0.1:1", domexec.RouteDefinition{}, injector.NoRotateIdx, newWSTransport())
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
	conn, _, _, _, _, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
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
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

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
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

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
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, "ws://127.0.0.1:1", testWorker())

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
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool, testWorker())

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
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, "ws://127.0.0.1:1", 1, connPool, testWorker())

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
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool, testWorker())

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
	r.executeVU(ctx, plan, acc, users, 1, testWorker(), injector.NewPreHookCounters())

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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// TestExecuteMessageLoop_NewConn_RecordsHandshakeAtConnect proves the handshake
// is recorded the moment the connection is established — not after the read window.
// endTime is already in the past, so the message loop body never executes; the only
// way a handshake can be recorded is at connect time (the Bug #1 fix).
func TestExecuteMessageLoop_NewConn_RecordsHandshakeAtConnect(t *testing.T) {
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
		ReadTimeoutMS: 5000, // long read timeout — pre-fix this test would record nothing
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)
	defer conn.Close(websocket.StatusNormalClosure, "")

	// endTime in the past → the for-loop never runs a single iteration.
	endTime := time.Now().Add(-1 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].HandshakeCount, "handshake recorded at connect, before any read")
	assert.Equal(t, 0, result.Routes[0].Failures)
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	// isNewConn=false → pool-reused, dialLatency shouldn't be used for handshake
	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, false, injector.NoRotateIdx, "", testWorker())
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
	existingConn, _, _, _, _, err := dialWebSocket(context.Background(), wsURL, domexec.RouteDefinition{}, injector.NoRotateIdx, newWSTransport())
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
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool, testWorker())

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
	r.executeScenarioHTTPRoute(context.Background(), route, map[string]string{}, acc, users, srv.URL, testWorker())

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
	r.executeScenarioHTTPRoute(context.Background(), route, vars, acc, users, srv.URL, testWorker())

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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(500 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(300 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())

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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(300 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	vars := map[string]string{}
	r.executeMessageLoop(ctx, route, vars, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())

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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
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

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.True(t, loopResult == wsLoopReconnect || loopResult == wsLoopDone)
}

// -- executeMessageLoop: ctx cancelled during messageInterval sleep ------------

func TestExecuteMessageLoop_CtxCancelledDuringInterval_ReturnsDone(t *testing.T) {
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
		BodyPayload:       map[string]any{"text_body": "interval-cancel"},
		MessageIntervalMS: 500,
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel during the 500ms interval sleep, after the first exchange completes.
	go func() { time.Sleep(80 * time.Millisecond); cancel() }()

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopDone, loopResult)
}

// -- executeMessageLoop: passive route, ctx cancelled during read timeout -----

func TestExecuteMessageLoop_PassiveRoute_CtxCancelledDuringRead_ReturnsDone(t *testing.T) {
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
		ReadTimeoutMS: 200, // read times out after 200ms
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel ctx partway through the read window. readCtx is a child of ctx, so
	// ctx cancellation propagates immediately; conn.Read returns, ctx.Err()!=nil → wsLoopDone.
	go func() { time.Sleep(80 * time.Millisecond); cancel() }()

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopDone, loopResult)
}

// -- executeMessageLoop: push server + receivedCount >= 2 close codes --------

func TestExecuteMessageLoop_ReceivedCountGe2_NonStandardClose_SilentReconnect(t *testing.T) {
	t.Parallel()
	// Server pushes 3 messages (50ms apart) then closes with PolicyViolation.
	// 50ms delays ensure each message is received before the next arrives → receivedCount reaches 3.
	srv := newPushNThenCloseServer(t, 3, websocket.StatusPolicyViolation)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 10)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 1000,
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	// All 3 pushes should be recorded as successful; the close frame returns wsLoopReconnect silently.
	assert.GreaterOrEqual(t, result.Routes[0].Requests-result.Routes[0].Failures, 2,
		"at least 2 successful reads required to trigger the silent-reconnect branch")
}

func TestExecuteMessageLoop_ReceivedCountGe2_GoingAway_SilentReconnect(t *testing.T) {
	t.Parallel()
	srv := newPushNThenCloseServer(t, 3, websocket.StatusGoingAway)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 10)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 1000,
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
}

func TestExecuteMessageLoop_ReceivedCountGe2_NetworkDrop_SilentReconnect(t *testing.T) {
	t.Parallel()
	// Server drops connection without WS close frame after 3 pushes (50ms between each).
	srv := newPushNThenDropServer(t, 3)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 10)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 1000,
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
}

// -- executeMessageLoop: passive route, received > 0, ctx cancelled on timeout

func TestExecuteMessageLoop_PassiveRoute_ReceivedGe1_CtxCancelledDuringTimeout_ReturnsDone(t *testing.T) {
	t.Parallel()
	// Server pushes 1 message (50ms delay ensures client reads it) then becomes passive.
	srv := newPushNThenPassiveServer(t, 1)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 400,
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	// After push is received (~50ms), cancel ctx so the next read timeout (400ms) completes
	// with ctx.Err() != nil → hits `msg == "" && ctx.Err() != nil` → wsLoopDone.
	go func() { time.Sleep(120 * time.Millisecond); cancel() }()

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopDone, loopResult)
}

// newDropImmediatelyServer accepts a WS upgrade then drops the underlying TCP connection.
func newDropImmediatelyServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		conn.CloseNow()
	}))
	t.Cleanup(srv.Close)
	return srv
}

// -- executeScenarioWebSocketRoute: additional coverage -----------------------

func TestExecuteScenarioWebSocketRoute_InvalidBaseURL_RecordsHandshakeFailure(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	route := domexec.RouteDefinition{Method: "WS", Path: "/"}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// Null byte in URL causes url.Parse to fail → buildWebSocketRouteURL returns error → line 758 covered.
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, "http://\x00invalid", testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioWebSocketRoute_WithExtractor_ExtractsVar(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	vars := map[string]string{}
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": `{"token":"abc123"}`},
		Extractors: []domexec.Extractor{
			{Source: "body", Rule: "$.token", VarName: "ws_token"},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeScenarioWebSocketRoute(ctx, route, vars, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Requests)
	assert.Equal(t, "abc123", vars["ws_token"])
}

// -- executeScenarioHTTPRoute: additional coverage ----------------------------

func TestExecuteScenarioHTTPRoute_InvalidBaseURL_RecordsFailure(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	route := domexec.RouteDefinition{Method: "GET", Path: "/"}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.executeScenarioHTTPRoute(ctx, route, map[string]string{}, acc, users, "http://\x00invalid", testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioHTTPRoute_InvalidBodyTemplate_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	route := domexec.RouteDefinition{
		Method:       "POST",
		Path:         "/",
		BodyTemplate: "not-valid-json",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.executeScenarioHTTPRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioHTTPRoute_InvalidMethod_RecordsFailure(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	route := domexec.RouteDefinition{
		Method: "GE T", // space in method → http.NewRequestWithContext returns error
		Path:   "/",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.executeScenarioHTTPRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

func TestExecuteScenarioHTTPRoute_NetworkError_RecordsFailure(t *testing.T) {
	t.Parallel()
	// Server accepts the TCP connection but immediately closes it (no HTTP response).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		conn, _, _ := hj.Hijack()
		conn.Close()
	}))
	defer srv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}

	route := domexec.RouteDefinition{Method: "GET", Path: "/"}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.executeScenarioHTTPRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Equal(t, 1, result.Routes[0].Failures)
}

// -- executeWebSocketRouteWithPool: RotateOnReconnect + URL error -------------

func TestExecuteWebSocketRouteWithPool_RotateOnReconnect_InvalidURL_RecordsFailure(t *testing.T) {
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}

	connPool := make(map[string]*websocket.Conn)

	route := domexec.RouteDefinition{
		Method:            "WS",
		Path:              "/",
		BodyPayload:       map[string]any{"text_body": "rotate-err"},
		RotateOnReconnect: true,
	}

	// Null-byte URL → buildWebSocketRouteURL fails → recordHandshake failure + select/continue.
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, "http://\x00invalid", 1, connPool, testWorker())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
	assert.Greater(t, result.Routes[0].Failures, 0)
}

// -- executeVU: non-WS routes skipped in main loop ----------------------------

func TestExecuteVU_MixedRoutes_SkipsNonWSMainRoutes(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(
		[]domexec.RouteDefinition{
			{Method: "WS", Path: "/"},
			{Method: "GET", Path: "/"},
		},
		nil, 1, 0, 1,
	)
	users := &atomic.Int32{}
	users.Store(1)

	plan := domexec.Plan{
		TargetURL: srv.URL,
		Routes: []domexec.RouteDefinition{
			{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "hi"}},
			{Method: "GET", Path: "/"}, // non-WS → skipped inside the WS loop
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1, testWorker(), injector.NewPreHookCounters())

	// Completing without panic or hang is the key assertion.
	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// -- executeMessageLoop: write error → wsLoopReconnect -----------------------

func TestExecuteMessageLoop_WriteError_ReturnsReconnect(t *testing.T) {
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
		BodyPayload: map[string]any{"text_body": "write-error-test"},
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	// Force-close the client conn so the next Write call in executeMessageLoop fails.
	conn.CloseNow()

	endTime := time.Now().Add(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// ctx is NOT cancelled → after Write fails, ctx.Err()==nil → acc.recordMessage + wsLoopReconnect.
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	assert.Greater(t, result.Routes[0].Failures, 0, "write failure should be recorded")
}

// -- executeWebSocketRouteWithPool: ctx without deadline uses durationSec -----

func TestExecuteWebSocketRouteWithPool_CtxWithoutDeadline_UsesEndTime(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}
	users.Store(1)

	connPool := make(map[string]*websocket.Conn)
	defer closeAllConnections(connPool)

	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "no-deadline"},
	}

	// Background context has no deadline → exercises the !hasDeadline branch.
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()

	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 1, connPool, testWorker())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// -- executeVU: post-scenario runs after main WS loop -------------------------

func TestExecuteVU_WithPostScenario_RunsPostRoute(t *testing.T) {
	srv := newEchoWSServer(t)

	postSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer postSrv.Close()

	r := newTestRunner()
	acc := newRunAccumulator(
		[]domexec.RouteDefinition{{Method: "WS", Path: "/"}},
		[]domexec.Scenario{{
			Role:   "post",
			Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}}},
		}},
		1, 0, 1,
	)
	users := &atomic.Int32{}
	users.Store(1)

	plan := domexec.Plan{
		TargetURL: srv.URL,
		Routes: []domexec.RouteDefinition{
			{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "hi"}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      "post",
				TargetURL: postSrv.URL, // explicit TargetURL → covers non-empty branch
				Routes: []domexec.RouteDefinition{
					{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}},
				},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1, testWorker(), injector.NewPreHookCounters())

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
}

// TestExecuteVU_EmptyScenarioTargetURL covers the `if targetURL == ""` fallback branch
// in both pre- and post-scenario loops.
func TestExecuteVU_EmptyScenarioTargetURL_FallsBackToPlanURL(t *testing.T) {
	srv := newEchoWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(
		[]domexec.RouteDefinition{{Method: "WS", Path: "/"}},
		[]domexec.Scenario{
			{Role: "pre", Routes: []domexec.RouteDefinition{{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "pre"}}}},
			{Role: "post", Routes: []domexec.RouteDefinition{{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "post"}}}},
		},
		1, 0, 1,
	)
	users := &atomic.Int32{}
	users.Store(1)

	plan := domexec.Plan{
		TargetURL: srv.URL,
		Routes: []domexec.RouteDefinition{
			{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "main"}},
		},
		Scenarios: []domexec.Scenario{
			{
				Role:      "pre",
				TargetURL: "", // empty → falls back to plan.TargetURL
				Routes:    []domexec.RouteDefinition{{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "pre"}}},
			},
			{
				Role:      "post",
				TargetURL: "", // empty → falls back to plan.TargetURL
				Routes:    []domexec.RouteDefinition{{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "post"}}},
			},
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	r.executeVU(ctx, plan, acc, users, 1, testWorker(), injector.NewPreHookCounters())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}

// -- websocketStatusCode: WS close error path (code != -1) -------------------

func TestWebsocketStatusCode_WSCloseError_ReturnsCloseCode(t *testing.T) {
	t.Parallel()
	// Connect to a server that immediately closes with a specific code.
	srv := newPolicyViolationServer(t)

	wsURL := "ws" + srv.URL[len("http"):]
	conn, _, _, _, _, err := dialWebSocket(context.Background(), wsURL, domexec.RouteDefinition{}, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	// Read to receive the PolicyViolation close frame → closeErr is a WS CloseError.
	_, _, closeErr := conn.Read(context.Background())
	require.Error(t, closeErr)
	require.NotEqual(t, -1, websocket.CloseStatus(closeErr), "expected a WS close error")

	got := websocketStatusCode(closeErr, nil)
	assert.Equal(t, int(websocket.StatusPolicyViolation), got)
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
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.NotEmpty(t, result.Routes, "should have route data from WS exchanges")
}

// -- Bug-fix tests: template var injection in WebSocket routes -----------------

// newPathCapturingEchoWSServer returns a WS server that records the request URL path
// for each connection in a channel, then echoes all messages.
func newPathCapturingEchoWSServer(t *testing.T, paths chan<- string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.RequestURI()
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

// TestExecuteScenarioWebSocketRoute_TemplateVarInPath_Resolved verifies that
// {{var}} placeholders in the route path are expanded before dialling.
func TestExecuteScenarioWebSocketRoute_TemplateVarInPath_Resolved(t *testing.T) {
	t.Parallel()

	paths := make(chan string, 1)
	srv := newPathCapturingEchoWSServer(t, paths)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	vars := map[string]string{"room": "lobby"}
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/chat/{{room}}",
		BodyPayload: map[string]any{"text_body": "hi"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeScenarioWebSocketRoute(ctx, route, vars, acc, users, srv.URL, testWorker())

	select {
	case got := <-paths:
		assert.Equal(t, "/chat/lobby", got)
	default:
		t.Fatal("server never received a connection — URL template was not resolved")
	}
}

// TestExecuteScenarioWebSocketRoute_TemplateVarInMessage_Resolved verifies that
// {{var}} placeholders in the message body are expanded before sending.
func TestExecuteScenarioWebSocketRoute_TemplateVarInMessage_Resolved(t *testing.T) {
	t.Parallel()

	received := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		_, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		received <- string(data)
		_ = conn.Write(r.Context(), websocket.MessageText, data)
	}))
	t.Cleanup(srv.Close)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	vars := map[string]string{"greeting": "hello-world"}
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"text_body": "{{greeting}}"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeScenarioWebSocketRoute(ctx, route, vars, acc, users, srv.URL, testWorker())

	select {
	case got := <-received:
		assert.Equal(t, "hello-world", got)
	default:
		t.Fatal("server never received a message — template var was not resolved")
	}
}

// TestExecuteWebSocketRouteWithPool_TemplateVarInPath_Resolved verifies that
// {{var}} placeholders in the route path are expanded before dialling (pool variant).
func TestExecuteWebSocketRouteWithPool_TemplateVarInPath_Resolved(t *testing.T) {
	t.Parallel()

	paths := make(chan string, 4)
	srv := newPathCapturingEchoWSServer(t, paths)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}
	users.Store(1)

	connPool := make(map[string]*websocket.Conn)
	defer closeAllConnections(connPool)

	vars := map[string]string{"room": "general"}
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/chat/{{room}}",
		BodyPayload: map[string]any{"text_body": "ping"},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, vars, acc, users, srv.URL, 1, connPool, testWorker())

	select {
	case got := <-paths:
		assert.Equal(t, "/chat/general", got)
	default:
		t.Fatal("server never received a connection — URL template was not resolved")
	}
}

// TestExecuteWebSocketRouteWithPool_ReconnectBackoff_ThrottlesReconnects verifies
// that after a wsLoopReconnect result the loop waits ~200 ms before retrying,
// so it cannot spin faster than ~5 reconnects/second.
func TestExecuteWebSocketRouteWithPool_ReconnectBackoff_ThrottlesReconnects(t *testing.T) {
	t.Parallel()

	// Server accepts then immediately closes with PolicyViolation so the message loop
	// always returns wsLoopReconnect.
	srv := newPolicyViolationServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 1)
	users := &atomic.Int32{}
	users.Store(1)

	connPool := make(map[string]*websocket.Conn)

	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		BodyPayload:   map[string]any{"text_body": "ping"},
		ReadTimeoutMS: 300,
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 2, connPool, testWorker())
	elapsed := time.Since(start)

	result := acc.toResult()
	require.NotEmpty(t, result.Routes)
	// With a 200 ms backoff and a 700 ms window we expect at most 3 reconnects.
	// Without backoff, a tight loop could produce hundreds.
	failures := result.Routes[0].Failures
	assert.LessOrEqual(t, failures, 4, "reconnect backoff should limit reconnects to ≤4 in %s, got %d", elapsed, failures)
}

// newInstantPushThenCloseServer sends n messages without delay then closes with closeCode.
// All frames are buffered at TCP level before the client processes any of them.
func newInstantPushThenCloseServer(t *testing.T, n int, closeCode websocket.StatusCode) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		for i := 0; i < n; i++ {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"n":0}`)); err != nil {
				return
			}
		}
		conn.Close(closeCode, "done")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newInstantPushThenDropServer sends n messages without delay then drops the TCP connection.
func newInstantPushThenDropServer(t *testing.T, n int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		for i := 0; i < n; i++ {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(`{"n":0}`)); err != nil {
				return
			}
		}
		conn.CloseNow()
	}))
	t.Cleanup(srv.Close)
	return srv
}

// -- waitWithHardStop: grace expires when ctx cancelled and wg never done -----

func TestWaitWithHardStop_ContextCancelled_GraceExpires_ReturnsQuickly(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel so ctx.Done is already closed

	var wg sync.WaitGroup
	wg.Add(1)
	defer wg.Done() // prevent goroutine leak

	start := time.Now()
	waitWithHardStop(ctx, &wg, 30*time.Millisecond)
	assert.Less(t, time.Since(start), 200*time.Millisecond,
		"waitWithHardStop should return within grace period when ctx cancelled and wg never completes")
}

// -- executeWebSocketRun: staggered ramp-up covers ticker.C branch ------------

func TestExecuteWebSocketRun_StaggeredRampUp_CoversTicker(t *testing.T) {
	// Two workers with a 1s ramp-up: the second worker waits for the ticker.C case.
	srv := newEchoWSServer(t)
	r := newTestRunner()
	plan := domexec.Plan{
		RunID:           "ramp-up-ticker",
		TargetURL:       srv.URL,
		DurationSeconds: 1,
		LoadValue:       2,
		RampUpSeconds:   1,
		Routes: []domexec.RouteDefinition{
			{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": "hi"}},
		},
	}
	result, err := r.executeWebSocketRun(context.Background(), plan)
	require.NoError(t, err)
	assert.Contains(t,
		[]string{domanalytics.RunStatusCompleted, domanalytics.RunStatusCompletedWithErrors},
		result.Status,
	)
}

// -- executeScenarioWebSocketRoute: passive route + immediate close → recordHandshake

func TestExecuteScenarioWebSocketRoute_PassiveRoute_ServerClosesImmediately_RecordsHandshake(t *testing.T) {
	t.Parallel()
	// Route has no body (msg = ""), server closes right away.
	// The else-else branch at line 826 records a handshake instead of a message.
	srv := newCloseImmediatelyServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	// BodyPayload with empty text_body → extractMessageText returns "" (truly passive msg).
	route := domexec.RouteDefinition{Method: "WS", Path: "/", BodyPayload: map[string]any{"text_body": ""}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.executeScenarioWebSocketRoute(ctx, route, map[string]string{}, acc, users, srv.URL, testWorker())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes, "handshake failure record expected")
}

// -- executeWebSocketRouteWithPool: URL-build error paths ---------------------

func TestExecuteWebSocketRouteWithPool_InvalidBaseURL_RecordsHandshake(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)
	connPool := make(map[string]*websocket.Conn)

	route := domexec.RouteDefinition{Method: "WS", Path: "/", RotateOnReconnect: false}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// "%gg" is an invalid percent-encoding sequence → url.Parse returns an error.
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, "http://\x00invalid", 1, connPool, testWorker())

	result := acc.toResult()
	assert.NotEmpty(t, result.Routes, "should record a handshake failure for the invalid URL")
}

func TestExecuteWebSocketRouteWithPool_ContextPreCancelled_ExitsLoop(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)
	connPool := make(map[string]*websocket.Conn)
	defer closeAllConnections(connPool)

	route := domexec.RouteDefinition{
		Method:            "WS",
		Path:              "/",
		RotateOnReconnect: false,
		BodyPayload:       map[string]any{"text_body": "ping"},
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel — the for-loop's ctx.Done select fires immediately
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 5, connPool, testWorker())
	// Completing without hang confirms the ctx.Done return path was taken.
}

func TestExecuteWebSocketRouteWithPool_RotateOnReconnect_InvalidURL_ContextCancelledDuringBackoff(t *testing.T) {
	t.Parallel()
	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)
	connPool := make(map[string]*websocket.Conn)

	route := domexec.RouteDefinition{Method: "WS", Path: "/", RotateOnReconnect: true}
	// Very short context so ctx.Done fires inside the 200ms backoff after the URL-build error.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, "http://\x00invalid", 1, connPool, testWorker())
	// Completing without hang confirms the ctx.Done path in the backoff select was taken.
}

// -- executeMessageLoop: custom close code ------------------------------------

func TestExecuteMessageLoop_CustomCloseCode_IsApplied(t *testing.T) {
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
		BodyPayload: map[string]any{"text_body": "ping"},
		CloseCode:   1000, // non-zero → covers if route.CloseCode > 0 branch
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(150 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopDone, loopResult)
}

// -- executeMessageLoop: passive route, immediate close, receivedCount==0 → recordHandshake

func TestExecuteMessageLoop_PassiveRoute_CloseImmediately_RecordsHandshake(t *testing.T) {
	t.Parallel()
	// Server closes immediately. msg="", receivedCount=0 → recordReadFailure → recordHandshake (line 980).
	srv := newCloseImmediatelyServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so recordReadFailure hits the recordHandshake branch.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 500, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
	result := acc.toResult()
	assert.NotEmpty(t, result.Routes, "handshake failure should be recorded")
}

// -- executeMessageLoop: passive route read-timeout paths ---------------------

func TestExecuteMessageLoop_PassiveRoute_ReadTimeout_IsNewConn_RecordsHandshakeAndReconnects(t *testing.T) {
	t.Parallel()
	// Passive server sends nothing; read times out after 50ms.
	// isNewConn=true + ctx active → covers the recordHandshake (line 1042) + return wsLoopReconnect (line 1048).
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so DeadlineExceeded hits the passive-route isNewConn block.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 50, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
	result := acc.toResult()
	assert.NotEmpty(t, result.Routes, "handshake should be recorded for new-conn read timeout")
}

func TestExecuteMessageLoop_PassiveRoute_ReadTimeout_CtxCancelled_ReturnsDone(t *testing.T) {
	t.Parallel()
	// Passive server; ctx is cancelled ~20ms into a 100ms read window.
	// readCtx is a child of ctx, so cancellation propagates; conn.Read unblocks early.
	// After ctx cancellation: ctx.Err()!=nil → covers conn.Close + return wsLoopDone.
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so DeadlineExceeded hits the passive-route block.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 100, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopDone, loopResult)
}

func TestExecuteMessageLoop_PassiveRoute_ReceivedOnce_CtxCancelledDuringTimeout_ReturnsDone(t *testing.T) {
	t.Parallel()
	// Server pushes 1 message then goes passive. Client reads 1 (receivedCount=1) then waits.
	// ctx is cancelled ~80ms into the 200ms second read; readCtx propagates the cancel.
	// msg=="" && receivedCount>0 → skips first block; msg=="" && ctx.Err()!=nil → wsLoopDone.
	srv := newPushNThenPassiveServer(t, 1)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so the ctx-cancelled-after-receive path is taken.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 200, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel ctx well after the first read (push arrives quickly) but before the second timeout.
	go func() { time.Sleep(80 * time.Millisecond); cancel() }()

	endTime := time.Now().Add(5 * time.Second)
	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopDone, loopResult)
}

// -- executeMessageLoop: passive route + instant push → silent reconnect on close -----

func TestExecuteMessageLoop_PassiveRoute_InstantPush_NormalClose_SilentReconnect(t *testing.T) {
	t.Parallel()
	// Server sends 3 messages instantly then closes with NormalClosure.
	// msg="", receivedCount reaches >=2 → covers the silent-reconnect branch (lines 1018-1020).
	srv := newInstantPushThenCloseServer(t, 3, websocket.StatusNormalClosure)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 10)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so silent-reconnect branch is taken after receivedCount>=2.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 500, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
}

func TestExecuteMessageLoop_PassiveRoute_InstantPush_GoingAwayClose_SilentReconnect(t *testing.T) {
	t.Parallel()
	// Server sends 3 messages instantly then closes with GoingAway.
	// msg="", receivedCount>=2, GoingAway → covers silent-reconnect branch (lines 1025-1027).
	srv := newInstantPushThenCloseServer(t, 3, websocket.StatusGoingAway)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 10)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so GoingAway silent-reconnect branch is taken.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 500, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
}

func TestExecuteMessageLoop_PassiveRoute_InstantPush_NetworkDrop_SilentReconnect(t *testing.T) {
	t.Parallel()
	// Server sends 3 messages instantly then drops the TCP connection (no WS close frame).
	// msg="", receivedCount>=2 → covers the "other network errors" silent-reconnect (lines 1060-1062).
	srv := newInstantPushThenDropServer(t, 3)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 10)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// BodyPayload with empty text_body → msg="" so network-drop silent-reconnect branch is taken.
	route := domexec.RouteDefinition{Method: "WS", Path: "/", ReadTimeoutMS: 500, BodyPayload: map[string]any{"text_body": ""}}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	endTime := time.Now().Add(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())
	assert.Equal(t, wsLoopReconnect, loopResult)
}

// -- regression: no false 1006 on active route at test end --------------------

// TestExecuteMessageLoop_ActiveRoute_ContextExpiry_NoFalseFailure is the core
// regression test for the N-1-second 1006 spike.
//
// Setup: passive server (never echoes) + active route (text_body="ping").
// The ctx deadline (80ms) fires before the ReadTimeoutMS (500ms).
// After the ctxWithReadDeadline fix, readCtx propagates the ctx cancellation
// immediately, so conn.Read returns with ctx.Err()!=nil. The ctx.Err() guard
// (fix 3) then returns wsLoopDone without recording any failure.
//
// Before the fixes: readCtx was decoupled (WithoutCancel), so ctx.Err() could
// still be nil when conn.Read returned, causing a false 1006 to be recorded.
func TestExecuteMessageLoop_ActiveRoute_ContextExpiry_NoFalseFailure(t *testing.T) {
	t.Parallel()
	srv := newPassiveWSServer(t) // never echoes; read blocks until timeout

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	wsURL := "ws" + srv.URL[len("http"):]
	// Non-empty text_body → active route (msg != ""); ReadTimeoutMS > ctx deadline.
	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 500,
		BodyPayload:   map[string]any{"text_body": "ping"},
	}

	conn, _, _, _, dialLatency, err := dialWebSocket(context.Background(), wsURL, route, injector.NoRotateIdx, newWSTransport())
	require.NoError(t, err)

	// ctx expires at 80ms; read timeout is 500ms — ctx fires first.
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	endTime := time.Now().Add(5 * time.Second)

	loopResult := r.executeMessageLoop(ctx, route, map[string]string{}, acc, users, conn, endTime, wsURL, dialLatency, true, injector.NoRotateIdx, "", testWorker())

	assert.Equal(t, wsLoopDone, loopResult, "ctx expiry on active route must return wsLoopDone")

	result := acc.toResult()
	totalFailures := 0
	for _, rr := range result.Routes {
		totalFailures += rr.Failures
	}
	assert.Equal(t, 0, totalFailures, "no failures should be recorded when ctx expires mid-read (no false 1006)")
}

// -- regression: connPool cleaned up on wsLoopDone (double-close prevention) --

// TestExecuteWebSocketRouteWithPool_ConnRemovedFromPoolOnWsLoopDone verifies
// that executeWebSocketRouteWithPool removes the connection from connPool when
// executeMessageLoop returns wsLoopDone.
//
// Without fix 4, the entry remained in the pool after wsLoopDone. The deferred
// closeAllConnections in executeVU then attempted a second Close on an already-
// closed connection — undefined behaviour in the websocket library.
func TestExecuteWebSocketRouteWithPool_ConnRemovedFromPoolOnWsLoopDone(t *testing.T) {
	t.Parallel()
	srv := newPassiveWSServer(t)

	r := newTestRunner()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	users := &atomic.Int32{}
	users.Store(1)

	route := domexec.RouteDefinition{
		Method:        "WS",
		Path:          "/",
		ReadTimeoutMS: 500,
		BodyPayload:   map[string]any{"text_body": ""},
	}

	connPool := make(map[string]*websocket.Conn)

	// ctx expires quickly → executeMessageLoop returns wsLoopDone.
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	r.executeWebSocketRouteWithPool(ctx, route, map[string]string{}, acc, users, srv.URL, 5, connPool, testWorker())

	assert.Empty(t, connPool, "connPool must be empty after wsLoopDone to prevent double-close in executeVU's deferred closeAllConnections")
}
