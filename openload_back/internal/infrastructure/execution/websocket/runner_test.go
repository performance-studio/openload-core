package websocket

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"

	"github.com/coder/websocket"
)

// TestRenderBodyTemplate validates template rendering with parameter substitution.
func TestRenderBodyTemplate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		template  string
		params    []domexec.BodyParam
		iteration int
		wantBody  string
		wantErr   bool
	}{
		{
			name:     "no params - valid JSON",
			template: `{"type":"hello"}`,
			params:   []domexec.BodyParam{},
			wantBody: `{"type":"hello"}`,
		},
		{
			name:     "single param substitution",
			template: `{"user":"$name"}`,
			params: []domexec.BodyParam{
				{Name: "name", Values: []string{"alice", "bob", "charlie"}},
			},
			iteration: 0,
			wantBody:  `{"user":"alice"}`,
		},
		{
			name:     "param round-robin across iterations",
			template: `{"user":"$name"}`,
			params: []domexec.BodyParam{
				{Name: "name", Values: []string{"alice", "bob"}},
			},
			iteration: 2, // 2 % 2 = 0 â†’ alice
			wantBody:  `{"user":"alice"}`,
		},
		{
			name:     "multiple params",
			template: `{"user":"$user_id","token":"$token"}`,
			params: []domexec.BodyParam{
				{Name: "user_id", Values: []string{"123", "456"}},
				{Name: "token", Values: []string{"abc", "def"}},
			},
			iteration: 1,
			wantBody:  `{"user":"456","token":"def"}`,
		},
		{
			name:     "invalid JSON output",
			template: `{invalid json}`,
			params:   []domexec.BodyParam{},
			wantErr:  true,
		},
		{
			name:     "empty params - skip substitution",
			template: `{"data":"$user"}`,
			params: []domexec.BodyParam{
				{Name: "user", Values: []string{}}, // empty
			},
			wantBody: `{"data":"$user"}`, // no substitution
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := renderBodyTemplate(tt.template, tt.params, tt.iteration)
			if (err != nil) != tt.wantErr {
				t.Errorf("renderBodyTemplate() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got != tt.wantBody {
				t.Errorf("renderBodyTemplate() = %q, want %q", got, tt.wantBody)
			}
		})
	}
}

// TestHTTPStatusCodeMapping validates error â†’ HTTP status code mapping.
func TestHTTPStatusCodeMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		resp     *http.Response
		wantCode int
	}{
		{
			name:     "no error with response",
			err:      nil,
			resp:     &http.Response{StatusCode: 200},
			wantCode: 200,
		},
		{
			name:     "no error no response",
			err:      nil,
			resp:     nil,
			wantCode: 200,
		},
		{
			name:     "deadline exceeded â†’ 504",
			err:      context.DeadlineExceeded,
			resp:     nil,
			wantCode: 504,
		},
		{
			name:     "connection refused â†’ 502",
			err:      &errTest{msg: "connection refused"},
			resp:     nil,
			wantCode: 502,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := httpStatusCode(tt.err, tt.resp)
			if got != tt.wantCode {
				t.Errorf("httpStatusCode() = %d, want %d", got, tt.wantCode)
			}
		})
	}
}

// TestBuildScenarioHTTPBody validates scenario HTTP body construction.
func TestBuildScenarioHTTPBody(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		route       domexec.RouteDefinition
		wantBody    string
		wantReqBody string
		wantErr     bool
	}{
		{
			name: "template takes precedence over payload",
			route: domexec.RouteDefinition{
				BodyTemplate: `{"template":true}`,
				BodyPayload:  map[string]any{"payload": true},
				BodyParams:   []domexec.BodyParam{},
			},
			wantBody:    `{"template":true}`,
			wantReqBody: `{"template":true}`,
		},
		{
			name: "fallback to body payload",
			route: domexec.RouteDefinition{
				BodyTemplate: "",
				BodyPayload:  map[string]any{"key": "value"},
			},
			wantBody:    `{"key":"value"}`,
			wantReqBody: `{"key":"value"}`,
		},
		{
			name: "empty body",
			route: domexec.RouteDefinition{
				BodyTemplate: "",
				BodyPayload:  nil,
			},
			wantBody: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bodyBytes, reqBody, err := buildScenarioHTTPBody(tt.route, 0)
			if (err != nil) != tt.wantErr {
				t.Errorf("buildScenarioHTTPBody() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && string(bodyBytes) != tt.wantBody {
				t.Errorf("buildScenarioHTTPBody() body = %q, want %q", string(bodyBytes), tt.wantBody)
			}
			if err == nil && tt.wantReqBody != "" && reqBody != tt.wantReqBody {
				t.Errorf("buildScenarioHTTPBody() reqBody = %q, want %q", reqBody, tt.wantReqBody)
			}
		})
	}
}

// TestRouteAccumulatorNilInitialization validates that nil route accumulators are lazily created.
func TestRouteAccumulatorNilInitialization(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 1, 1)

	// Record a route not in initial list (dynamic route)
	route := domexec.RouteDefinition{
		Method: "WS",
		Path:   "/dynamic",
	}

	acc.recordMessage(route, 100.0, true, 200, 256, 1, recordOpts{})

	// Verify route accumulator was created
	snapshot := acc.Snapshot()
	if len(snapshot.Routes) != 1 {
		t.Fatalf("expected 1 route, got %d", len(snapshot.Routes))
	}

	if snapshot.Routes[0].Requests != 1 {
		t.Errorf("expected 1 request, got %d", snapshot.Routes[0].Requests)
	}
}

// TestWaitWithHardStop validates the graceful shutdown helper.
func TestWaitWithHardStop(t *testing.T) {
	t.Parallel()
	t.Run("waits until WaitGroup is done", func(t *testing.T) {
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			time.Sleep(50 * time.Millisecond)
			wg.Done()
		}()

		start := time.Now()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		waitWithHardStop(ctx, &wg, 5*time.Second)
		elapsed := time.Since(start)

		// Should complete quickly (< 200ms), not wait for grace timeout
		if elapsed > 500*time.Millisecond {
			t.Errorf("waitWithHardStop took %v, expected < 200ms", elapsed)
		}
	})

	t.Run("respects grace timeout when context is done", func(t *testing.T) {
		var wg sync.WaitGroup
		wg.Add(1)
		// goroutine never finishes (blocked)

		ctx, cancel := context.WithCancel(context.Background())
		cancel() // immediately cancel context

		start := time.Now()
		waitWithHardStop(ctx, &wg, 100*time.Millisecond)
		elapsed := time.Since(start)

		// Should wait ~grace timeout (100ms)
		if elapsed < 80*time.Millisecond || elapsed > 300*time.Millisecond {
			t.Errorf("waitWithHardStop took %v, expected ~100ms", elapsed)
		}
	})
}

// TestCloseAllConnections_NilPool validates that closeAllConnections handles a nil/empty pool.
func TestCloseAllConnections_NilPool(t *testing.T) {
	t.Parallel()
	// Should not panic on empty pool
	closeAllConnections(map[string]*websocket.Conn{})
	// Should not panic on nil map
	closeAllConnections(nil)
}

// TestCloseAllConnections_NilConnDoesNotPanic validates that nil entries in the pool are skipped.
func TestCloseAllConnections_NilConnDoesNotPanic(t *testing.T) {
	t.Parallel()
	pool := map[string]*websocket.Conn{
		"ws://example.com": nil,
	}
	// nil conn must be skipped without panicking
	closeAllConnections(pool)
}

// â”€â”€ applyWebSocketStatus â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestApplyWebSocketStatus_EmptyStatus_BecomesCompleted(t *testing.T) {
	t.Parallel()
	r := New(infraexec.NewProgressRegistry())
	result := &domexec.Result{}
	r.applyWebSocketStatus(result, 10)
	if result.Status != domanalytics.RunStatusCompleted {
		t.Errorf("want %q, got %q", domanalytics.RunStatusCompleted, result.Status)
	}
}

func TestApplyWebSocketStatus_ZeroRequests_Failed(t *testing.T) {
	t.Parallel()
	r := New(infraexec.NewProgressRegistry())
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 0, Failures: 0}},
	}
	r.applyWebSocketStatus(result, 10)
	if result.Status != domanalytics.RunStatusFailed {
		t.Errorf("want %q, got %q", domanalytics.RunStatusFailed, result.Status)
	}
}

func TestApplyWebSocketStatus_BelowThreshold_Completed(t *testing.T) {
	t.Parallel()
	r := New(infraexec.NewProgressRegistry())
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 5}}, // 5% failures, threshold 10%
	}
	r.applyWebSocketStatus(result, 10)
	if result.Status != domanalytics.RunStatusCompleted {
		t.Errorf("want %q, got %q", domanalytics.RunStatusCompleted, result.Status)
	}
}

func TestApplyWebSocketStatus_AboveThreshold_CompletedWithErrors(t *testing.T) {
	t.Parallel()
	r := New(infraexec.NewProgressRegistry())
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 20}}, // 20% failures, threshold 10%
	}
	r.applyWebSocketStatus(result, 10)
	if result.Status != domanalytics.RunStatusCompletedWithErrors {
		t.Errorf("want %q, got %q", domanalytics.RunStatusCompletedWithErrors, result.Status)
	}
}

func TestApplyWebSocketStatus_ExactlyAtThreshold_Completed(t *testing.T) {
	t.Parallel()
	r := New(infraexec.NewProgressRegistry())
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 10}}, // 10% failures = threshold, not strictly >
	}
	r.applyWebSocketStatus(result, 10)
	if result.Status != domanalytics.RunStatusCompleted {
		t.Errorf("want %q, got %q", domanalytics.RunStatusCompleted, result.Status)
	}
}

func TestApplyWebSocketStatus_NoRoutes_PreservesStatus(t *testing.T) {
	t.Parallel()
	r := New(infraexec.NewProgressRegistry())
	result := &domexec.Result{Status: domanalytics.RunStatusCompleted}
	r.applyWebSocketStatus(result, 10)
	if result.Status != domanalytics.RunStatusCompleted {
		t.Errorf("want %q, got %q", domanalytics.RunStatusCompleted, result.Status)
	}
}

// -- recordHandshake ----------------------------------------------------------

func TestRecordHandshake_CountsAsHandshake(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws"}
	acc.recordHandshake(route, 50.0, true, 101, 0, 1, recordOpts{})

	snapshot := acc.Snapshot()
	if len(snapshot.Routes) != 1 {
		t.Fatalf("expected 1 route, got %d", len(snapshot.Routes))
	}
	if snapshot.Routes[0].Requests != 1 {
		t.Errorf("handshake: want 1 request, got %d", snapshot.Routes[0].Requests)
	}
}

func TestRecordHandshake_FailureIncrement(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws"}
	acc.recordHandshake(route, 100.0, false, 0, 0, 1, recordOpts{})
	acc.recordHandshake(route, 100.0, true, 101, 0, 1, recordOpts{})

	snapshot := acc.Snapshot()
	if snapshot.Routes[0].Requests != 2 {
		t.Errorf("want 2 requests, got %d", snapshot.Routes[0].Requests)
	}
}

// -- toResult -----------------------------------------------------------------

func TestToResult_Empty_ReturnsCompleted(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 5)
	result := acc.toResult()
	if result.Status != domanalytics.RunStatusCompleted {
		t.Errorf("empty: want COMPLETED, got %q", result.Status)
	}
	if len(result.Routes) != 0 {
		t.Errorf("empty: want 0 routes, got %d", len(result.Routes))
	}
}

func TestToResult_WithRecordedRoute_IncludesStats(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/api"}
	acc.recordMessage(route, 42.0, true, 200, 512, 1, recordOpts{})

	result := acc.toResult()
	if len(result.Routes) != 1 {
		t.Fatalf("want 1 route, got %d", len(result.Routes))
	}
	if result.Routes[0].Requests != 1 {
		t.Errorf("want 1 request, got %d", result.Routes[0].Requests)
	}
	if result.Routes[0].Failures != 0 {
		t.Errorf("want 0 failures, got %d", result.Routes[0].Failures)
	}
}

func TestToResult_WithErrors_ReturnsCompletedWithErrors(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 5)
	acc.mu.Lock()
	acc.errors = append(acc.errors, domexec.ErrorEvent{StatusCode: 500})
	acc.mu.Unlock()

	result := acc.toResult()
	if result.Status != domanalytics.RunStatusCompletedWithErrors {
		t.Errorf("with errors: want COMPLETED_WITH_ERRORS, got %q", result.Status)
	}
}

func TestToResult_SLACheck_Passes(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 10)
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/fast",
		SLA: domexec.RouteSLA{P99LatencyMS: 1000},
	}
	// Record a fast response
	acc.recordMessage(route, 10.0, true, 200, 0, 1, recordOpts{})
	result := acc.toResult()
	if result.SLAPassed != 1 {
		t.Errorf("want SLAPassed=1, got %d", result.SLAPassed)
	}
}

func TestToResult_SLACheck_Fails(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{}, 1, 0, 10)
	route := domexec.RouteDefinition{
		Method: "GET", Path: "/slow",
		SLA: domexec.RouteSLA{P99LatencyMS: 1},
	}
	// Record a slow response
	acc.recordMessage(route, 5000.0, true, 200, 0, 1, recordOpts{})
	result := acc.toResult()
	if result.SLAFailed != 1 {
		t.Errorf("want SLAFailed=1, got %d", result.SLAFailed)
	}
}

// -- resolveHeaderValue -------------------------------------------------------

func TestResolveHeaderValue_StringInput_ReturnsDirectly(t *testing.T) {
	t.Parallel()
	got := resolveHeaderValue("bearer token", "key", noRotateIdx)
	if got != "bearer token" {
		t.Errorf("want 'bearer token', got %q", got)
	}
}

func TestResolveHeaderValue_SingleValue_ReturnsIt(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only-value"}}
	got := resolveHeaderValue(val, "key", noRotateIdx)
	if got != "only-value" {
		t.Errorf("want 'only-value', got %q", got)
	}
}

func TestResolveHeaderValue_EmptyValues_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	got := resolveHeaderValue(val, "key", noRotateIdx)
	if got != "" {
		t.Errorf("want empty, got %q", got)
	}
}

func TestResolveHeaderValue_RandomStrategy_ReturnsValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"a", "b", "c"},
		"strategy": "random",
	}
	got := resolveHeaderValue(val, "key", noRotateIdx)
	if got != "a" && got != "b" && got != "c" {
		t.Errorf("random: want one of a/b/c, got %q", got)
	}
}

func TestResolveHeaderValue_RoundRobin_UsesRotateIdx(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"x", "y", "z"},
		"strategy": "round-robin",
	}
	got0 := resolveHeaderValue(val, "key", 0)
	got1 := resolveHeaderValue(val, "key", 1)
	got2 := resolveHeaderValue(val, "key", 2)
	if got0 != "x" || got1 != "y" || got2 != "z" {
		t.Errorf("round-robin: want x/y/z, got %q/%q/%q", got0, got1, got2)
	}
}

func TestResolveHeaderValue_NoValuesKey_ReturnsFormatted(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "field"}
	got := resolveHeaderValue(val, "key", noRotateIdx)
	if got == "" {
		t.Error("no values key: want non-empty, got empty")
	}
}

func TestResolveHeaderValue_StringSlice_Values(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []string{"hdr-a", "hdr-b"}}
	got := resolveHeaderValue(val, "hdr-str-slice-key", 0)
	assert.Equal(t, "hdr-a", got)
}

func TestResolveHeaderValue_RoundRobin_InternalCounter(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"token1", "token2"},
		"strategy": "round-robin",
	}
	got1 := resolveHeaderValue(val, "hdr-rr-internal-counter-unique", noRotateIdx)
	got2 := resolveHeaderValue(val, "hdr-rr-internal-counter-unique", noRotateIdx)
	assert.True(t, got1 == "token1" || got1 == "token2")
	assert.NotEqual(t, got1, got2, "round-robin internal counter should rotate")
}

// -- Snapshot with many errors ------------------------------------------------

func TestSnapshot_MoreThan100Errors_CapsAtRecentErrorsMax(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	route := domexec.RouteDefinition{Method: "GET", Path: "/err"}
	// Insert 110 errors directly to trigger the start = n - recentErrorsMax branch.
	acc.mu.Lock()
	for i := 0; i < 110; i++ {
		acc.errors = append(acc.errors, domexec.ErrorEvent{StatusCode: 500})
	}
	acc.mu.Unlock()

	snapshot := acc.Snapshot()
	assert.LessOrEqual(t, len(snapshot.RecentErrors), 100, "should cap recent errors at 100")
	_ = route
}

// -- ctxWithReadDeadline / ctxWithWriteDeadline --------------------------------

func TestCtxWithReadDeadline_SetsDeadline(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	readCtx, cancel := ctxWithReadDeadline(ctx, 5*time.Second)
	defer cancel()
	d, ok := readCtx.Deadline()
	if !ok {
		t.Fatal("expected deadline to be set")
	}
	if time.Until(d) > 6*time.Second || time.Until(d) < 4*time.Second {
		t.Errorf("deadline not approximately 5s away: %v", time.Until(d))
	}
}

func TestCtxWithReadDeadline_ParentDeadlineTakesPrecedence(t *testing.T) {
	t.Parallel()
	parentCtx, parentCancel := context.WithDeadline(context.Background(), time.Now().Add(1*time.Second))
	defer parentCancel()
	readCtx, cancel := ctxWithReadDeadline(parentCtx, 10*time.Second) // 10s > parent 1s
	defer cancel()
	d, ok := readCtx.Deadline()
	if !ok {
		t.Fatal("expected deadline to be set")
	}
	if time.Until(d) > 2*time.Second {
		t.Errorf("parent deadline should take precedence, got %v until deadline", time.Until(d))
	}
}

func TestCtxWithWriteDeadline_SetsDeadline(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	writeCtx, cancel := ctxWithWriteDeadline(ctx, 3000)
	defer cancel()
	_, ok := writeCtx.Deadline()
	if !ok {
		t.Fatal("expected deadline to be set")
	}
}

// Helper types for testing

type errTest struct {
	msg string
}

func (e *errTest) Error() string {
	return e.msg
}
