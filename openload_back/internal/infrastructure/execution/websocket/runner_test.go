package websocket

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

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

	acc.recordMessage(route, 100.0, true, 200, 256, 1)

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

// Helper types for testing

type errTest struct {
	msg string
}

func (e *errTest) Error() string {
	return e.msg
}
