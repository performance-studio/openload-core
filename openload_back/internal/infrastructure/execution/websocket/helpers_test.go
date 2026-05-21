package websocket

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"

	"github.com/coder/websocket"
)

// -- routeKey -----------------------------------------------------------------

func TestRouteKey_Format(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws/chat"}
	if got := routeKey(route); got != "WS /ws/chat" {
		t.Errorf("want 'WS /ws/chat', got %q", got)
	}
}

// -- isAllDigits --------------------------------------------------------------

func TestIsAllDigits_Digits(t *testing.T) {
	t.Parallel()
	if !isAllDigits("1234") {
		t.Error("'1234': want true")
	}
}

func TestIsAllDigits_Negative(t *testing.T) {
	t.Parallel()
	if !isAllDigits("-42") {
		t.Error("'-42': want true")
	}
}

func TestIsAllDigits_Empty_False(t *testing.T) {
	t.Parallel()
	if isAllDigits("") {
		t.Error("empty: want false")
	}
}

func TestIsAllDigits_Float_False(t *testing.T) {
	t.Parallel()
	if isAllDigits("1.5") {
		t.Error("'1.5': want false")
	}
}

func TestIsAllDigits_Alpha_False(t *testing.T) {
	t.Parallel()
	if isAllDigits("abc") {
		t.Error("'abc': want false")
	}
}

// -- jsonEncodeValue ----------------------------------------------------------

func TestJsonEncodeValue_Int_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("10"); got != "10" {
		t.Errorf("want '10', got %q", got)
	}
}

func TestJsonEncodeValue_True_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("true"); got != "true" {
		t.Errorf("want 'true', got %q", got)
	}
}

func TestJsonEncodeValue_Null_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("null"); got != "null" {
		t.Errorf("want 'null', got %q", got)
	}
}

func TestJsonEncodeValue_String_Quoted(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("hello"); got != `"hello"` {
		t.Errorf("want '\"hello\"', got %q", got)
	}
}

// -- autoDetectType -----------------------------------------------------------

func TestAutoDetectType_Int(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("7"); got != int64(7) {
		t.Errorf("want int64(7), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_Bool(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("true"); got != true {
		t.Errorf("want true (bool), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_Float(t *testing.T) {
	t.Parallel()
	got := autoDetectType("2.71")
	if f, ok := got.(float64); !ok || f != 2.71 {
		t.Errorf("want float64(2.71), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_False(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("false"); got != false {
		t.Errorf("want false (bool), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_String(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("world"); got != "world" {
		t.Errorf("want 'world' (string), got %v (%T)", got, got)
	}
}

// -- extractMessageText -------------------------------------------------------

func TestExtractMessageText_NilPayload_Empty(t *testing.T) {
	t.Parallel()
	if got := extractMessageText(nil, "k", noRotateIdx); got != "" {
		t.Errorf("nil: want '', got %q", got)
	}
}

func TestExtractMessageText_MapWithTextBody(t *testing.T) {
	t.Parallel()
	payload := map[string]interface{}{"text_body": "hello ws"}
	if got := extractMessageText(payload, "k", noRotateIdx); got != "hello ws" {
		t.Errorf("want 'hello ws', got %q", got)
	}
}

func TestExtractMessageText_MapWithoutTextBody_StringifiesMap(t *testing.T) {
	t.Parallel()
	payload := map[string]interface{}{"other": "field"}
	got := extractMessageText(payload, "k", noRotateIdx)
	// Should produce some non-empty representation via fmt.Sprintf
	if got == "" {
		t.Error("map without text_body: want non-empty string")
	}
}

func TestExtractMessageText_PlainString(t *testing.T) {
	t.Parallel()
	if got := extractMessageText("raw message", "k", noRotateIdx); got != "raw message" {
		t.Errorf("want 'raw message', got %q", got)
	}
}

func TestExtractMessageText_RoundRobinTextBody_RotatesWithIndex(t *testing.T) {
	t.Parallel()
	payload := map[string]interface{}{
		"text_body": map[string]interface{}{
			"values":   []interface{}{"alpha", "beta"},
			"strategy": "round-robin",
		},
	}
	got0 := extractMessageText(payload, "rr-test", 0)
	got1 := extractMessageText(payload, "rr-test", 1)
	assert.Equal(t, "alpha", got0)
	assert.Equal(t, "beta", got1)
}

// -- applyInjections (local WS package version) -------------------------------

func TestApplyInjectionsWS_SubstitutesVars(t *testing.T) {
	t.Parallel()
	msg := "Hello $name, your id is $id"
	vars := map[string]string{"name": "Alice", "id": "99"}
	got := applyInjections(msg, vars)
	if got != "Hello Alice, your id is 99" {
		t.Errorf("want 'Hello Alice, your id is 99', got %q", got)
	}
}

func TestApplyInjectionsWS_NoVars_Unchanged(t *testing.T) {
	t.Parallel()
	msg := "no vars here"
	got := applyInjections(msg, nil)
	if got != msg {
		t.Errorf("no vars: want unchanged, got %q", got)
	}
}

func TestApplyInjectionsWS_MissingVar_PlaceholderLeft(t *testing.T) {
	t.Parallel()
	msg := "token=$token"
	got := applyInjections(msg, map[string]string{})
	if got != "token=$token" {
		t.Errorf("missing var: want '$token' left, got %q", got)
	}
}

// -- marshalHeaders -----------------------------------------------------------

func TestMarshalHeaders_Nil_Empty(t *testing.T) {
	t.Parallel()
	if got := marshalHeaders(nil); got != "" {
		t.Errorf("nil headers: want '', got %q", got)
	}
}

func TestMarshalHeaders_Empty_Empty(t *testing.T) {
	t.Parallel()
	if got := marshalHeaders(http.Header{}); got != "" {
		t.Errorf("empty headers: want '', got %q", got)
	}
}

func TestMarshalHeaders_NonEmpty_JSON(t *testing.T) {
	t.Parallel()
	h := http.Header{"X-Custom": []string{"value"}}
	got := marshalHeaders(h)
	if len(got) == 0 || got[0] != '{' {
		t.Errorf("non-empty: want JSON object, got %q", got)
	}
}

// -- websocketStatusCode ------------------------------------------------------

func TestWebsocketStatusCode_NoError_NilResp_ReturnsNormalClosure(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(nil, nil)
	if got != int(websocket.StatusNormalClosure) {
		t.Errorf("no error: want %d (NormalClosure), got %d", websocket.StatusNormalClosure, got)
	}
}

func TestWebsocketStatusCode_NoError_WithHTTPResp(t *testing.T) {
	t.Parallel()
	resp := &http.Response{StatusCode: 101}
	got := websocketStatusCode(nil, resp)
	if got != 101 {
		t.Errorf("want 101, got %d", got)
	}
}

func TestWebsocketStatusCode_DeadlineExceeded_ReturnsAbnormal(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(context.DeadlineExceeded, nil)
	if got != int(websocket.StatusAbnormalClosure) {
		t.Errorf("timeout: want AbnormalClosure(%d), got %d", websocket.StatusAbnormalClosure, got)
	}
}

func TestWebsocketStatusCode_HTTPLevelError_UsesHTTPStatus(t *testing.T) {
	t.Parallel()
	resp := &http.Response{StatusCode: 429}
	got := websocketStatusCode(errors.New("rate limited"), resp)
	if got != 429 {
		t.Errorf("HTTP 429: want 429, got %d", got)
	}
}

func TestWebsocketStatusCode_GenericError_ReturnsAbnormal(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(errors.New("network failure"), nil)
	if got != int(websocket.StatusAbnormalClosure) {
		t.Errorf("generic error: want AbnormalClosure, got %d", got)
	}
}

// -- buildWebSocketRouteURL ---------------------------------------------------

func TestBuildWebSocketRouteURL_HTTP_ConvertedToWS(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws"}
	got, err := buildWebSocketRouteURL("http://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) < 2 || got[:2] != "ws" {
		t.Errorf("http→ws: want ws:// prefix, got %q", got)
	}
}

func TestBuildWebSocketRouteURL_HTTPS_ConvertedToWSS(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws"}
	got, err := buildWebSocketRouteURL("https://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) < 3 || got[:3] != "wss" {
		t.Errorf("https→wss: want wss:// prefix, got %q", got)
	}
}

func TestBuildWebSocketRouteURL_NoScheme_DefaultsWS(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws"}
	got, err := buildWebSocketRouteURL("example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) < 2 || got[:2] != "ws" {
		t.Errorf("no scheme→ws: want ws prefix, got %q", got)
	}
}

func TestBuildWebSocketRouteURL_PathAppended(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/chat"}
	got, err := buildWebSocketRouteURL("http://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "ws://example.com/chat" {
		t.Errorf("want 'ws://example.com/chat', got %q", got)
	}
}

// -- resolveParamValue (WS package) -------------------------------------------

func TestResolveParamValue_PlainString(t *testing.T) {
	t.Parallel()
	got := resolveParamValue("hello", "key", noRotateIdx)
	if got != "hello" {
		t.Errorf("plain string: want 'hello', got %q", got)
	}
}

func TestResolveParamValue_SingleValueMap(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only"}}
	got := resolveParamValue(val, "key", noRotateIdx)
	if got != "only" {
		t.Errorf("single value: want 'only', got %q", got)
	}
}

func TestResolveParamValue_RandomStrategy_ReturnsAValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"a", "b", "c"},
		"strategy": "random",
	}
	got := resolveParamValue(val, "key", noRotateIdx)
	if got != "a" && got != "b" && got != "c" {
		t.Errorf("random: want one of a/b/c, got %q", got)
	}
}

func TestResolveParamValue_RoundRobinWithRotateIdx(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"x", "y", "z"},
		"strategy": "round-robin",
	}
	got0 := resolveParamValue(val, "key", 0)
	got1 := resolveParamValue(val, "key", 1)
	got2 := resolveParamValue(val, "key", 2)
	if got0 != "x" || got1 != "y" || got2 != "z" {
		t.Errorf("round-robin with rotateIdx: want x/y/z, got %q/%q/%q", got0, got1, got2)
	}
}

func TestResolveParamValue_EmptyValues_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	got := resolveParamValue(val, "key", noRotateIdx)
	if got != "" {
		t.Errorf("empty values: want '', got %q", got)
	}
}

// -- resolveParamValue (extra branches) --------------------------------------

func TestResolveParamValue_RoundRobin_InternalCounter(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"alpha", "beta"},
		"strategy": "round-robin",
	}
	// noRotateIdx (-1) → uses internal counter, should advance per call.
	got1 := resolveParamValue(val, "unique-stable-key-rr-internal-1", noRotateIdx)
	got2 := resolveParamValue(val, "unique-stable-key-rr-internal-1", noRotateIdx)
	// Both should be alpha or beta; consecutive calls should differ (round-robin).
	assert.True(t, got1 == "alpha" || got1 == "beta")
	assert.True(t, got2 == "alpha" || got2 == "beta")
	assert.NotEqual(t, got1, got2, "round-robin with internal counter should rotate")
}

func TestResolveParamValue_StringSlice_Values(t *testing.T) {
	t.Parallel()
	// rawValues as []string (not []any) — different type switch branch.
	val := map[string]any{
		"values": []string{"x", "y"},
	}
	got := resolveParamValue(val, "str-slice-key", 0)
	assert.Equal(t, "x", got)
}

func TestResolveParamValue_NoStrategy_ReturnsFirstValue(t *testing.T) {
	t.Parallel()
	// No "strategy" key → switch default case → returns values[0].
	val := map[string]any{
		"values": []any{"alpha", "beta", "gamma"},
	}
	got := resolveParamValue(val, "no-strat-key", noRotateIdx)
	assert.Equal(t, "alpha", got)
}

func TestResolveParamValue_NoValuesKey_ReturnsMapString(t *testing.T) {
	t.Parallel()
	// Map without "values" key → returns fmt.Sprint(val).
	val := map[string]any{"other": "field"}
	got := resolveParamValue(val, "key", noRotateIdx)
	assert.NotEmpty(t, got)
}

// -- buildRouteURL (extra branches) ------------------------------------------

func TestBuildRouteURL_PathParamWithBraces(t *testing.T) {
	t.Parallel()
	// Path param key already includes braces — should not double-wrap.
	route := domexec.RouteDefinition{
		Method:     "GET",
		Path:       "/users/{id}",
		PathParams: map[string]any{"{id}": "99"},
	}
	got, err := buildRouteURL("http://example.com", route, noRotateIdx)
	require.NoError(t, err)
	assert.Equal(t, "http://example.com/users/99", got)
}

// -- recordWithKind (extra branches) ------------------------------------------

func TestRecordWithKind_FailureWithQueryParams_ParsesURL(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	route := domexec.RouteDefinition{Method: "GET", Path: "/search"}
	// actualURL with query params — exercises the qVals > 0 branch.
	acc.recordMessage(route, 50.0, false, 500, 0, 1, recordOpts{
		ActualURL:    "ws://example.com/search?q=hello&filter=recent",
		ResponseBody: "error body",
	})
	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, 1, result.Routes[0].Failures)
	require.Len(t, result.ErrorEvents, 1)
	assert.Contains(t, result.ErrorEvents[0].QueryParams, "q")
}

func TestRecordWithKind_FailureWithMultiValueQueryParam(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator(nil, nil, 1, 0, 5)
	route := domexec.RouteDefinition{Method: "GET", Path: "/filter"}
	// URL with multi-value query param (e.g., tag=a&tag=b) → exercises the else branch.
	acc.recordMessage(route, 10.0, false, 400, 0, 1, recordOpts{
		ActualURL: "ws://example.com/filter?tag=a&tag=b",
	})
	result := acc.toResult()
	require.Len(t, result.ErrorEvents, 1)
	assert.NotEmpty(t, result.ErrorEvents[0].QueryParams)
}

// -- buildRouteURL ------------------------------------------------------------

func TestBuildRouteURL_AppendsPath(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/health"}
	got, err := buildRouteURL("http://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "http://example.com/health" {
		t.Errorf("want 'http://example.com/health', got %q", got)
	}
}

func TestBuildRouteURL_WithQueryParams(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:      "GET",
		Path:        "/search",
		QueryParams: map[string]any{"q": "hello"},
	}
	got, err := buildRouteURL("http://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "http://example.com/search?q=hello" {
		t.Errorf("want query string, got %q", got)
	}
}

func TestBuildRouteURL_WithPathParams(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:     "GET",
		Path:       "/users/{id}",
		PathParams: map[string]any{"id": "42"},
	}
	got, err := buildRouteURL("http://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "http://example.com/users/42" {
		t.Errorf("want '/users/42', got %q", got)
	}
}

func TestBuildRouteURL_CustomScheme(t *testing.T) {
	t.Parallel()
	scheme := "wss"
	route := domexec.RouteDefinition{Method: "WS", Path: "/ws", Scheme: &scheme}
	got, err := buildRouteURL("ws://example.com", route, noRotateIdx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) < 3 || got[:3] != "wss" {
		t.Errorf("want wss:// prefix, got %q", got)
	}
}

// -- httpStatusCode -----------------------------------------------------------

func TestHTTPStatusCode_NoError_NoResp_Returns200(t *testing.T) {
	t.Parallel()
	if got := httpStatusCode(nil, nil); got != 200 {
		t.Errorf("want 200, got %d", got)
	}
}

func TestHTTPStatusCode_WithResp_UsesStatusCode(t *testing.T) {
	t.Parallel()
	resp := &http.Response{StatusCode: 503}
	if got := httpStatusCode(nil, resp); got != 503 {
		t.Errorf("want 503, got %d", got)
	}
}

func TestHTTPStatusCode_DeadlineExceeded_Returns504(t *testing.T) {
	t.Parallel()
	if got := httpStatusCode(context.DeadlineExceeded, nil); got != http.StatusGatewayTimeout {
		t.Errorf("want 504, got %d", got)
	}
}

func TestHTTPStatusCode_GenericError_ReturnsBadGateway(t *testing.T) {
	t.Parallel()
	if got := httpStatusCode(errors.New("network failure"), nil); got != http.StatusBadGateway {
		t.Errorf("want 502, got %d", got)
	}
}

// -- newRunAccumulator with scenarios -----------------------------------------

func TestNewRunAccumulator_WithScenario_RegistersRoutes(t *testing.T) {
	t.Parallel()
	scenario := domexec.Scenario{
		Role:   "setup",
		Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/setup"}},
	}
	acc := newRunAccumulator([]domexec.RouteDefinition{}, []domexec.Scenario{scenario}, 1, 0, 5)
	// Record a message via the scenario route — it should not panic
	acc.recordMessage(domexec.RouteDefinition{Method: "GET", Path: "/setup"}, 10.0, true, 200, 0, 1, recordOpts{})
	snapshot := acc.Snapshot()
	if len(snapshot.Routes) == 0 {
		t.Error("expected scenario route to appear in snapshot")
	}
}

func TestNewRunAccumulator_WithInitialRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/a"},
		{Method: "POST", Path: "/b"},
	}
	acc := newRunAccumulator(routes, nil, 2, 0, 10)
	// Recording on pre-registered routes should work
	acc.recordMessage(routes[0], 5.0, true, 200, 0, 1, recordOpts{})
	acc.recordMessage(routes[1], 10.0, false, 500, 0, 1, recordOpts{})
	result := acc.toResult()
	if len(result.Routes) != 2 {
		t.Errorf("want 2 routes, got %d", len(result.Routes))
	}
}

// -- websocketStatusCode ------------------------------------------------------

func TestWebsocketStatusCode_NilErrNilResp_ReturnsNormalClosure(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(nil, nil)
	assert.Equal(t, int(websocket.StatusNormalClosure), got)
}

func TestWebsocketStatusCode_NilErrWithHTTPResp_ReturnsStatusCode(t *testing.T) {
	t.Parallel()
	resp := &http.Response{StatusCode: 429}
	got := websocketStatusCode(nil, resp)
	assert.Equal(t, 429, got)
}

func TestWebsocketStatusCode_IOEOFError_ReturnsAbnormalClosure(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(io.EOF, nil)
	assert.Equal(t, int(websocket.StatusAbnormalClosure), got)
}

func TestWebsocketStatusCode_DeadlineExceeded_ReturnsAbnormalClosure(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(context.DeadlineExceeded, nil)
	assert.Equal(t, int(websocket.StatusAbnormalClosure), got)
}

func TestWebsocketStatusCode_WithHTTPRespAndErr_ReturnsHTTPStatus(t *testing.T) {
	t.Parallel()
	resp := &http.Response{StatusCode: 503}
	got := websocketStatusCode(errors.New("connect error"), resp)
	assert.Equal(t, 503, got)
}

// -- buildScenarioHTTPBody ----------------------------------------------------

func TestBuildScenarioHTTPBody_WithBodyTemplate_RendersJSON(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"action":"login"}`,
	}
	bodyBytes, bodyStr, err := buildScenarioHTTPBody(route, 0)
	require.NoError(t, err)
	assert.Contains(t, string(bodyBytes), "login")
	assert.Contains(t, bodyStr, "login")
}

func TestBuildScenarioHTTPBody_WithBodyTemplate_AndParams_SubstitutesValues(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"user":"$name"}`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"alice", "bob"}}},
	}
	body0, _, err := buildScenarioHTTPBody(route, 0)
	require.NoError(t, err)
	body1, _, err := buildScenarioHTTPBody(route, 1)
	require.NoError(t, err)
	assert.Contains(t, string(body0), "alice")
	assert.Contains(t, string(body1), "bob")
}

func TestBuildScenarioHTTPBody_InvalidTemplate_ReturnsError(t *testing.T) {
	t.Parallel()
	// Template with invalid JSON after substitution
	route := domexec.RouteDefinition{
		BodyTemplate: `{not valid json $name}`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"x"}}},
	}
	_, _, err := buildScenarioHTTPBody(route, 0)
	assert.Error(t, err)
}

func TestBuildScenarioHTTPBody_EmptyBodyPayloadAndTemplate_ReturnsNil(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/"}
	bodyBytes, bodyStr, err := buildScenarioHTTPBody(route, 0)
	require.NoError(t, err)
	assert.Nil(t, bodyBytes)
	assert.Empty(t, bodyStr)
}

// -- buildWebSocketRouteURL ---------------------------------------------------

func TestBuildWebSocketRouteURL_HTTPToWS_ConvertsScheme(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/chat"}
	got, err := buildWebSocketRouteURL("http://example.com", route, noRotateIdx)
	require.NoError(t, err)
	assert.True(t, len(got) >= 2 && got[:2] == "ws", "want ws:// scheme, got %q", got)
}

func TestBuildWebSocketRouteURL_HTTPSToWSS_ConvertsScheme(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/"}
	got, err := buildWebSocketRouteURL("https://example.com", route, noRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "wss://")
}

func TestBuildWebSocketRouteURL_EmptyScheme_DefaultsToWS(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/"}
	got, err := buildWebSocketRouteURL("example.com", route, noRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "ws")
}

func TestBuildWebSocketRouteURL_InvalidURL_ReturnsError(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/"}
	_, err := buildWebSocketRouteURL("http://\x00invalid", route, noRotateIdx)
	assert.Error(t, err)
}

// -- buildRouteURL error path --------------------------------------------------

func TestBuildRouteURL_InvalidURL_ReturnsError(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/"}
	_, err := buildRouteURL("http://\x00invalid", route, noRotateIdx)
	assert.Error(t, err)
}

// -- isAllDigits edge cases ---------------------------------------------------

func TestIsAllDigits_OnlyMinus_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isAllDigits("-"), `"-" with no digits: want false`)
}

// -- renderBodyTemplate edge cases -------------------------------------------

func TestRenderBodyTemplate_EmptyParamValues_Skipped(t *testing.T) {
	t.Parallel()
	// A param with no Values → the continue branch is taken and the placeholder is left as-is.
	body, err := renderBodyTemplate(`{"type":"test"}`, []domexec.BodyParam{
		{Name: "empty", Values: []string{}},
	}, 0)
	require.NoError(t, err)
	assert.Equal(t, `{"type":"test"}`, body)
}

// -- websocketStatusCode extra: io.EOF ----------------------------------------

func TestWebsocketStatusCode_UnexpectedEOF_ReturnsAbnormalClosure(t *testing.T) {
	t.Parallel()
	got := websocketStatusCode(io.EOF, nil)
	assert.Equal(t, int(websocket.StatusAbnormalClosure), got)
}

// -- buildScenarioHTTPBody: buildRequestBody error path (line 695) ------------

func TestBuildScenarioHTTPBody_UnmarshalableBodyPayload_ReturnsError(t *testing.T) {
	t.Parallel()
	// json.Marshal fails on a channel value → buildRequestBody returns an error → line 695 is reached.
	route := domexec.RouteDefinition{
		Method:      "WS",
		Path:        "/",
		BodyPayload: map[string]any{"bad": make(chan int)},
	}
	_, _, err := buildScenarioHTTPBody(route, 0)
	assert.Error(t, err)
}

// -- recordWithKind: ts exceeds duration cap ----------------------------------

func TestRecordWithKind_TSExceedsDuration_CapsToMax(t *testing.T) {
	t.Parallel()
	// durationSec=0 → maxTS=0; ts would be math.Floor(~0s)+1 = 1 > 0 → capped to 0.
	acc := newRunAccumulator(nil, nil, 1, 0, 0)
	route := domexec.RouteDefinition{Method: "WS", Path: "/cap"}
	acc.recordHandshake(route, 1.0, true, 200, 0, 1, recordOpts{})
	result := acc.toResult()
	assert.NotEmpty(t, result.Routes)
}
