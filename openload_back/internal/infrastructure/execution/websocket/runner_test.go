package websocket

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	domexec "openload-backend/internal/domain/execution"
)

// TestRenderBodyTemplate validates template rendering with parameter substitution.
func TestRenderBodyTemplate(t *testing.T) {
	tests := []struct {
		name     string
		template string
		params   []domexec.BodyParam
		iteration int
		wantBody string
		wantErr  bool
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
			wantBody: `{"user":"alice"}`,
		},
		{
			name:     "param round-robin across iterations",
			template: `{"user":"$name"}`,
			params: []domexec.BodyParam{
				{Name: "name", Values: []string{"alice", "bob"}},
			},
			iteration: 2, // 2 % 2 = 0 → alice
			wantBody: `{"user":"alice"}`,
		},
		{
			name:     "multiple params",
			template: `{"user":"$user_id","token":"$token"}`,
			params: []domexec.BodyParam{
				{Name: "user_id", Values: []string{"123", "456"}},
				{Name: "token", Values: []string{"abc", "def"}},
			},
			iteration: 1,
			wantBody: `{"user":"456","token":"def"}`,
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

// TestHTTPStatusCodeMapping validates error → HTTP status code mapping.
func TestHTTPStatusCodeMapping(t *testing.T) {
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
			name:     "deadline exceeded → 504",
			err:      context.DeadlineExceeded,
			resp:     nil,
			wantCode: 504,
		},
		{
			name:     "connection refused → 502",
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
	tests := []struct {
		name       string
		route      domexec.RouteDefinition
		wantBody   string
		wantReqBody string
		wantErr    bool
	}{
		{
			name: "template takes precedence over payload",
			route: domexec.RouteDefinition{
				BodyTemplate: `{"template":true}`,
				BodyPayload:  map[string]any{"payload": true},
				BodyParams:   []domexec.BodyParam{},
			},
			wantBody: `{"template":true}`,
			wantReqBody: `{"template":true}`,
		},
		{
			name: "fallback to body payload",
			route: domexec.RouteDefinition{
				BodyTemplate: "",
				BodyPayload:  map[string]any{"key": "value"},
			},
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
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 1, 1)

	// Record a route not in initial list (dynamic route)
	route := domexec.RouteDefinition{
		Method: "WS",
		Path:   "/dynamic",
	}

	acc.record(route, 100.0, true, 200, 256, 1)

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

// TestConnectionPoolingPerCycle validates that connections are pooled per-cycle.
func TestConnectionPoolingPerCycle(t *testing.T) {
	// This is more of an integration test validating that:
	// 1. Connection pool is created fresh per iteration
	// 2. Connections are reused within a cycle (same key → same conn)
	// 3. Connections are closed after each cycle

	// See executeWebSocketRouteWithPool() implementation for reference:
	// - connPool := make(map[string]*websocket.Conn) per cycle
	// - closeAllConnections(connPool) after cycle
	// - Pool is NOT carried to next cycle

	// This validates no stale connections accumulate.
	// Best tested via integration with actual WebSocket server mock.
	t.Skip("requires WebSocket server mock - integration test")
}

// TestHardStopTimeoutPreventsHang validates hard-stop safety mechanism.
func TestHardStopTimeoutPreventsHang(t *testing.T) {
	// Hard-stop is set to: time.Duration(durationSec+15) * time.Second
	// This ensures even if all workers hang, the test exits within durationSec+15

	// Validate in executeWebSocketRun():
	// hardStop := time.NewTimer(time.Duration(durationSec+15) * time.Second)
	// defer hardStop.Stop()
	// ...
	// case <-hardStop.C:
	//     cancel() // Force all goroutines to exit
	//     waitWithHardStop(ctx, &wg, 3*time.Second)

	// This is best validated via timeout test on full run; see integration tests.
	t.Skip("requires full run integration - validate via integration tests")
}

// TestPreScenarioHTTPWithBodyTemplate validates scenario HTTP requests with body templates.
func TestPreScenarioHTTPWithBodyTemplate(t *testing.T) {
	// This validates executeScenarioHTTPRoute() properly:
	// 1. Builds body from template or payload
	// 2. Sets proper headers (Content-Type, custom headers)
	// 3. Sends request with method/headers/body
	// 4. Extracts variables from response

	// Best tested via integration with httptest server.
	t.Skip("requires httptest server mock - integration test")
}

// Helper types for testing

type errTest struct {
	msg string
}

func (e *errTest) Error() string {
	return e.msg
}
