package scheduled

import (
	"encoding/json"
	"testing"

	domscheduled "openload-backend/internal/domain/scheduled"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildConfigJSON_ValidRoutes(t *testing.T) {
	t.Parallel()

	routes := json.RawMessage(`[{"method":"GET","path":"/health"}]`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, routes, nil, nil, nil, nil)
	require.NoError(t, err, "expected no error for valid routes")
}

func TestBuildConfigJSON_InvalidRoutes_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidRoutes := json.RawMessage(`not valid json`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, invalidRoutes, nil, nil, nil, nil)
	require.Error(t, err, "expected error for invalid routes JSON")
}

func TestBuildConfigJSON_InvalidScenarios_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidScenarios := json.RawMessage(`{bad json}`)
	_, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, invalidScenarios, nil, nil, nil)
	require.Error(t, err, "expected error for invalid scenarios JSON")
}

func TestBuildConfigJSON_NoRoutesOrScenarios(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, nil, nil, nil, nil)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	assert.NotContains(t, m, "routes", "routes key should be absent when routes is nil")
}

func TestBuildConfigJSON_WSFailurePercentage_Included(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 20, nil, nil, nil, nil, nil)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	require.Contains(t, m, "ws_failure_percentage", "ws_failure_percentage key missing")
	assert.Equal(t, float64(20), m["ws_failure_percentage"])
}

func TestBuildConfigJSON_GlobalHooksAndSubRuns_Included(t *testing.T) {
	t.Parallel()

	globalPreHook := json.RawMessage(`{"target_url":"http://seed.example.com","routes":[{"method":"POST","path":"/seed","weight":1}]}`)
	globalPostHook := json.RawMessage(`{"target_url":"http://cleanup.example.com","routes":[{"method":"DELETE","path":"/cleanup","weight":1}]}`)
	subRuns := json.RawMessage(`[{"name":"ws","kind":"websocket","target_url":"ws://example.com","load_shape":{"load_value":1,"duration_seconds":10},"routes":[{"method":"WS","path":"/ws","weight":1}]}]`)

	data, err := buildConfigJSON(
		"composite",
		"test",
		"http://example.com",
		"smoke",
		"workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		"proj",
		"svc",
		0,
		nil,
		nil,
		globalPreHook,
		globalPostHook,
		subRuns,
	)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	require.Contains(t, m, "global_pre_hook")
	require.Contains(t, m, "global_post_hook")
	require.Contains(t, m, "sub_runs")
}

func TestEntityToResponse_PreservesGlobalHooksAndSubRuns(t *testing.T) {
	t.Parallel()

	sr := &domscheduled.ScheduledRun{
		ScheduledRunID: "sched_1",
		Name:           "scheduled composite",
		Kind:           "composite",
		ConfigJSON:     `{"global_pre_hook":{"target_url":"http://seed.example.com","routes":[{"method":"POST","path":"/seed","weight":1}]},"global_post_hook":{"target_url":"http://cleanup.example.com","routes":[{"method":"DELETE","path":"/cleanup","weight":1}]},"sub_runs":[{"name":"ws","kind":"websocket","routes":[{"method":"WS","path":"/ws","weight":1}]}],"ws_failure_percentage":9}`,
	}

	resp := entityToResponse(sr)
	require.NotNil(t, resp)
	require.NotEmpty(t, resp.GlobalPreHook)
	require.NotEmpty(t, resp.GlobalPostHook)
	require.Len(t, resp.SubRuns, 1)
	assert.Equal(t, 9, resp.WebSocketFailurePercentage)
	assert.Equal(t, "http://seed.example.com", resp.GlobalPreHook["target_url"])
	assert.Equal(t, "ws", resp.SubRuns[0]["name"])
}
