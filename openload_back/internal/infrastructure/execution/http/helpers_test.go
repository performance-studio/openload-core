package http

import (
	"math/rand"
	"net/http"
	"testing"
	"time"

	domexec "openload-backend/internal/domain/execution"
)

// -- isAllDigits --------------------------------------------------------------

func TestIsAllDigits_Integer(t *testing.T) {
	t.Parallel()
	if !isAllDigits("12345") {
		t.Error("'12345': want true")
	}
}

func TestIsAllDigits_NegativeInteger(t *testing.T) {
	t.Parallel()
	if !isAllDigits("-99") {
		t.Error("'-99': want true")
	}
}

func TestIsAllDigits_Zero(t *testing.T) {
	t.Parallel()
	if !isAllDigits("0") {
		t.Error("'0': want true")
	}
}

func TestIsAllDigits_Empty_ReturnsFalse(t *testing.T) {
	t.Parallel()
	if isAllDigits("") {
		t.Error("empty string: want false")
	}
}

func TestIsAllDigits_JustMinus_ReturnsFalse(t *testing.T) {
	t.Parallel()
	if isAllDigits("-") {
		t.Error("'-': want false")
	}
}

func TestIsAllDigits_Float_ReturnsFalse(t *testing.T) {
	t.Parallel()
	if isAllDigits("3.14") {
		t.Error("'3.14': want false")
	}
}

func TestIsAllDigits_WithLetters_ReturnsFalse(t *testing.T) {
	t.Parallel()
	if isAllDigits("12a3") {
		t.Error("'12a3': want false")
	}
}

// -- jsonEncodeValue ----------------------------------------------------------

func TestJsonEncodeValue_Integer_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("42"); got != "42" {
		t.Errorf("want '42', got %q", got)
	}
}

func TestJsonEncodeValue_NegativeInteger_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("-7"); got != "-7" {
		t.Errorf("want '-7', got %q", got)
	}
}

func TestJsonEncodeValue_BoolTrue_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("true"); got != "true" {
		t.Errorf("want 'true', got %q", got)
	}
}

func TestJsonEncodeValue_BoolFalse_Passthrough(t *testing.T) {
	t.Parallel()
	if got := jsonEncodeValue("false"); got != "false" {
		t.Errorf("want 'false', got %q", got)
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

func TestJsonEncodeValue_StringWithSpecialChars_Escaped(t *testing.T) {
	t.Parallel()
	got := jsonEncodeValue(`say "hi"`)
	if got != `"say \"hi\""` {
		t.Errorf("special chars not escaped: got %q", got)
	}
}

// -- autoDetectType -----------------------------------------------------------

func TestAutoDetectType_Bool(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("true"); got != true {
		t.Errorf("want true (bool), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_BoolFalse(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("false"); got != false {
		t.Errorf("want false (bool), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_BoolCaseInsensitive(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("TRUE"); got != true {
		t.Errorf("want true (bool), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_Integer(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("99"); got != int64(99) {
		t.Errorf("want int64(99), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_NegativeInteger(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("-5"); got != int64(-5) {
		t.Errorf("want int64(-5), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_Float(t *testing.T) {
	t.Parallel()
	got := autoDetectType("3.14")
	if f, ok := got.(float64); !ok || f != 3.14 {
		t.Errorf("want float64(3.14), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_String(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("hello"); got != "hello" {
		t.Errorf("want 'hello' (string), got %v (%T)", got, got)
	}
}

func TestAutoDetectType_LeadingWhitespace_Trimmed(t *testing.T) {
	t.Parallel()
	if got := autoDetectType("  42  "); got != int64(42) {
		t.Errorf("want int64(42), got %v (%T)", got, got)
	}
}

// -- routeKey / routeKeyWithRole ----------------------------------------------

func TestRouteKey(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/api/users"}
	if got := routeKey(route); got != "GET /api/users" {
		t.Errorf("want 'GET /api/users', got %q", got)
	}
}

func TestRouteKeyWithRole_EmptyRole(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "POST", Path: "/login"}
	if got := routeKeyWithRole(route, ""); got != "POST /login" {
		t.Errorf("empty role: want 'POST /login', got %q", got)
	}
}

func TestRouteKeyWithRole_WithRole(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/setup"}
	if got := routeKeyWithRole(route, "pre"); got != "GET /setup [pre]" {
		t.Errorf("with role: want 'GET /setup [pre]', got %q", got)
	}
}

// -- workerStartDelay ---------------------------------------------------------

func TestWorkerStartDelay_SingleWorker_ZeroDelay(t *testing.T) {
	t.Parallel()
	if d := workerStartDelay(0, 1, 10); d != 0 {
		t.Errorf("1 worker: want 0, got %v", d)
	}
}

func TestWorkerStartDelay_NoRampUp_ZeroDelay(t *testing.T) {
	t.Parallel()
	if d := workerStartDelay(2, 10, 0); d != 0 {
		t.Errorf("no ramp-up: want 0, got %v", d)
	}
}

func TestWorkerStartDelay_FirstWorker_ZeroDelay(t *testing.T) {
	t.Parallel()
	if d := workerStartDelay(0, 5, 10); d != 0 {
		t.Errorf("first worker: want 0, got %v", d)
	}
}

func TestWorkerStartDelay_SecondWorkerOf5_StaggeredDelay(t *testing.T) {
	t.Parallel()
	// step = 10s/5 = 2s; delay = 2s * 1 = 2s
	got := workerStartDelay(1, 5, 10)
	if got != 2*time.Second {
		t.Errorf("worker[1] of 5 with 10s ramp: want 2s, got %v", got)
	}
}

func TestWorkerStartDelay_LastWorkerOf5_FullRampDelay(t *testing.T) {
	t.Parallel()
	// step = 10s/5 = 2s; delay = 2s * 4 = 8s
	got := workerStartDelay(4, 5, 10)
	if got != 8*time.Second {
		t.Errorf("worker[4] of 5 with 10s ramp: want 8s, got %v", got)
	}
}

// -- usersAtSecond ------------------------------------------------------------

func TestUsersAtSecond_SingleWorker_AlwaysOne(t *testing.T) {
	t.Parallel()
	for _, sec := range []int{0, 1, 5, 100} {
		if got := usersAtSecond(sec, 1, 10); got != 1 {
			t.Errorf("1 worker at sec %d: want 1, got %d", sec, got)
		}
	}
}

func TestUsersAtSecond_NoRampUp_FullUsers(t *testing.T) {
	t.Parallel()
	if got := usersAtSecond(1, 10, 0); got != 10 {
		t.Errorf("no ramp-up: want 10, got %d", got)
	}
}

func TestUsersAtSecond_MidRamp(t *testing.T) {
	t.Parallel()
	// 10 workers, 10s ramp: at second 5 → ceil(5*10/10) = 5
	if got := usersAtSecond(5, 10, 10); got != 5 {
		t.Errorf("mid ramp: want 5, got %d", got)
	}
}

func TestUsersAtSecond_AtFullRamp_ReturnsMaxWorkers(t *testing.T) {
	t.Parallel()
	if got := usersAtSecond(10, 10, 10); got != 10 {
		t.Errorf("full ramp: want 10, got %d", got)
	}
}

func TestUsersAtSecond_BeyondRamp_Clamped(t *testing.T) {
	t.Parallel()
	if got := usersAtSecond(999, 10, 10); got != 10 {
		t.Errorf("beyond ramp: want 10 (clamped), got %d", got)
	}
}

func TestUsersAtSecond_AtSecondZero_AtLeastOne(t *testing.T) {
	t.Parallel()
	if got := usersAtSecond(0, 10, 10); got < 1 {
		t.Errorf("second 0: want >= 1, got %d", got)
	}
}

// -- reservoirSample ----------------------------------------------------------

func TestReservoirSample_FillPhase_Appends(t *testing.T) {
	t.Parallel()
	buf := []float64{}
	for i := 1; i <= 5; i++ {
		buf = reservoirSample(buf, float64(i), i, 5)
	}
	if len(buf) != 5 {
		t.Errorf("fill phase: want len 5, got %d", len(buf))
	}
}

func TestReservoirSample_OverflowPhase_NeverExceedsMaxSize(t *testing.T) {
	t.Parallel()
	const max = 10
	buf := make([]float64, 0, max)
	for i := 1; i <= 100; i++ {
		buf = reservoirSample(buf, float64(i), i, max)
	}
	if len(buf) != max {
		t.Errorf("overflow: want len %d, got %d", max, len(buf))
	}
}

// -- marshalRequestHeaders ----------------------------------------------------

func TestMarshalRequestHeaders_Empty_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	if got := marshalRequestHeaders(http.Header{}); got != "" {
		t.Errorf("empty headers: want '', got %q", got)
	}
}

func TestMarshalRequestHeaders_NonEmpty_ReturnsJSON(t *testing.T) {
	t.Parallel()
	h := http.Header{"Content-Type": []string{"application/json"}}
	got := marshalRequestHeaders(h)
	if got == "" {
		t.Error("non-empty headers: want JSON, got empty string")
	}
	if got[0] != '{' {
		t.Errorf("want JSON object, got %q", got)
	}
}

// -- applyBodyParams ----------------------------------------------------------

func TestApplyBodyParams_NoParams_RouteUnchanged(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyTemplate: `{"name": "$name"}`}
	got := applyBodyParams(route, 0)
	if got.BodyPayload != nil {
		t.Error("no params: BodyPayload should be nil")
	}
}

func TestApplyBodyParams_NoTemplate_RouteUnchanged(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyParams: []domexec.BodyParam{{Name: "id", Values: []string{"1"}}},
	}
	got := applyBodyParams(route, 0)
	if got.BodyPayload != nil {
		t.Error("no template: BodyPayload should be nil")
	}
}

func TestApplyBodyParams_SubstitutesParam(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"id": $id}`,
		BodyParams:   []domexec.BodyParam{{Name: "id", Values: []string{"42"}}},
	}
	got := applyBodyParams(route, 0)
	if got.BodyPayload["id"] == nil {
		t.Error("substitution: want BodyPayload[id] set")
	}
}

func TestApplyBodyParams_RoundRobin(t *testing.T) {
	t.Parallel()
	// jsonEncodeValue adds quotes for strings, so no extra quotes in the template
	route := domexec.RouteDefinition{
		BodyTemplate: `{"user": $name}`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"alice", "bob"}}},
	}
	got0 := applyBodyParams(route, 0) // "alice"
	got1 := applyBodyParams(route, 1) // "bob"
	got2 := applyBodyParams(route, 2) // "alice" again

	name0, _ := got0.BodyPayload["user"].(string)
	name1, _ := got1.BodyPayload["user"].(string)
	name2, _ := got2.BodyPayload["user"].(string)
	if name0 != "alice" || name1 != "bob" || name2 != "alice" {
		t.Errorf("round-robin: want alice/bob/alice, got %q/%q/%q", name0, name1, name2)
	}
}

// -- newWeightedRouteChooser --------------------------------------------------

func TestWeightedRouteChooser_SingleRoute_AlwaysReturnsIt(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{{Method: "GET", Path: "/only", Weight: 1}}
	c := newWeightedRouteChooser(routes)
	for i := 0; i < 20; i++ {
		r := c.Next()
		if r.Path != "/only" {
			t.Errorf("single route: want '/only', got %q", r.Path)
		}
	}
}

func TestWeightedRouteChooser_EqualWeights_BothReturned(t *testing.T) {
	t.Parallel()
	rand.Seed(0)
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/a", Weight: 1},
		{Method: "GET", Path: "/b", Weight: 1},
	}
	c := newWeightedRouteChooser(routes)
	seen := map[string]int{}
	for i := 0; i < 200; i++ {
		seen[c.Next().Path]++
	}
	if seen["/a"] == 0 || seen["/b"] == 0 {
		t.Errorf("equal weights: both routes should appear, got %v", seen)
	}
}

func TestWeightedRouteChooser_ZeroWeightTreatedAsOne(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/a", Weight: 0},
		{Method: "GET", Path: "/b", Weight: 0},
	}
	c := newWeightedRouteChooser(routes)
	// Should not panic and should return a route.
	r := c.Next()
	if r.Path != "/a" && r.Path != "/b" {
		t.Errorf("zero weight: want /a or /b, got %q", r.Path)
	}
}

func TestWeightedRouteChooser_HeavyWeight_DominatesDistribution(t *testing.T) {
	t.Parallel()
	rand.Seed(1)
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
	// Expect >90% of picks to be /heavy
	if heavyCount < n*90/100 {
		t.Errorf("heavy weight 99:1 should dominate, got %d/%d heavy picks", heavyCount, n)
	}
}

// -- buildRouteURL ------------------------------------------------------------

func TestBuildRouteURL_SimplePath(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/users"}
	got, err := buildRouteURL("http://example.com", route)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "http://example.com/users" {
		t.Errorf("want 'http://example.com/users', got %q", got)
	}
}

func TestBuildRouteURL_WithQueryParam_PlainValue(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:      "GET",
		Path:        "/search",
		QueryParams: map[string]any{"q": "hello"},
	}
	got, err := buildRouteURL("http://example.com", route)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "http://example.com/search?q=hello" {
		t.Errorf("want query param, got %q", got)
	}
}

func TestBuildRouteURL_SchemeOverride(t *testing.T) {
	t.Parallel()
	scheme := "https"
	route := domexec.RouteDefinition{Method: "GET", Path: "/api", Scheme: &scheme}
	got, err := buildRouteURL("http://example.com", route)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) < 5 || got[:5] != "https" {
		t.Errorf("scheme override: want https:// prefix, got %q", got)
	}
}

// -- resolveParamValue (HTTP package) -----------------------------------------

func TestHTTPResolveParamValue_PlainString(t *testing.T) {
	t.Parallel()
	got := resolveParamValue("hello", "key")
	if got != "hello" {
		t.Errorf("plain string: want 'hello', got %q", got)
	}
}

func TestHTTPResolveParamValue_IntegerString(t *testing.T) {
	t.Parallel()
	got := resolveParamValue("42", "key")
	if got != "42" {
		t.Errorf("integer string: want '42', got %q", got)
	}
}

func TestHTTPResolveParamValue_SingleValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only"}}
	got := resolveParamValue(val, "key")
	if got != "only" {
		t.Errorf("single value: want 'only', got %q", got)
	}
}

func TestHTTPResolveParamValue_EmptyValues(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	got := resolveParamValue(val, "key")
	if got != "" {
		t.Errorf("empty values: want '', got %q", got)
	}
}

func TestHTTPResolveParamValue_RandomStrategy_ReturnsAValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"a", "b", "c"},
		"strategy": "random",
	}
	got := resolveParamValue(val, "key")
	if got != "a" && got != "b" && got != "c" {
		t.Errorf("random: want a/b/c, got %q", got)
	}
}

func TestHTTPResolveParamValue_RoundRobin_Increments(t *testing.T) {
	t.Parallel()
	stableKey := "test-rr-key-unique"
	val := map[string]any{
		"values":   []any{"x", "y", "z"},
		"strategy": "round-robin",
	}
	got0 := resolveParamValue(val, stableKey)
	got1 := resolveParamValue(val, stableKey)
	got2 := resolveParamValue(val, stableKey)
	// Should cycle through x→y→z
	if got0 != "x" || got1 != "y" || got2 != "z" {
		t.Errorf("round-robin: want x/y/z, got %q/%q/%q", got0, got1, got2)
	}
}

func TestHTTPResolveParamValue_NoValuesKey(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "field"}
	got := resolveParamValue(val, "key")
	// Should return fmt.Sprint(val) — non-empty
	if got == "" {
		t.Error("no values key: want non-empty, got empty")
	}
}

// -- resolveHeaderValue (HTTP package) ----------------------------------------

func TestHTTPResolveHeaderValue_PlainString(t *testing.T) {
	t.Parallel()
	got := resolveHeaderValue("bearer token", "key")
	if got != "bearer token" {
		t.Errorf("plain string: want 'bearer token', got %q", got)
	}
}

func TestHTTPResolveHeaderValue_SingleValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only-value"}}
	got := resolveHeaderValue(val, "key")
	if got != "only-value" {
		t.Errorf("single value: want 'only-value', got %q", got)
	}
}

func TestHTTPResolveHeaderValue_EmptyValues(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	got := resolveHeaderValue(val, "key")
	if got != "" {
		t.Errorf("empty values: want '', got %q", got)
	}
}

func TestHTTPResolveHeaderValue_RandomStrategy(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values":   []any{"a", "b", "c"},
		"strategy": "random",
	}
	got := resolveHeaderValue(val, "key")
	if got != "a" && got != "b" && got != "c" {
		t.Errorf("random: want one of a/b/c, got %q", got)
	}
}

func TestHTTPResolveHeaderValue_RoundRobin(t *testing.T) {
	t.Parallel()
	stableKey := "header-rr-key-unique"
	val := map[string]any{
		"values":   []any{"tok1", "tok2"},
		"strategy": "round-robin",
	}
	got0 := resolveHeaderValue(val, stableKey)
	got1 := resolveHeaderValue(val, stableKey)
	got2 := resolveHeaderValue(val, stableKey)
	if got0 != "tok1" || got1 != "tok2" || got2 != "tok1" {
		t.Errorf("round-robin: want tok1/tok2/tok1, got %q/%q/%q", got0, got1, got2)
	}
}

func TestHTTPResolveHeaderValue_NoValuesKey(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "stuff"}
	got := resolveHeaderValue(val, "key")
	if got == "" {
		t.Error("no values key: want non-empty")
	}
}

// -- []string branch in resolveParamValue and resolveHeaderValue --------------

func TestHTTPResolveParamValue_SliceStringValues_RoundRobin(t *testing.T) {
	t.Parallel()
	stableKey := "param-slice-string-rr"
	val := map[string]any{
		"values":   []string{"x", "y", "z"}, // []string, not []any
		"strategy": "round-robin",
	}
	got0 := resolveParamValue(val, stableKey)
	got1 := resolveParamValue(val, stableKey)
	got2 := resolveParamValue(val, stableKey)
	if got0 != "x" || got1 != "y" || got2 != "z" {
		t.Errorf("[]string round-robin: want x/y/z, got %q/%q/%q", got0, got1, got2)
	}
}

func TestHTTPResolveHeaderValue_SliceStringValues_SingleItem(t *testing.T) {
	t.Parallel()
	val := map[string]any{
		"values": []string{"bearer-token"}, // []string, single item
	}
	got := resolveHeaderValue(val, "some-key")
	if got != "bearer-token" {
		t.Errorf("[]string single: want 'bearer-token', got %q", got)
	}
}

// -- applyBodyParams: empty Values skips param --------------------------------

func TestApplyBodyParams_EmptyValues_SkipsParam(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		BodyTemplate: `{"id": $id}`,
		BodyParams: []domexec.BodyParam{
			{Name: "id", Values: []string{}}, // empty — should be skipped
		},
	}
	got := applyBodyParams(route, 0)
	// Template has $id but no substitution happened → not valid JSON → payload nil
	if got.BodyPayload != nil {
		t.Errorf("empty values: BodyPayload should be nil (unsubstituted template), got %v", got.BodyPayload)
	}
}

// -- applyBodyParams: decode error when rendered body is not valid JSON --------

func TestApplyBodyParams_InvalidJSONAfterSubstitution_SkipsPayload(t *testing.T) {
	t.Parallel()
	// Template that becomes invalid JSON after substitution.
	// $name is substituted as a quoted string, making the result non-JSON.
	route := domexec.RouteDefinition{
		BodyTemplate: `not_json_prefix_$name`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"alice"}}},
	}
	// After substitution: `not_json_prefix_"alice"` → not valid JSON → Decode fails.
	got := applyBodyParams(route, 0)
	if got.BodyPayload != nil {
		t.Errorf("invalid JSON result: BodyPayload should be nil, got %v", got.BodyPayload)
	}
}

// -- recordWithRole and Snapshot ----------------------------------------------

func TestRecordWithRole_Success_TracksRequest(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/api"}
	acc.recordWithRole(route, 50.0, true, 200, 256, 1, "", "", "", "", "", "")

	snapshot := acc.Snapshot()
	if len(snapshot.Routes) != 1 {
		t.Fatalf("want 1 route, got %d", len(snapshot.Routes))
	}
	if snapshot.Routes[0].Requests != 1 {
		t.Errorf("want 1 request, got %d", snapshot.Routes[0].Requests)
	}
}

func TestRecordWithRole_Failure_TracksFailure(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "POST", Path: "/submit"}
	acc.recordWithRole(route, 100.0, false, 500, 0, 1, "", "", "", "", "", "")

	snapshot := acc.Snapshot()
	require := func(cond bool, msg string) {
		t.Helper()
		if !cond {
			t.Fatal(msg)
		}
	}
	require(len(snapshot.Routes) == 1, "want 1 route")
	require(snapshot.Routes[0].Failures == 1, "want 1 failure")
}

func TestSnapshot_CachesResult(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	route := domexec.RouteDefinition{Method: "GET", Path: "/x"}
	acc.recordWithRole(route, 10.0, true, 200, 0, 1, "", "", "", "", "", "")

	s1 := acc.Snapshot()
	s2 := acc.Snapshot()
	if s1.TotalRequests != s2.TotalRequests {
		t.Errorf("cached snapshot mismatch: %d vs %d", s1.TotalRequests, s2.TotalRequests)
	}
}

func TestSnapshot_WithNoRecords_ReturnsEmptyRoutes(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	snapshot := acc.Snapshot()
	if len(snapshot.Routes) != 0 {
		t.Errorf("no records: want 0 routes, got %d", len(snapshot.Routes))
	}
}
