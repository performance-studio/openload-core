package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	domexec "openload-backend/internal/domain/execution"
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
		Kind:            domexec.ProtocolHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		Workers:         1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SLA: domexec.RouteSLA{
					ExpectedStatusCode: 200,
					P95LatencyMS:       1000,
				},
			},
		},
	}

	runner := New()
	ctx := context.Background()
	result, err := runner.Execute(ctx, plan)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}

	if len(result.Routes) != 1 {
		t.Fatalf("expected 1 route result, got %d", len(result.Routes))
	}

	route := result.Routes[0]
	if route.Requests == 0 {
		t.Fatal("expected requests to be recorded")
	}

	if result.Status != "completed" {
		t.Fatalf("status = %q, want %q", result.Status, "completed")
	}

	if len(result.History) == 0 {
		t.Fatal("expected history samples")
	}
}
