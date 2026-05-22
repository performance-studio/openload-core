package http

import (
	"math/rand"
	"net/http"
	"strings"
	"testing"
	"time"

	domexec "openload-backend/internal/domain/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsAllDigits_Integer(t *testing.T) {
	t.Parallel()
	assert.True(t, isAllDigits("12345"))
}

func TestIsAllDigits_NegativeInteger(t *testing.T) {
	t.Parallel()
	assert.True(t, isAllDigits("-99"))
}

func TestIsAllDigits_Zero(t *testing.T) {
	t.Parallel()
	assert.True(t, isAllDigits("0"))
}

func TestIsAllDigits_Empty_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isAllDigits(""))
}

func TestIsAllDigits_JustMinus_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isAllDigits("-"))
}

func TestIsAllDigits_Float_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isAllDigits("3.14"))
}

func TestIsAllDigits_WithLetters_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, isAllDigits("12a3"))
}

func TestJsonEncodeValue_Integer_Passthrough(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "42", jsonEncodeValue("42"))
}

func TestJsonEncodeValue_NegativeInteger_Passthrough(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "-7", jsonEncodeValue("-7"))
}

func TestJsonEncodeValue_BoolTrue_Passthrough(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "true", jsonEncodeValue("true"))
}

func TestJsonEncodeValue_BoolFalse_Passthrough(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "false", jsonEncodeValue("false"))
}

func TestJsonEncodeValue_Null_Passthrough(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "null", jsonEncodeValue("null"))
}

func TestJsonEncodeValue_String_Quoted(t *testing.T) {
	t.Parallel()
	assert.Equal(t, `"hello"`, jsonEncodeValue("hello"))
}

func TestJsonEncodeValue_StringWithSpecialChars_Escaped(t *testing.T) {
	t.Parallel()
	assert.Equal(t, `"say \"hi\""`, jsonEncodeValue(`say "hi"`))
}

func TestAutoDetectType_Bool(t *testing.T) {
	t.Parallel()
	assert.Equal(t, true, autoDetectType("true"))
}

func TestAutoDetectType_BoolFalse(t *testing.T) {
	t.Parallel()
	assert.Equal(t, false, autoDetectType("false"))
}

func TestAutoDetectType_BoolCaseInsensitive(t *testing.T) {
	t.Parallel()
	assert.Equal(t, true, autoDetectType("TRUE"))
}

func TestAutoDetectType_Integer(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(99), autoDetectType("99"))
}

func TestAutoDetectType_NegativeInteger(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(-5), autoDetectType("-5"))
}

func TestAutoDetectType_Float(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(3.14), autoDetectType("3.14"))
}

func TestAutoDetectType_String(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "hello", autoDetectType("hello"))
}

func TestAutoDetectType_LeadingWhitespace_Trimmed(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(42), autoDetectType("  42  "))
}

func TestRouteKey(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/api/users"}
	assert.Equal(t, "GET /api/users", routeKey(route))
}

func TestRouteKeyWithRole_EmptyRole(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "POST", Path: "/login"}
	assert.Equal(t, "POST /login", routeKeyWithRole(route, ""))
}

func TestRouteKeyWithRole_WithRole(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/setup"}
	assert.Equal(t, "GET /setup [pre]", routeKeyWithRole(route, "pre"))
}

func TestWorkerStartDelay_SingleWorker_ZeroDelay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), workerStartDelay(0, 1, 10))
}

func TestWorkerStartDelay_NoRampUp_ZeroDelay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), workerStartDelay(2, 10, 0))
}

func TestWorkerStartDelay_FirstWorker_ZeroDelay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), workerStartDelay(0, 5, 10))
}

func TestWorkerStartDelay_SecondWorkerOf5_StaggeredDelay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 2*time.Second, workerStartDelay(1, 5, 10))
}

func TestWorkerStartDelay_LastWorkerOf5_FullRampDelay(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 8*time.Second, workerStartDelay(4, 5, 10))
}

func TestUsersAtSecond_SingleWorker_AlwaysOne(t *testing.T) {
	t.Parallel()
	for _, sec := range []int{0, 1, 5, 100} {
		assert.Equalf(t, 1, usersAtSecond(sec, 1, 10), "1 worker at sec %d", sec)
	}
}

func TestUsersAtSecond_NoRampUp_FullUsers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 10, usersAtSecond(1, 10, 0))
}

func TestUsersAtSecond_MidRamp(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5, usersAtSecond(5, 10, 10))
}

func TestUsersAtSecond_AtFullRamp_ReturnsMaxWorkers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 10, usersAtSecond(10, 10, 10))
}

func TestUsersAtSecond_BeyondRamp_Clamped(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 10, usersAtSecond(999, 10, 10))
}

func TestUsersAtSecond_AtSecondZero_AtLeastOne(t *testing.T) {
	t.Parallel()
	assert.GreaterOrEqual(t, usersAtSecond(0, 10, 10), 1)
}

func TestReservoirSample_FillPhase_Appends(t *testing.T) {
	t.Parallel()
	buf := []float64{}
	for i := 1; i <= 5; i++ {
		buf = reservoirSample(buf, float64(i), i, 5)
	}
	assert.Len(t, buf, 5)
}

func TestReservoirSample_OverflowPhase_NeverExceedsMaxSize(t *testing.T) {
	t.Parallel()
	const max = 10
	buf := make([]float64, 0, max)
	for i := 1; i <= 100; i++ {
		buf = reservoirSample(buf, float64(i), i, max)
	}
	assert.Len(t, buf, max)
}

func TestMarshalRequestHeaders_Empty_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	assert.Empty(t, marshalRequestHeaders(http.Header{}))
}

func TestMarshalRequestHeaders_NonEmpty_ReturnsJSON(t *testing.T) {
	t.Parallel()
	h := http.Header{"Content-Type": []string{"application/json"}}
	got := marshalRequestHeaders(h)
	assert.NotEmpty(t, got)
	assert.Equal(t, byte('{'), got[0], "want JSON object")
}

func TestApplyBodyParams_NoParams_RouteUnchanged(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyTemplate: `{"name": "$name"}`}
	got := applyBodyParams(route, 0)
	assert.Nil(t, got.BodyPayload)
}

func TestApplyBodyParams_NoTemplate_RouteUnchanged(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyParams: []domexec.BodyParam{{Name: "id", Values: []string{"1"}}},
	}
	got := applyBodyParams(route, 0)
	assert.Nil(t, got.BodyPayload)
}

func TestApplyBodyParams_SubstitutesParam(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"id": $id}`,
		BodyParams:   []domexec.BodyParam{{Name: "id", Values: []string{"42"}}},
	}
	got := applyBodyParams(route, 0)
	assert.NotNil(t, got.BodyPayload["id"])
}

func TestApplyBodyParams_RoundRobin(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"user": $name}`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"alice", "bob"}}},
	}
	name0, _ := applyBodyParams(route, 0).BodyPayload["user"].(string)
	name1, _ := applyBodyParams(route, 1).BodyPayload["user"].(string)
	name2, _ := applyBodyParams(route, 2).BodyPayload["user"].(string)
	assert.Equal(t, "alice", name0)
	assert.Equal(t, "bob", name1)
	assert.Equal(t, "alice", name2)
}

func TestWeightedRouteChooser_SingleRoute_AlwaysReturnsIt(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{{Method: "GET", Path: "/only", Weight: 1}}
	c := newWeightedRouteChooser(routes)
	for i := 0; i < 20; i++ {
		assert.Equal(t, "/only", c.Next().Path)
	}
}

func TestWeightedRouteChooser_EqualWeights_BothReturned(t *testing.T) {
	t.Parallel()
	rand.Seed(0) //nolint:staticcheck
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/a", Weight: 1},
		{Method: "GET", Path: "/b", Weight: 1},
	}
	c := newWeightedRouteChooser(routes)
	seen := map[string]int{}
	for i := 0; i < 200; i++ {
		seen[c.Next().Path]++
	}
	assert.NotEqual(t, 0, seen["/a"], "both routes should appear")
	assert.NotEqual(t, 0, seen["/b"], "both routes should appear")
}

func TestWeightedRouteChooser_ZeroWeightTreatedAsOne(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/a", Weight: 0},
		{Method: "GET", Path: "/b", Weight: 0},
	}
	c := newWeightedRouteChooser(routes)
	r := c.Next()
	assert.Contains(t, []string{"/a", "/b"}, r.Path)
}

func TestWeightedRouteChooser_HeavyWeight_DominatesDistribution(t *testing.T) {
	t.Parallel()
	rand.Seed(1) //nolint:staticcheck
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/heavy", Weight: 99},
		{Method: "GET", Path: "/light", Weight: 1},
	}
	c := newWeightedRouteChooser(routes)
	heavyCount := 0
	const n = 1000
	for i := 0; i < n; i++ {
		if c.Next().Path == "/heavy" {
			heavyCount++
		}
	}
	assert.GreaterOrEqual(t, heavyCount, n*90/100, "heavy weight 99:1 should dominate")
}

func TestBuildRouteURL_SimplePath(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/users"}
	got, err := buildRouteURL("http://example.com", route)
	require.NoError(t, err)
	assert.Equal(t, "http://example.com/users", got)
}

func TestBuildRouteURL_WithQueryParam_PlainValue(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:      "GET",
		Path:        "/search",
		QueryParams: map[string]any{"q": "hello"},
	}
	got, err := buildRouteURL("http://example.com", route)
	require.NoError(t, err)
	assert.Equal(t, "http://example.com/search?q=hello", got)
}

func TestBuildRouteURL_SchemeOverride(t *testing.T) {
	t.Parallel()
	scheme := "https"
	route := domexec.RouteDefinition{Method: "GET", Path: "/api", Scheme: &scheme}
	got, err := buildRouteURL("http://example.com", route)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(got, "https"), "scheme override: want https:// prefix, got %q", got)
}

func TestHTTPResolveParamValue_PlainString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "hello", resolveParamValue("hello", "key"))
}

func TestHTTPResolveParamValue_IntegerString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "42", resolveParamValue("42", "key"))
}

func TestHTTPResolveParamValue_SingleValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only"}}
	assert.Equal(t, "only", resolveParamValue(val, "key"))
}

func TestHTTPResolveParamValue_EmptyValues(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	assert.Empty(t, resolveParamValue(val, "key"))
}

func TestHTTPResolveParamValue_RandomStrategy_ReturnsAValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"a", "b", "c"},
		"strategy": "random",
	}
	assert.Contains(t, []string{"a", "b", "c"}, resolveParamValue(val, "key"))
}

func TestHTTPResolveParamValue_RoundRobin_Increments(t *testing.T) {
	t.Parallel()
	stableKey := "test-rr-key-unique"
	val := map[string]any{
		"values":   []any{"x", "y", "z"},
		"strategy": "round-robin",
	}
	assert.Equal(t, "x", resolveParamValue(val, stableKey))
	assert.Equal(t, "y", resolveParamValue(val, stableKey))
	assert.Equal(t, "z", resolveParamValue(val, stableKey))
}

func TestHTTPResolveParamValue_NoValuesKey(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "field"}
	assert.NotEmpty(t, resolveParamValue(val, "key"))
}

func TestHTTPResolveHeaderValue_PlainString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "bearer token", resolveHeaderValue("bearer token", "key"))
}

func TestHTTPResolveHeaderValue_SingleValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only-value"}}
	assert.Equal(t, "only-value", resolveHeaderValue(val, "key"))
}

func TestHTTPResolveHeaderValue_EmptyValues(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	assert.Empty(t, resolveHeaderValue(val, "key"))
}

func TestHTTPResolveHeaderValue_RandomStrategy(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"a", "b", "c"},
		"strategy": "random",
	}
	assert.Contains(t, []string{"a", "b", "c"}, resolveHeaderValue(val, "key"))
}

func TestHTTPResolveHeaderValue_RoundRobin(t *testing.T) {
	t.Parallel()
	stableKey := "header-rr-key-unique"
	val := map[string]any{
		"values":   []any{"tok1", "tok2"},
		"strategy": "round-robin",
	}
	assert.Equal(t, "tok1", resolveHeaderValue(val, stableKey))
	assert.Equal(t, "tok2", resolveHeaderValue(val, stableKey))
	assert.Equal(t, "tok1", resolveHeaderValue(val, stableKey))
}

func TestHTTPResolveHeaderValue_NoValuesKey(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "stuff"}
	assert.NotEmpty(t, resolveHeaderValue(val, "key"))
}

func TestHTTPResolveParamValue_SliceStringValues_RoundRobin(t *testing.T) {
	t.Parallel()
	stableKey := "param-slice-string-rr"
	val := map[string]any{
		"values":   []string{"x", "y", "z"},
		"strategy": "round-robin",
	}
	assert.Equal(t, "x", resolveParamValue(val, stableKey))
	assert.Equal(t, "y", resolveParamValue(val, stableKey))
	assert.Equal(t, "z", resolveParamValue(val, stableKey))
}

func TestHTTPResolveHeaderValue_SliceStringValues_SingleItem(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values": []string{"bearer-token"},
	}
	assert.Equal(t, "bearer-token", resolveHeaderValue(val, "some-key"))
}

func TestApplyBodyParams_EmptyValues_SkipsParam(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"id": $id}`,
		BodyParams: []domexec.BodyParam{
			{Name: "id", Values: []string{}},
		},
	}
	got := applyBodyParams(route, 0)
	assert.Nil(t, got.BodyPayload, "empty values: BodyPayload should be nil (unsubstituted template)")
}

func TestApplyBodyParams_InvalidJSONAfterSubstitution_SkipsPayload(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `not_json_prefix_$name`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"alice"}}},
	}
	got := applyBodyParams(route, 0)
	assert.Nil(t, got.BodyPayload, "invalid JSON result: BodyPayload should be nil")
}

func TestRecordWithRole_Success_TracksRequest(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/api"}
	acc.recordWithRole(route, 50.0, true, 200, 256, 1, "", "", "", "", "", "")

	snapshot := acc.Snapshot()
	require.Len(t, snapshot.Routes, 1)
	assert.EqualValues(t, 1, snapshot.Routes[0].Requests)
}

func TestRecordWithRole_Failure_TracksFailure(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "POST", Path: "/submit"}
	acc.recordWithRole(route, 100.0, false, 500, 0, 1, "", "", "", "", "", "")

	snapshot := acc.Snapshot()
	require.Len(t, snapshot.Routes, 1)
	assert.EqualValues(t, 1, snapshot.Routes[0].Failures)
}

func TestSnapshot_CachesResult(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	route := domexec.RouteDefinition{Method: "GET", Path: "/x"}
	acc.recordWithRole(route, 10.0, true, 200, 0, 1, "", "", "", "", "", "")

	s1 := acc.Snapshot()
	s2 := acc.Snapshot()
	assert.Equal(t, s1.TotalRequests, s2.TotalRequests)
}

func TestSnapshot_WithNoRecords_ReturnsEmptyRoutes(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	assert.Empty(t, acc.Snapshot().Routes)
}
