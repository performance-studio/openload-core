package usecase

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"openload-backend/internal/entity"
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

	report, err := executeHTTPRun(entity.CreateRunRequest{
		Kind:        "http",
		TargetURL:   server.URL,
		LoadProfile: "smoke",
		LoadShape: entity.LoadShapeRequest{
			Workers:         1,
			RampUpSeconds:   1,
			DurationSeconds: 1,
		},
		Routes: []entity.RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SuccessCriteria: entity.RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P95LatencyMS:       1000,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("executeHTTPRun returned error: %v", err)
	}

	if report.TotalRequests == 0 {
		t.Fatal("expected requests to be recorded")
	}

	if report.Status != entity.RunStatusCompleted {
		t.Fatalf("status = %q, want %q", report.Status, entity.RunStatusCompleted)
	}

	if len(report.RequestStats) != 1 {
		t.Fatalf("request stats count = %d, want 1", len(report.RequestStats))
	}

	if len(report.History) == 0 {
		t.Fatal("expected history samples")
	}
}
