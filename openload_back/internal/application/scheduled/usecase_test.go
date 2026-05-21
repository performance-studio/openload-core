package scheduled

import (
	"encoding/json"
	"testing"
)

func TestBuildConfigJSON_ValidRoutes(t *testing.T) {
	t.Parallel()

	routes := json.RawMessage(`[{"method":"GET","path":"/health"}]`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, routes, nil)
	if err != nil {
		t.Fatalf("expected no error for valid routes, got: %v", err)
	}
}

func TestBuildConfigJSON_InvalidRoutes_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidRoutes := json.RawMessage(`not valid json`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, invalidRoutes, nil)
	if err == nil {
		t.Fatal("expected error for invalid routes JSON, got nil")
	}
}

func TestBuildConfigJSON_InvalidScenarios_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidScenarios := json.RawMessage(`{bad json}`)
	_, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, invalidScenarios)
	if err == nil {
		t.Fatal("expected error for invalid scenarios JSON, got nil")
	}
}

func TestBuildConfigJSON_NoRoutesOrScenarios(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if _, ok := m["routes"]; ok {
		t.Error("routes key should be absent when routes is nil")
	}
}

func TestBuildConfigJSON_WSFailurePercentage_Included(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 20, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	v, ok := m["ws_failure_percentage"]
	if !ok {
		t.Fatal("ws_failure_percentage key missing")
	}
	if v.(float64) != 20 {
		t.Errorf("ws_failure_percentage want 20, got %v", v)
	}
}
