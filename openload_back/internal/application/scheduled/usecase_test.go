package scheduled

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildConfigJSON_ValidRoutes(t *testing.T) {
	t.Parallel()

	routes := json.RawMessage(`[{"method":"GET","path":"/health"}]`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, routes, nil)
	require.NoError(t, err, "expected no error for valid routes")
}

func TestBuildConfigJSON_InvalidRoutes_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidRoutes := json.RawMessage(`not valid json`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, invalidRoutes, nil)
	require.Error(t, err, "expected error for invalid routes JSON")
}

func TestBuildConfigJSON_InvalidScenarios_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidScenarios := json.RawMessage(`{bad json}`)
	_, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, invalidScenarios)
	require.Error(t, err, "expected error for invalid scenarios JSON")
}

func TestBuildConfigJSON_NoRoutesOrScenarios(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, nil)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	assert.NotContains(t, m, "routes", "routes key should be absent when routes is nil")
}

func TestBuildConfigJSON_WSFailurePercentage_Included(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 20, nil, nil)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	require.Contains(t, m, "ws_failure_percentage", "ws_failure_percentage key missing")
	assert.Equal(t, float64(20), m["ws_failure_percentage"])
}
