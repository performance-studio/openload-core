package http

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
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
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   1,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SLA: domexec.RouteSLA{
					ExpectedStatusCode: 200,
					P99LatencyMS:       1000,
				},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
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

	if result.Status != domanalytics.RunStatusCompleted {
		t.Fatalf("status = %q, want %q", result.Status, domanalytics.RunStatusCompleted)
	}

	if len(result.History) == 0 {
		t.Fatal("expected history samples")
	}
}

// â”€â”€ networkStatusCode â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestNetworkStatusCode_Nil(t *testing.T) {
	t.Parallel()
	if got := networkStatusCode(nil); got != 0 {
		t.Errorf("nil error: want 0, got %d", got)
	}
}

func TestNetworkStatusCode_ConnectionRefused(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("dial tcp: connection refused")
	if got := networkStatusCode(err); got != 502 {
		t.Errorf("connection refused: want 502, got %d", got)
	}
}

func TestNetworkStatusCode_NoSuchHost(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("dial tcp: no such host")
	if got := networkStatusCode(err); got != 502 {
		t.Errorf("no such host: want 502, got %d", got)
	}
}

func TestNetworkStatusCode_Dial(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("dial tcp 127.0.0.1:9999: connect: connection refused")
	if got := networkStatusCode(err); got != 502 {
		t.Errorf("dial error: want 502, got %d", got)
	}
}

func TestNetworkStatusCode_Timeout(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("context deadline exceeded (Client.Timeout exceeded while awaiting headers)")
	if got := networkStatusCode(err); got != 504 {
		t.Errorf("timeout: want 504, got %d", got)
	}
}

func TestNetworkStatusCode_IOTimeout(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("read tcp: i/o timeout")
	if got := networkStatusCode(err); got != 504 {
		t.Errorf("i/o timeout: want 504, got %d", got)
	}
}

func TestNetworkStatusCode_UnknownError(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("some unexpected transport error")
	if got := networkStatusCode(err); got != 502 {
		t.Errorf("unknown error: want default 502, got %d", got)
	}
}

// â”€â”€ BodyTemplate raw-bytes fallback â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

// TestSetupRoute_BodyTemplate_JSONObject verifies that a JSON-object BodyTemplate
// is parsed into BodyPayload and sent as the request body.
func TestSetupRoute_BodyTemplate_JSONObject(t *testing.T) {
	t.Parallel()

	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:       "POST",
				Path:         "/",
				Weight:       100,
				BodyTemplate: `{"action":"login"}`,
				SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if !strings.Contains(receivedBody, "action") {
		t.Errorf("JSON-object body not sent: received %q", receivedBody)
	}
}

// TestSetupRoute_BodyTemplate_RawString verifies that a non-JSON-object BodyTemplate
// (plain string) is sent verbatim as the request body.
func TestSetupRoute_BodyTemplate_RawString(t *testing.T) {
	t.Parallel()

	rawBody := "grant_type=client_credentials&scope=read"
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:       "POST",
				Path:         "/",
				Weight:       100,
				BodyTemplate: rawBody,
				SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if receivedBody != rawBody {
		t.Errorf("raw body template: want %q, got %q", rawBody, receivedBody)
	}
}

// TestSetupRoute_BodyTemplate_JSONArray verifies that a JSON-array BodyTemplate
// is sent verbatim (not silently dropped) since it can't parse as a JSON object.
func TestSetupRoute_BodyTemplate_JSONArray(t *testing.T) {
	t.Parallel()

	arrayBody := `["item1","item2"]`
	var receivedBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method:       "POST",
				Path:         "/",
				Weight:       100,
				BodyTemplate: arrayBody,
				SLA:          domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	_, err := runner.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if receivedBody != arrayBody {
		t.Errorf("JSON array body: want %q, got %q", arrayBody, receivedBody)
	}
}

// TestResponseBodyCapturedOnFailure verifies that the server's error response body
// is captured in the error event when a request fails.
func TestResponseBodyCapturedOnFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
	}))
	defer server.Close()

	plan := domexec.Plan{
		Kind:            domexec.KindHTTP,
		TargetURL:       server.URL,
		LoadProfile:     "smoke",
		LoadMode:        domexec.LoadModeWorkers,
		LoadValue:       1,
		RampUpSeconds:   0,
		DurationSeconds: 1,
		Routes: []domexec.RouteDefinition{
			{
				Method: "GET",
				Path:   "/protected",
				Weight: 100,
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			},
		},
	}

	runner := New(infraexec.NewProgressRegistry())
	result, err := runner.Execute(context.Background(), plan)
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if len(result.ErrorEvents) == 0 {
		t.Fatal("expected at least one error event")
	}

	evt := result.ErrorEvents[0]
	if evt.StatusCode != http.StatusUnauthorized {
		t.Errorf("status code: want %d, got %d", http.StatusUnauthorized, evt.StatusCode)
	}
	if !strings.Contains(evt.ResponseBody, "invalid_token") {
		t.Errorf("response body not captured: got %q", evt.ResponseBody)
	}
}
