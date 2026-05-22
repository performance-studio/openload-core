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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)

	route := result.Routes[0]
	assert.NotZero(t, route.Requests, "expected requests to be recorded")
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.NotEmpty(t, result.History, "expected history samples")
}

func TestNetworkStatusCode_Nil(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 0, networkStatusCode(nil))
}

func TestNetworkStatusCode_ConnectionRefused(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, networkStatusCode(fmt.Errorf("dial tcp: connection refused")))
}

func TestNetworkStatusCode_NoSuchHost(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, networkStatusCode(fmt.Errorf("dial tcp: no such host")))
}

func TestNetworkStatusCode_Dial(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, networkStatusCode(fmt.Errorf("dial tcp 127.0.0.1:9999: connect: connection refused")))
}

func TestNetworkStatusCode_Timeout(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 504, networkStatusCode(fmt.Errorf("context deadline exceeded (Client.Timeout exceeded while awaiting headers)")))
}

func TestNetworkStatusCode_IOTimeout(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 504, networkStatusCode(fmt.Errorf("read tcp: i/o timeout")))
}

func TestNetworkStatusCode_UnknownError(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, networkStatusCode(fmt.Errorf("some unexpected transport error")))
}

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
	require.NoError(t, err)
	assert.Contains(t, receivedBody, "action")
}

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
	require.NoError(t, err)
	assert.Equal(t, rawBody, receivedBody)
}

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
	require.NoError(t, err)
	assert.Equal(t, arrayBody, receivedBody)
}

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
	require.NoError(t, err)
	require.NotEmpty(t, result.ErrorEvents, "expected at least one error event")

	evt := result.ErrorEvents[0]
	assert.Equal(t, http.StatusUnauthorized, evt.StatusCode)
	assert.True(t, strings.Contains(evt.ResponseBody, "invalid_token"), "response body not captured: got %q", evt.ResponseBody)
}
