package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"
	"time"

	domdataset "openload-backend/internal/domain/dataset"
	"openload-backend/pkg/randutil"
)

// --- isSafeURL / isPrivateIP ---

func TestIsPrivateIP(t *testing.T) {
	cases := []struct {
		ip      string
		private bool
	}{
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"172.31.255.255", true},
		{"192.168.1.1", true},
		{"127.0.0.1", true},
		{"169.254.0.1", true},
		{"::1", true},
		{"fc00::1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"93.184.216.34", false},
	}
	for _, tc := range cases {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("failed to parse IP: %s", tc.ip)
		}
		got := isPrivateIP(ip)
		if got != tc.private {
			t.Errorf("isPrivateIP(%s) = %v, want %v", tc.ip, got, tc.private)
		}
	}
}

func TestIsSafeURL_InvalidURL(t *testing.T) {
	if err := isSafeURL("://bad-url"); err == nil {
		t.Error("expected error for invalid URL, got nil")
	}
}

func TestIsSafeURL_LocalhostBlocked(t *testing.T) {
	if err := isSafeURL("http://localhost/path"); err == nil {
		t.Error("expected error for localhost, got nil")
	}
}

// --- isValidTargetURL ---

func TestIsValidTargetURL(t *testing.T) {
	cases := []struct {
		url   string
		valid bool
	}{
		{"http://example.com", true},
		{"https://example.com/api", true},
		{"ftp://example.com", false},
		{"", false},
		{"not-a-url", false},
		{"https://evil@internal.example.com", false}, // userinfo
		{"http://", false},                           // no host
	}
	for _, tc := range cases {
		got := isValidTargetURL(tc.url)
		if got != tc.valid {
			t.Errorf("isValidTargetURL(%q) = %v, want %v", tc.url, got, tc.valid)
		}
	}
}

// --- validateExtractors ---

func TestValidateExtractors_ValidRegex(t *testing.T) {
	exts := []DatasetExtractorRequest{
		{Column: "id", ExtractorType: "regex", Path: `"id":(\d+)`},
	}
	if err := validateExtractors(exts); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestValidateExtractors_InvalidRegex(t *testing.T) {
	exts := []DatasetExtractorRequest{
		{Column: "bad", ExtractorType: "regex", Path: `[invalid`},
	}
	if err := validateExtractors(exts); err == nil {
		t.Error("expected error for invalid regex, got nil")
	}
}

func TestValidateExtractors_JSONPathSkipped(t *testing.T) {
	exts := []DatasetExtractorRequest{
		{Column: "name", ExtractorType: "jsonpath", Path: "$.name"},
	}
	if err := validateExtractors(exts); err != nil {
		t.Errorf("unexpected error for jsonpath extractor: %v", err)
	}
}

// --- resolveTemplates ---

func TestResolveTemplates_KnownVar(t *testing.T) {
	uc := &UseCase{}
	vars := map[string]string{"token": "abc123"}
	result := uc.resolveTemplates("Bearer {{token}}", vars)
	if result != "Bearer abc123" {
		t.Errorf("got %q, want %q", result, "Bearer abc123")
	}
}

func TestResolveTemplates_UUID(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{uuid}}", nil)
	if len(result) == 0 || result == "{{uuid}}" {
		t.Errorf("uuid template not replaced, got %q", result)
	}
}

func TestResolveTemplates_Timestamp(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{timestamp}}", nil)
	if len(result) == 0 || result == "{{timestamp}}" {
		t.Errorf("timestamp template not replaced, got %q", result)
	}
}

func TestResolveTemplates_RandomInt(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{random_int:1:10}}", nil)
	if result == "{{random_int:1:10}}" {
		t.Errorf("random_int not replaced, got %q", result)
	}
}

func TestResolveTemplates_RandomInt_InclusiveUpperBound(t *testing.T) {
	uc := &UseCase{}
	seenMax := false
	for i := 0; i < 2000; i++ {
		if uc.resolveTemplates("{{random_int:1:10}}", nil) == "10" {
			seenMax = true
			break
		}
	}
	if !seenMax {
		t.Fatalf("random_int never produced upper bound 10")
	}
}

func TestResolveTemplates_RandomString(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{random_string:5}}", nil)
	if len(result) != 5 {
		t.Errorf("expected 5-char string, got %q (len=%d)", result, len(result))
	}
}

func TestResolveTemplates_RandomEmail(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{random_email}}", nil)
	if result == "{{random_email}}" {
		t.Errorf("random_email not replaced, got %q", result)
	}
}

func TestResolveTemplates_UnknownVarUnchanged(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{missing}}", nil)
	if result != "{{missing}}" {
		t.Errorf("unknown var should be kept as-is, got %q", result)
	}
}

// --- getJSONPath / traverseJSONPart ---

func TestGetJSONPath_SimpleField(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"name": "alice"}
	got := uc.getJSONPath(data, "$.name")
	if got != "alice" {
		t.Errorf("got %v, want alice", got)
	}
}

func TestGetJSONPath_Nested(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{
		"user": map[string]interface{}{"id": float64(42)},
	}
	got := uc.getJSONPath(data, "$.user.id")
	if got != float64(42) {
		t.Errorf("got %v, want 42", got)
	}
}

func TestGetJSONPath_ArrayIndex(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{
		"items": []interface{}{"a", "b", "c"},
	}
	got := uc.getJSONPath(data, "$.items[1]")
	if got != "b" {
		t.Errorf("got %v, want b", got)
	}
}

// --- traverseJSONPart ---

func TestTraverseJSONPart_PureArrayIndex(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{"a", "b", "c"}
	got := uc.traverseJSONPart(data, "[1]")
	if got != "b" {
		t.Errorf("expected b, got %v", got)
	}
}

func TestTraverseJSONPart_FieldThenArray(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"items": []interface{}{"x", "y"}}
	got := uc.traverseJSONPart(data, "items[1]")
	if got != "y" {
		t.Errorf("expected y, got %v", got)
	}
}

func TestTraverseJSONPart_NestedArrayIndex(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{[]interface{}{"p", "q"}}
	got := uc.traverseJSONPart(data, "[0][1]")
	if got != "q" {
		t.Errorf("expected q, got %v", got)
	}
}

func TestTraverseJSONPart_OutOfBounds(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{"only"}
	got := uc.traverseJSONPart(data, "[5]")
	if got != nil {
		t.Errorf("expected nil for out-of-bounds index, got %v", got)
	}
}

func TestTraverseJSONPart_NegativeIndex(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{"a", "b"}
	got := uc.traverseJSONPart(data, "[-1]")
	if got != nil {
		t.Errorf("expected nil for negative index, got %v", got)
	}
}

func TestTraverseJSONPart_PlainField(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"name": "alice"}
	got := uc.traverseJSONPart(data, "name")
	if got != "alice" {
		t.Errorf("expected alice, got %v", got)
	}
}

func TestGetJSONPath_MissingField(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"name": "alice"}
	got := uc.getJSONPath(data, "$.missing")
	if got != nil {
		t.Errorf("expected nil for missing field, got %v", got)
	}
}

func TestGetJSONPath_RootDollar(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"x": 1}
	got := uc.getJSONPath(data, "$")
	if got == nil {
		t.Error("expected data back for root $ path")
	}
}

func TestGetJSONPathArray_NotArray(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"x": "scalar"}
	got := uc.getJSONPathArray(data, "$.x")
	if len(got) != 0 {
		t.Errorf("expected empty slice for non-array, got %v", got)
	}
}

// --- randutil.GenerateUUID / randutil.RandomAlphaString ---

func TestGenerateUUID_Format(t *testing.T) {
	id := randutil.GenerateUUID()
	// Expect 36 chars in 8-4-4-4-12 pattern
	if len(id) != 36 {
		t.Errorf("UUID length = %d, want 36; got %q", len(id), id)
	}
	if id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		t.Errorf("UUID missing dashes at expected positions: %q", id)
	}
}

func TestRandomAlphaString_Length(t *testing.T) {
	for _, n := range []int{1, 8, 16, 64} {
		s := randutil.RandomAlphaString(n)
		if len(s) != n {
			t.Errorf("RandomAlphaString(%d) len = %d", n, len(s))
		}
	}
}

// --- max-count guards ---

func TestApplyDatasetConfigDefaults_TooManyRoutes(t *testing.T) {
	routes := make([]map[string]interface{}, maxRoutesPerDataset+1)
	for i := range routes {
		routes[i] = map[string]interface{}{}
	}
	cfg := &DatasetConfig{
		Name:        "test",
		Routes:      routes,
		Extractors:  []DatasetExtractorRequest{{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}},
		CollectMode: "repeat",
		RepeatCount: 1,
	}
	if err := applyDatasetConfigDefaults(cfg); err != domdataset.ErrTooManyRoutes {
		t.Errorf("expected ErrTooManyRoutes, got %v", err)
	}
}

func TestApplyDatasetConfigDefaults_TooManyExtractors(t *testing.T) {
	exts := make([]DatasetExtractorRequest, maxExtractorsPerDataset+1)
	for i := range exts {
		exts[i] = DatasetExtractorRequest{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}
	}
	cfg := &DatasetConfig{
		Name:        "test",
		Routes:      []map[string]interface{}{{}},
		Extractors:  exts,
		CollectMode: "repeat",
		RepeatCount: 1,
	}
	if err := applyDatasetConfigDefaults(cfg); err != domdataset.ErrTooManyExtractors {
		t.Errorf("expected ErrTooManyExtractors, got %v", err)
	}
}

func TestApplyDatasetConfigDefaults_NegativeRetentionDays(t *testing.T) {
	cfg := &DatasetConfig{
		Name:          "ds",
		Routes:        []map[string]interface{}{{}},
		Extractors:    []DatasetExtractorRequest{{Column: "x"}},
		RepeatCount:   1,
		RetentionDays: -1,
	}
	if err := applyDatasetConfigDefaults(cfg); err != domdataset.ErrInvalidRetentionDays {
		t.Errorf("expected ErrInvalidRetentionDays, got %v", err)
	}
}

// --- boundedRegexCache ---

func TestBoundedRegexCache_StoresAndLoads(t *testing.T) {
	cache := newBoundedRegexCache()
	re, err := regexp.Compile(`\d+`)
	if err != nil {
		t.Fatal(err)
	}
	cache.store(`\d+`, re)
	got, ok := cache.load(`\d+`)
	if !ok || got == nil {
		t.Error("expected cached regexp to be found")
	}
}

func TestBoundedRegexCache_DoesNotExceedMaxSize(t *testing.T) {
	cache := newBoundedRegexCache()
	for i := 0; i < maxRegexCacheSize+10; i++ {
		pattern := fmt.Sprintf("pattern_%d", i)
		re, _ := regexp.Compile(pattern)
		cache.store(pattern, re)
	}
	cache.mu.Lock()
	size := len(cache.entries)
	cache.mu.Unlock()
	if size > maxRegexCacheSize {
		t.Errorf("cache size %d exceeds max %d", size, maxRegexCacheSize)
	}
}

func TestBoundedRegexCache_MissOnUnknown(t *testing.T) {
	cache := newBoundedRegexCache()
	_, ok := cache.load("nonexistent")
	if ok {
		t.Error("expected cache miss for unknown pattern")
	}
}

// --- entityToResponse error propagation ---

func TestEntityToResponse_CorruptRoutesJSON(t *testing.T) {
	uc := &UseCase{regexCache: newBoundedRegexCache()}
	ds := &domdataset.Dataset{
		DatasetID:      "ds_test",
		RoutesJSON:     "{bad json",
		ExtractorsJSON: "[]",
		ColumnsJSON:    "[]",
		RowsJSON:       "[]",
	}
	_, err := uc.entityToResponse(ds)
	if err == nil {
		t.Error("expected error for corrupt RoutesJSON, got nil")
	}
}

func TestEntityToResponse_CorruptExtractorsJSON(t *testing.T) {
	uc := &UseCase{regexCache: newBoundedRegexCache()}
	ds := &domdataset.Dataset{
		DatasetID:      "ds_test",
		RoutesJSON:     "[]",
		ExtractorsJSON: "{bad json",
		ColumnsJSON:    "[]",
		RowsJSON:       "[]",
	}
	_, err := uc.entityToResponse(ds)
	if err == nil {
		t.Error("expected error for corrupt ExtractorsJSON, got nil")
	}
}

func TestEntityToResponse_ValidData(t *testing.T) {
	uc := &UseCase{regexCache: newBoundedRegexCache()}
	ds := &domdataset.Dataset{
		DatasetID:      "ds_test",
		Name:           "My Dataset",
		RoutesJSON:     `[{"method":"GET","path":"/"}]`,
		ExtractorsJSON: `[{"column":"x","extractor_type":"jsonpath","path":"$.x"}]`,
		ColumnsJSON:    `["x"]`,
		RowsJSON:       `[{"x":"1"}]`,
		Status:         "completed",
	}
	resp, err := uc.entityToResponse(ds)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.DatasetID != "ds_test" {
		t.Errorf("DatasetID = %q, want ds_test", resp.DatasetID)
	}
	if len(resp.Routes) != 1 {
		t.Errorf("Routes len = %d, want 1", len(resp.Routes))
	}
}

// --- checkSafeHost caching ---

func TestCheckSafeHost_InvalidURLReturnsError(t *testing.T) {
	uc := &UseCase{}
	if err := uc.checkSafeHost("://bad"); err == nil {
		t.Error("expected error for invalid URL, got nil")
	}
}

func TestCheckSafeHost_LocalhostBlocked(t *testing.T) {
	uc := &UseCase{}
	if err := uc.checkSafeHost("http://localhost/api"); err == nil {
		t.Error("expected error for localhost, got nil")
	}
}

func TestCheckSafeHost_NoCacheOnFailure(t *testing.T) {
	uc := &UseCase{}
	// Two calls to a blocked host should both return errors (no false-positive caching).
	err1 := uc.checkSafeHost("http://127.0.0.1/api")
	err2 := uc.checkSafeHost("http://127.0.0.1/api")
	if err1 == nil || err2 == nil {
		t.Error("expected both calls to block 127.0.0.1")
	}
}

// --- applyDatasetConfigDefaults ---

func TestApplyDatasetConfigDefaults_MissingName(t *testing.T) {
	cfg := &DatasetConfig{Routes: []map[string]interface{}{{}}, Extractors: []DatasetExtractorRequest{{Column: "x"}}, RepeatCount: 1}
	if err := applyDatasetConfigDefaults(cfg); err != domdataset.ErrInvalidName {
		t.Errorf("expected ErrInvalidName, got %v", err)
	}
}

func TestApplyDatasetConfigDefaults_DefaultsApplied(t *testing.T) {
	cfg := &DatasetConfig{
		Name:        "ds",
		Routes:      []map[string]interface{}{{}},
		Extractors:  []DatasetExtractorRequest{{Column: "x"}},
		RepeatCount: 1,
	}
	if err := applyDatasetConfigDefaults(cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.CollectMode != "repeat" {
		t.Errorf("CollectMode = %q, want repeat", cfg.CollectMode)
	}
	if cfg.Scope != "global" {
		t.Errorf("Scope = %q, want global", cfg.Scope)
	}
	if cfg.Visibility != "owner" {
		t.Errorf("Visibility = %q, want owner", cfg.Visibility)
	}
}

func TestApplyDatasetConfigDefaults_BatchRequiresArrayPath(t *testing.T) {
	cfg := &DatasetConfig{
		Name:        "ds",
		Routes:      []map[string]interface{}{{}},
		Extractors:  []DatasetExtractorRequest{{Column: "x"}},
		CollectMode: "batch",
	}
	if err := applyDatasetConfigDefaults(cfg); err != domdataset.ErrInvalidBatchArrayPath {
		t.Errorf("expected ErrInvalidBatchArrayPath, got %v", err)
	}
}

// --- executeRepeatMode ---

func newTestUC(srv *httptest.Server) *UseCase {
	uc := &UseCase{
		httpClient: srv.Client(),
		regexCache: newBoundedRegexCache(),
	}
	// Pre-approve the test server's loopback address so checkSafeHost doesn't block it.
	// SSRF blocking behaviour is covered by TestIsSafeURL_LocalhostBlocked and friends.
	u, err := url.Parse(srv.URL)
	if err != nil {
		panic(fmt.Sprintf("newTestUC: bad srv.URL %q: %v", srv.URL, err))
	}
	uc.safeHostCache.Store(u.Hostname(), safeHostEntry{expiresAt: time.Now().Add(time.Hour)})
	return uc
}

func TestExecuteRepeatMode_BasicExtraction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": 42, "name": "alice"})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{
		{Column: "id", ExtractorType: "jsonpath", Path: "$.id"},
		{Column: "name", ExtractorType: "jsonpath", Path: "$.name"},
	}

	rows, err := uc.executeRepeatMode(context.Background(), srv.URL, nil, routes, nil, extractors, 3)
	if err != nil {
		t.Fatalf("executeRepeatMode error: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(rows))
	}
	for _, row := range rows {
		if row["name"] != "alice" {
			t.Errorf("row[name] = %v, want alice", row["name"])
		}
	}
}

func TestExecuteRepeatMode_NonSuccessStatusReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}}

	_, err := uc.executeRepeatMode(context.Background(), srv.URL, nil, routes, nil, extractors, 1)
	if err == nil {
		t.Error("expected error for non-200 status, got nil")
	}
}

func TestExecuteRepeatMode_PreRouteVarInjection(t *testing.T) {
	// Pre-route sets a session token; main route verifies it arrives in the header.
	var capturedToken string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth" {
			json.NewEncoder(w).Encode(map[string]any{"token": "tok123"})
			return
		}
		capturedToken = r.Header.Get("X-Token")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()

	uc := newTestUC(srv)

	preRoutes := []map[string]interface{}{{
		"method": "GET",
		"path":   "/auth",
		"vars":   []interface{}{map[string]interface{}{"name": "token", "jsonpath": "$.token"}},
	}}
	mainRoutes := []map[string]interface{}{{
		"method":  "GET",
		"path":    "/data",
		"headers": []interface{}{map[string]interface{}{"key": "X-Token", "value": "{{token}}"}},
	}}
	extractors := []DatasetExtractorRequest{{Column: "ok", ExtractorType: "jsonpath", Path: "$.ok"}}

	_, err := uc.executeRepeatMode(context.Background(), srv.URL, preRoutes, mainRoutes, nil, extractors, 1)
	if err != nil {
		t.Fatalf("executeRepeatMode error: %v", err)
	}
	if capturedToken != "tok123" {
		t.Errorf("X-Token header = %q, want tok123", capturedToken)
	}
}

// --- executeBatchMode ---

func TestExecuteBatchMode_BasicExtraction(t *testing.T) {
	items := []map[string]any{
		{"user": "alice", "score": 10},
		{"user": "bob", "score": 20},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"results": items})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{
		{Column: "user", ExtractorType: "jsonpath", Path: "$.user"},
		{Column: "score", ExtractorType: "jsonpath", Path: "$.score"},
	}

	rows, err := uc.executeBatchMode(context.Background(), srv.URL, nil, routes, nil, extractors, "$.results")
	if err != nil {
		t.Fatalf("executeBatchMode error: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0]["user"] != "alice" {
		t.Errorf("rows[0][user] = %v, want alice", rows[0]["user"])
	}
	if rows[1]["user"] != "bob" {
		t.Errorf("rows[1][user] = %v, want bob", rows[1]["user"])
	}
}

func TestExecuteBatchMode_EmptyArrayLogsNoError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}}

	rows, err := uc.executeBatchMode(context.Background(), srv.URL, nil, routes, nil, extractors, "$.items")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("expected 0 rows, got %d", len(rows))
	}
}

func TestExecuteBatchMode_NoRoutes(t *testing.T) {
	uc := &UseCase{regexCache: newBoundedRegexCache()}
	_, err := uc.executeBatchMode(context.Background(), "http://example.com", nil, nil, nil, nil, "$.items")
	if err == nil {
		t.Error("expected error for empty routes, got nil")
	}
}

// --- status constants ---

func TestStatusConstants(t *testing.T) {
	if domdataset.StatusDraft != "draft" {
		t.Errorf("StatusDraft = %q, want draft", domdataset.StatusDraft)
	}
	if domdataset.StatusRunning != "running" {
		t.Errorf("StatusRunning = %q, want running", domdataset.StatusRunning)
	}
	if domdataset.StatusCompleted != "completed" {
		t.Errorf("StatusCompleted = %q, want completed", domdataset.StatusCompleted)
	}
	if domdataset.StatusFailed != "failed" {
		t.Errorf("StatusFailed = %q, want failed", domdataset.StatusFailed)
	}
}
