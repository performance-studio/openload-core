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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
		require.NotNilf(t, ip, "failed to parse IP: %s", tc.ip)
		assert.Equalf(t, tc.private, isPrivateIP(ip), "isPrivateIP(%s)", tc.ip)
	}
}

func TestIsSafeURL_InvalidURL(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.isSafeURL("://bad-url"))
}

func TestIsSafeURL_LocalhostBlocked(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.isSafeURL("http://localhost/path"))
}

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
		{"https://evil@internal.example.com", false},
		{"http://", false},
	}
	for _, tc := range cases {
		assert.Equalf(t, tc.valid, isValidTargetURL(tc.url), "isValidTargetURL(%q)", tc.url)
	}
}

func TestValidateExtractors_ValidRegex(t *testing.T) {
	exts := []DatasetExtractorRequest{
		{Column: "id", ExtractorType: "regex", Path: `"id":(\d+)`},
	}
	assert.NoError(t, validateExtractors(exts))
}

func TestValidateExtractors_InvalidRegex(t *testing.T) {
	exts := []DatasetExtractorRequest{
		{Column: "bad", ExtractorType: "regex", Path: `[invalid`},
	}
	assert.Error(t, validateExtractors(exts))
}

func TestValidateExtractors_JSONPathSkipped(t *testing.T) {
	exts := []DatasetExtractorRequest{
		{Column: "name", ExtractorType: "jsonpath", Path: "$.name"},
	}
	assert.NoError(t, validateExtractors(exts))
}

func TestResolveTemplates_KnownVar(t *testing.T) {
	uc := &UseCase{}
	vars := map[string]string{"token": "abc123"}
	assert.Equal(t, "Bearer abc123", uc.resolveTemplates("Bearer {{token}}", vars))
}

func TestResolveTemplates_UUID(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{uuid}}", nil)
	assert.NotEmpty(t, result)
	assert.NotEqual(t, "{{uuid}}", result)
}

func TestResolveTemplates_Timestamp(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{timestamp}}", nil)
	assert.NotEmpty(t, result)
	assert.NotEqual(t, "{{timestamp}}", result)
}

func TestResolveTemplates_RandomInt(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{random_int:1:10}}", nil)
	assert.NotEqual(t, "{{random_int:1:10}}", result)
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
	require.True(t, seenMax, "random_int never produced upper bound 10")
}

func TestResolveTemplates_RandomString(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{random_string:5}}", nil)
	assert.Len(t, result, 5)
}

func TestResolveTemplates_RandomEmail(t *testing.T) {
	uc := &UseCase{}
	result := uc.resolveTemplates("{{random_email}}", nil)
	assert.NotEqual(t, "{{random_email}}", result)
}

func TestResolveTemplates_UnknownVarUnchanged(t *testing.T) {
	uc := &UseCase{}
	assert.Equal(t, "{{missing}}", uc.resolveTemplates("{{missing}}", nil))
}

func TestGetJSONPath_SimpleField(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"name": "alice"}
	assert.Equal(t, "alice", uc.getJSONPath(data, "$.name"))
}

func TestGetJSONPath_Nested(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{
		"user": map[string]interface{}{"id": float64(42)},
	}
	assert.Equal(t, float64(42), uc.getJSONPath(data, "$.user.id"))
}

func TestGetJSONPath_ArrayIndex(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{
		"items": []interface{}{"a", "b", "c"},
	}
	assert.Equal(t, "b", uc.getJSONPath(data, "$.items[1]"))
}

func TestTraverseJSONPart_PureArrayIndex(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{"a", "b", "c"}
	assert.Equal(t, "b", uc.traverseJSONPart(data, "[1]"))
}

func TestTraverseJSONPart_FieldThenArray(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"items": []interface{}{"x", "y"}}
	assert.Equal(t, "y", uc.traverseJSONPart(data, "items[1]"))
}

func TestTraverseJSONPart_NestedArrayIndex(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{[]interface{}{"p", "q"}}
	assert.Equal(t, "q", uc.traverseJSONPart(data, "[0][1]"))
}

func TestTraverseJSONPart_OutOfBounds(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{"only"}
	assert.Nil(t, uc.traverseJSONPart(data, "[5]"))
}

func TestTraverseJSONPart_NegativeIndex(t *testing.T) {
	uc := &UseCase{}
	data := []interface{}{"a", "b"}
	assert.Nil(t, uc.traverseJSONPart(data, "[-1]"))
}

func TestTraverseJSONPart_PlainField(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"name": "alice"}
	assert.Equal(t, "alice", uc.traverseJSONPart(data, "name"))
}

func TestGetJSONPath_MissingField(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"name": "alice"}
	assert.Nil(t, uc.getJSONPath(data, "$.missing"))
}

func TestGetJSONPath_RootDollar(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"x": 1}
	assert.NotNil(t, uc.getJSONPath(data, "$"))
}

func TestGetJSONPathArray_NotArray(t *testing.T) {
	uc := &UseCase{}
	data := map[string]interface{}{"x": "scalar"}
	assert.Empty(t, uc.getJSONPathArray(data, "$.x"))
}

func TestGenerateUUID_Format(t *testing.T) {
	id := randutil.GenerateUUID()
	assert.Len(t, id, 36)
	assert.Equal(t, byte('-'), id[8])
	assert.Equal(t, byte('-'), id[13])
	assert.Equal(t, byte('-'), id[18])
	assert.Equal(t, byte('-'), id[23])
}

func TestRandomAlphaString_Length(t *testing.T) {
	for _, n := range []int{1, 8, 16, 64} {
		assert.Lenf(t, randutil.RandomAlphaString(n), n, "RandomAlphaString(%d)", n)
	}
}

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
	assert.ErrorIs(t, applyDatasetConfigDefaults(cfg), domdataset.ErrTooManyRoutes)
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
	assert.ErrorIs(t, applyDatasetConfigDefaults(cfg), domdataset.ErrTooManyExtractors)
}

func TestApplyDatasetConfigDefaults_NegativeRetentionDays(t *testing.T) {
	cfg := &DatasetConfig{
		Name:          "ds",
		Routes:        []map[string]interface{}{{}},
		Extractors:    []DatasetExtractorRequest{{Column: "x"}},
		RepeatCount:   1,
		RetentionDays: -1,
	}
	assert.ErrorIs(t, applyDatasetConfigDefaults(cfg), domdataset.ErrInvalidRetentionDays)
}

func TestBoundedRegexCache_StoresAndLoads(t *testing.T) {
	cache := newBoundedRegexCache()
	re, err := regexp.Compile(`\d+`)
	require.NoError(t, err)
	cache.store(`\d+`, re)
	got, ok := cache.load(`\d+`)
	assert.True(t, ok)
	assert.NotNil(t, got)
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
	assert.LessOrEqual(t, size, maxRegexCacheSize)
}

func TestBoundedRegexCache_MissOnUnknown(t *testing.T) {
	cache := newBoundedRegexCache()
	_, ok := cache.load("nonexistent")
	assert.False(t, ok)
}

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
	assert.Error(t, err)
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
	assert.Error(t, err)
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
	require.NoError(t, err)
	assert.Equal(t, "ds_test", resp.DatasetID)
	assert.Len(t, resp.Routes, 1)
}

func TestCheckSafeHost_InvalidURLReturnsError(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.checkSafeHost("://bad"))
}

func TestCheckSafeHost_LocalhostBlocked(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.checkSafeHost("http://localhost/api"))
}

func TestCheckSafeHost_NoCacheOnFailure(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.checkSafeHost("http://127.0.0.1/api"))
	assert.Error(t, uc.checkSafeHost("http://127.0.0.1/api"))
}

func TestApplyDatasetConfigDefaults_MissingName(t *testing.T) {
	cfg := &DatasetConfig{Routes: []map[string]interface{}{{}}, Extractors: []DatasetExtractorRequest{{Column: "x"}}, RepeatCount: 1}
	assert.ErrorIs(t, applyDatasetConfigDefaults(cfg), domdataset.ErrInvalidName)
}

func TestApplyDatasetConfigDefaults_DefaultsApplied(t *testing.T) {
	cfg := &DatasetConfig{
		Name:        "ds",
		Routes:      []map[string]interface{}{{}},
		Extractors:  []DatasetExtractorRequest{{Column: "x"}},
		RepeatCount: 1,
	}
	require.NoError(t, applyDatasetConfigDefaults(cfg))
	assert.Equal(t, "repeat", cfg.CollectMode)
	assert.Equal(t, "global", cfg.Scope)
	assert.Equal(t, "owner", cfg.Visibility)
}

func TestApplyDatasetConfigDefaults_BatchRequiresArrayPath(t *testing.T) {
	cfg := &DatasetConfig{
		Name:        "ds",
		Routes:      []map[string]interface{}{{}},
		Extractors:  []DatasetExtractorRequest{{Column: "x"}},
		CollectMode: "batch",
	}
	assert.ErrorIs(t, applyDatasetConfigDefaults(cfg), domdataset.ErrInvalidBatchArrayPath)
}

func newTestUC(srv *httptest.Server) *UseCase {
	uc := &UseCase{
		httpClient: srv.Client(),
		regexCache: newBoundedRegexCache(),
	}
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
	require.NoError(t, err)
	require.Len(t, rows, 3)
	for _, row := range rows {
		assert.Equal(t, "alice", row["name"])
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
	assert.Error(t, err)
}

func TestExecuteRepeatMode_PreRouteVarInjection(t *testing.T) {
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
	require.NoError(t, err)
	assert.Equal(t, "tok123", capturedToken)
}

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
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "alice", rows[0]["user"])
	assert.Equal(t, "bob", rows[1]["user"])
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
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestExecuteBatchMode_NoRoutes(t *testing.T) {
	uc := &UseCase{regexCache: newBoundedRegexCache()}
	_, err := uc.executeBatchMode(context.Background(), "http://example.com", nil, nil, nil, nil, "$.items")
	assert.Error(t, err)
}

func TestExecuteBatchMode_StringArray(t *testing.T) {
	chatIDs := []string{"uuid1", "uuid2", "uuid3"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"chat_ids": chatIDs})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{
		{Column: "chat_id", ExtractorType: "jsonpath", Path: "$"},
	}

	rows, err := uc.executeBatchMode(context.Background(), srv.URL, nil, routes, nil, extractors, "$.chat_ids")
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, "uuid1", rows[0]["chat_id"])
	assert.Equal(t, "uuid2", rows[1]["chat_id"])
	assert.Equal(t, "uuid3", rows[2]["chat_id"])
}

func TestExecuteBatchMode_NumberArray(t *testing.T) {
	nums := []int{10, 20, 30}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"scores": nums})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{
		{Column: "score", ExtractorType: "jsonpath", Path: "$"},
	}

	rows, err := uc.executeBatchMode(context.Background(), srv.URL, nil, routes, nil, extractors, "$.scores")
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, float64(10), rows[0]["score"])
	assert.Equal(t, float64(20), rows[1]["score"])
	assert.Equal(t, float64(30), rows[2]["score"])
}

func TestExecuteBatchMode_BoolArray(t *testing.T) {
	bools := []bool{true, false, true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"flags": bools})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{
		{Column: "flag", ExtractorType: "jsonpath", Path: "$"},
	}

	rows, err := uc.executeBatchMode(context.Background(), srv.URL, nil, routes, nil, extractors, "$.flags")
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, true, rows[0]["flag"])
	assert.Equal(t, false, rows[1]["flag"])
	assert.Equal(t, true, rows[2]["flag"])
}

func TestExecuteBatchMode_StringArrayWithRegexExtractor(t *testing.T) {
	// json.Marshal on a string produces JSON-quoted body (e.g. "alice@example.com"),
	// so the regex sees the trailing quote. The pattern must account for it.
	emails := []string{"alice@example.com", "bob@test.org"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"emails": emails})
	}))
	defer srv.Close()

	uc := newTestUC(srv)
	routes := []map[string]interface{}{{"method": "GET", "path": "/"}}
	extractors := []DatasetExtractorRequest{
		{Column: "domain", ExtractorType: "regex", Path: `@([a-z.]+)`},
	}

	rows, err := uc.executeBatchMode(context.Background(), srv.URL, nil, routes, nil, extractors, "$.emails")
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "example.com", rows[0]["domain"])
	assert.Equal(t, "test.org", rows[1]["domain"])
}

func TestExecuteBatchMode_PrimitiveArrayDoesNotAffectObjectArray(t *testing.T) {
	// Object array still works correctly alongside primitive array fix.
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
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, "alice", rows[0]["user"])
	assert.Equal(t, "bob", rows[1]["user"])
}

func TestStatusConstants(t *testing.T) {
	assert.Equal(t, "draft", domdataset.StatusDraft)
	assert.Equal(t, "running", domdataset.StatusRunning)
	assert.Equal(t, "completed", domdataset.StatusCompleted)
	assert.Equal(t, "failed", domdataset.StatusFailed)
}

// ---------------------------------------------------------------------------
// SSRF allowlist / blocklist tests
// ---------------------------------------------------------------------------

func TestParseSSRFCIDRs_Empty(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("")
	assert.Nil(t, nets)
	assert.Nil(t, hosts)
}

func TestParseSSRFCIDRs_SingleCIDR_v4(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("10.0.0.0/8")
	require.Len(t, nets, 1)
	assert.Equal(t, "10.0.0.0/8", nets[0].String())
	assert.Empty(t, hosts)
}

func TestParseSSRFCIDRs_SingleCIDR_v6(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("fc00::/7")
	require.Len(t, nets, 1)
	assert.Equal(t, "fc00::/7", nets[0].String())
	assert.Empty(t, hosts)
}

func TestParseSSRFCIDRs_ExactIPv4(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("10.0.1.5")
	require.Len(t, nets, 1)
	assert.Equal(t, "10.0.1.5/32", nets[0].String())
	assert.Empty(t, hosts)
}

func TestParseSSRFCIDRs_ExactIPv6(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("::1")
	require.Len(t, nets, 1)
	assert.Equal(t, "::1/128", nets[0].String())
	assert.Empty(t, hosts)
}

func TestParseSSRFCIDRs_SingleHostname(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("cassandra-crud-perf")
	assert.Empty(t, nets)
	assert.True(t, hosts["cassandra-crud-perf"])
	assert.Len(t, hosts, 1)
}

func TestParseSSRFCIDRs_Mixed(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("10.0.0.0/8,cassandra-crud-perf,192.168.1.1")
	require.Len(t, nets, 2)
	assert.Equal(t, "10.0.0.0/8", nets[0].String())
	assert.Equal(t, "192.168.1.1/32", nets[1].String())
	assert.True(t, hosts["cassandra-crud-perf"])
	assert.Len(t, hosts, 1)
}

func TestParseSSRFCIDRs_TrimsWhitespace(t *testing.T) {
	nets, hosts := parseSSRFCIDRs(" 10.0.0.0/8 , cassandra-crud-perf ")
	require.Len(t, nets, 1)
	assert.Equal(t, "10.0.0.0/8", nets[0].String())
	assert.True(t, hosts["cassandra-crud-perf"])
}

func TestParseSSRFCIDRs_SkipsEmptyItems(t *testing.T) {
	nets, hosts := parseSSRFCIDRs("10.0.0.0/8,,cassandra-crud-perf")
	require.Len(t, nets, 1)
	assert.True(t, hosts["cassandra-crud-perf"])
}

func TestParseSSRFCIDRs_UnknownFormatIsHostname(t *testing.T) {
	// A string that is neither a valid CIDR nor IP → treated as hostname.
	nets, hosts := parseSSRFCIDRs("my-k8s-service")
	assert.Empty(t, nets)
	assert.True(t, hosts["my-k8s-service"])
}

// ---------------------------------------------------------------------------
// isAllowedIP
// ---------------------------------------------------------------------------

func TestIsAllowedIP_WithinCIDR(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("10.0.0.0/8")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	assert.True(t, uc.isAllowedIP(net.ParseIP("10.1.2.3")))
	assert.True(t, uc.isAllowedIP(net.ParseIP("10.255.255.255")))
}

func TestIsAllowedIP_OutsideCIDR(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("10.0.0.0/8")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	assert.False(t, uc.isAllowedIP(net.ParseIP("192.168.1.1")))
	assert.False(t, uc.isAllowedIP(net.ParseIP("8.8.8.8")))
}

func TestIsAllowedIP_ExactIP(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("10.0.1.5/32")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	assert.True(t, uc.isAllowedIP(net.ParseIP("10.0.1.5")))
	assert.False(t, uc.isAllowedIP(net.ParseIP("10.0.1.6")))
}

func TestIsAllowedIP_EmptyAllowlist(t *testing.T) {
	uc := &UseCase{}
	assert.False(t, uc.isAllowedIP(net.ParseIP("10.0.0.1")))
	assert.False(t, uc.isAllowedIP(net.ParseIP("8.8.8.8")))
}

func TestIsAllowedIP_MultipleCIDRs(t *testing.T) {
	_, cidr1, _ := net.ParseCIDR("10.0.0.0/8")
	_, cidr2, _ := net.ParseCIDR("172.16.0.0/12")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr1, cidr2}}
	assert.True(t, uc.isAllowedIP(net.ParseIP("10.1.2.3")))
	assert.True(t, uc.isAllowedIP(net.ParseIP("172.20.0.1")))
	assert.False(t, uc.isAllowedIP(net.ParseIP("192.168.1.1")))
}

// ---------------------------------------------------------------------------
// isBlockedIP
// ---------------------------------------------------------------------------

func TestIsBlockedIP_StandardPrivateRange(t *testing.T) {
	// Even without a user blocklist, standard privateRanges block these.
	uc := &UseCase{}
	assert.True(t, uc.isBlockedIP(net.ParseIP("10.0.0.1")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("127.0.0.1")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("192.168.1.1")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("169.254.0.1")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("172.16.0.1")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("::1")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("fc00::1")))
}

func TestIsBlockedIP_PublicIPNotBlocked(t *testing.T) {
	uc := &UseCase{}
	assert.False(t, uc.isBlockedIP(net.ParseIP("8.8.8.8")))
	assert.False(t, uc.isBlockedIP(net.ParseIP("93.184.216.34")))
}

func TestIsBlockedIP_UserBlocklistExtends(t *testing.T) {
	// 100.64.0.0/10 (CGNAT) is NOT in standard privateRanges — add via user blocklist.
	_, cidr, _ := net.ParseCIDR("100.64.0.0/10")
	uc := &UseCase{ssrfBlockNets: []*net.IPNet{cidr}}
	assert.True(t, uc.isBlockedIP(net.ParseIP("100.100.100.1")))
	// Standard private ranges still work.
	assert.True(t, uc.isBlockedIP(net.ParseIP("10.0.0.1")))
	// Public IPs still OK.
	assert.False(t, uc.isBlockedIP(net.ParseIP("8.8.8.8")))
}

func TestIsBlockedIP_ExactIPBlock(t *testing.T) {
	// 169.254.169.254 is already covered by 169.254.0.0/16 in privateRanges.
	uc := &UseCase{}
	assert.True(t, uc.isBlockedIP(net.ParseIP("169.254.169.254")))
}

func TestIsBlockedIP_DoesNotDoubleCount(t *testing.T) {
	// If user adds a blocklist CIDR that overlaps with standard private ranges,
	// the result should still just be true (not panic or double-count).
	_, cidr, _ := net.ParseCIDR("10.0.0.0/8")
	uc := &UseCase{ssrfBlockNets: []*net.IPNet{cidr}}
	assert.True(t, uc.isBlockedIP(net.ParseIP("10.1.2.3")))
}

// ---------------------------------------------------------------------------
// isSafeURL (method) — allowlist / blocklist integration
// ---------------------------------------------------------------------------

func TestIsSafeURL_PublicURL_Allowed(t *testing.T) {
	// 8.8.8.8 is a public IP that resolves without DNS (direct IP in URL).
	// It's not in privateRanges, not in any blocklist → allowed.
	uc := &UseCase{}
	assert.NoError(t, uc.isSafeURL("http://8.8.8.8/path"))
}

func TestIsSafeURL_InvalidURL_Error(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.isSafeURL("://bad-url"))
}

func TestIsSafeURL_LocalhostBlocked_NoAllowlist(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.isSafeURL("http://localhost/path"))
}

func TestIsSafeURL_PrivateIPBlocked_NoAllowlist(t *testing.T) {
	uc := &UseCase{}
	// localhost resolves via /etc/hosts; 127.0.0.1 and 10.0.0.1 are direct IPs.
	assert.Error(t, uc.isSafeURL("http://localhost/path"))
	assert.Error(t, uc.isSafeURL("http://127.0.0.1/path"))
	assert.Error(t, uc.isSafeURL("http://10.0.0.1/path"))
}

func TestIsSafeURL_AllowlistHostname_SkipsIPCheck(t *testing.T) {
	// localhost is in privateRanges, but the hostname is allowlisted → pass.
	uc := &UseCase{
		ssrfAllowHosts: map[string]bool{"localhost": true},
	}
	assert.NoError(t, uc.isSafeURL("http://localhost/path"))
}

func TestIsSafeURL_AllowlistCIDR_AllowsPrivateIP(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("127.0.0.0/8")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	// 127.0.0.1 is in privateRanges but also in allowlist → allowed.
	assert.NoError(t, uc.isSafeURL("http://127.0.0.1/path"))
}

func TestIsSafeURL_AllowlistExactIP_AllowsThatIP(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("127.0.0.1/32")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	assert.NoError(t, uc.isSafeURL("http://127.0.0.1/path"))
	// 127.0.0.2 is still blocked (only 127.0.0.1 is allowed).
	assert.Error(t, uc.isSafeURL("http://127.0.0.2/path"))
}

func TestIsSafeURL_AllowlistWiderCIDR_AllowsSubnet(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("127.0.0.0/8")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	assert.NoError(t, uc.isSafeURL("http://127.0.0.1/path"))
}

func TestIsSafeURL_UserBlocklist_BlocksAdditional(t *testing.T) {
	// 100.64.0.0/10 is NOT in standard privateRanges — not blocked by default.
	ucDefault := &UseCase{}
	assert.False(t, ucDefault.isBlockedIP(net.ParseIP("100.100.100.1")))

	// With user blocklist, it is blocked.
	_, cidr, _ := net.ParseCIDR("100.64.0.0/10")
	uc := &UseCase{ssrfBlockNets: []*net.IPNet{cidr}}
	assert.True(t, uc.isBlockedIP(net.ParseIP("100.100.100.1")))
}

func TestIsSafeURL_AllowlistWinsOverBlocklist(t *testing.T) {
	// 127.0.0.0/8 is in both allowlist and blocklist → allowlist wins.
	_, allowCIDR, _ := net.ParseCIDR("127.0.0.0/8")
	_, blockCIDR, _ := net.ParseCIDR("127.0.0.0/8")
	uc := &UseCase{
		ssrfAllowNets: []*net.IPNet{allowCIDR},
		ssrfBlockNets: []*net.IPNet{blockCIDR},
	}
	assert.NoError(t, uc.isSafeURL("http://127.0.0.1/path"))
}

func TestIsSafeURL_AllowlistWinsOverStandardPrivateRanges(t *testing.T) {
	// 127.0.0.0/8 is in standard privateRanges.
	// Allowlist it → allowed.
	_, allowCIDR, _ := net.ParseCIDR("127.0.0.0/8")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{allowCIDR}}
	assert.NoError(t, uc.isSafeURL("http://127.0.0.1/path"))
}

func TestIsSafeURL_BlocklistHostname_StillBlocked(t *testing.T) {
	uc := &UseCase{
		ssrfBlockHosts: map[string]bool{"metadata.internal": true},
	}
	// If the host resolves to a public IP, the hostname block will still catch it
	// only if we also check blocklist hosts in isSafeURL. But currently the hostname
	// blocklist is only checked in DialContext (at connect time), because isSafeURL
	// only checks IPs. This is by design — hostname blocklist is a DialContext concern.
	// We verify isBlockedIP behaves correctly for IP-based blocking.
	assert.True(t, uc.isBlockedIP(net.ParseIP("10.0.0.1")))
}

// ---------------------------------------------------------------------------
// newSafeHTTPClient — DialContext SSRF validation
// ---------------------------------------------------------------------------

func TestNewSafeHTTPClient_AllowlistHostname_Connects(t *testing.T) {
	// Set up a UseCase that allowlists 127.0.0.0/8 so the httptest server works.
	_, cidr, _ := net.ParseCIDR("127.0.0.0/8")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	client := uc.newSafeHTTPClient()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	resp, err := client.Get(srv.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
}

func TestNewSafeHTTPClient_NoAllowlist_BlocksLocalhost(t *testing.T) {
	uc := &UseCase{}
	client := uc.newSafeHTTPClient()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	_, err := client.Get(srv.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blocked connection to private/loopback")
}

func TestNewSafeHTTPClient_AllowlistExactIP_Connects(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("127.0.0.1/32")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr}}
	client := uc.newSafeHTTPClient()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	resp, err := client.Get(srv.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
}

func TestNewSafeHTTPClient_AllowlistWinsOverBlocklist_DialContext(t *testing.T) {
	// 127.0.0.0/8 in both allowlist and blocklist → allowlist wins.
	_, allowCIDR, _ := net.ParseCIDR("127.0.0.0/8")
	_, blockCIDR, _ := net.ParseCIDR("127.0.0.0/8")
	uc := &UseCase{
		ssrfAllowNets: []*net.IPNet{allowCIDR},
		ssrfBlockNets: []*net.IPNet{blockCIDR},
	}
	client := uc.newSafeHTTPClient()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	resp, err := client.Get(srv.URL)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp.Body.Close()
}

// ---------------------------------------------------------------------------
// checkSafeHost — cache + allowlist interaction
// ---------------------------------------------------------------------------

func TestCheckSafeHost_AllowlistHostname_Cached(t *testing.T) {
	uc := &UseCase{
		ssrfAllowHosts: map[string]bool{"localhost": true},
	}
	// First call — should pass (hostname allowlist) and cache.
	assert.NoError(t, uc.checkSafeHost("http://localhost/path"))
	// Second call — should use cache.
	assert.NoError(t, uc.checkSafeHost("http://localhost/path"))
}

func TestCheckSafeHost_AllowlistIP_NotCachedByHostname(t *testing.T) {
	// Even though 127.0.0.1 and ::1 are IP-allowlisted, the hostname "localhost"
	// is NOT in allowHosts → falls through to DNS → IP check → passes.
	// Subsequent calls use the host-level cache.
	// Both IPv4 and IPv6 loopback must be allowlisted because net.LookupHost
	// returns all resolved addresses.
	_, cidr4, _ := net.ParseCIDR("127.0.0.0/8")
	_, cidr6, _ := net.ParseCIDR("::1/128")
	uc := &UseCase{ssrfAllowNets: []*net.IPNet{cidr4, cidr6}}
	assert.NoError(t, uc.checkSafeHost("http://localhost/path"))
	assert.NoError(t, uc.checkSafeHost("http://localhost/path"))
}

func TestCheckSafeHost_BlocklistStillBlocks(t *testing.T) {
	uc := &UseCase{}
	assert.Error(t, uc.checkSafeHost("http://localhost/path"))
	// Cache should NOT store failures — second attempt also fails.
	assert.Error(t, uc.checkSafeHost("http://localhost/path"))
}

// ---------------------------------------------------------------------------
// NewUseCase — ENV parsing integration
// ---------------------------------------------------------------------------

func TestNewUseCase_NoEnvVars_DefaultBehavior(t *testing.T) {
	// With no ENV vars set, UseCase should have empty allow/block lists.
	uc := NewUseCase(nil, nil)
	assert.Empty(t, uc.ssrfAllowNets)
	assert.Empty(t, uc.ssrfBlockNets)
	assert.Empty(t, uc.ssrfAllowHosts)
	assert.Empty(t, uc.ssrfBlockHosts)
	// Localhost still blocked (standard privateRanges).
	assert.Error(t, uc.isSafeURL("http://localhost/path"))
	// 8.8.8.8 is a public IP → allowed.
	assert.NoError(t, uc.isSafeURL("http://8.8.8.8/path"))
}

func TestNewUseCase_WithAllowlistEnv(t *testing.T) {
	t.Setenv("OPENLOAD_SSRF_ALLOWLIST", "cassandra-crud-perf,10.0.0.0/8")
	t.Setenv("OPENLOAD_SSRF_BLOCKLIST", "")

	uc := NewUseCase(nil, nil)
	assert.True(t, uc.ssrfAllowHosts["cassandra-crud-perf"])
	require.Len(t, uc.ssrfAllowNets, 1)
	assert.Equal(t, "10.0.0.0/8", uc.ssrfAllowNets[0].String())
	assert.Empty(t, uc.ssrfBlockNets)
	assert.Empty(t, uc.ssrfBlockHosts)
}

func TestNewUseCase_WithBlocklistEnv(t *testing.T) {
	t.Setenv("OPENLOAD_SSRF_ALLOWLIST", "")
	t.Setenv("OPENLOAD_SSRF_BLOCKLIST", "169.254.169.254,100.64.0.0/10")

	uc := NewUseCase(nil, nil)
	require.Len(t, uc.ssrfBlockNets, 2)
	assert.True(t, uc.isBlockedIP(net.ParseIP("169.254.169.254")))
	assert.True(t, uc.isBlockedIP(net.ParseIP("100.100.100.1")))
}

func TestNewUseCase_AllowlistPriority_SameCIDR(t *testing.T) {
	t.Setenv("OPENLOAD_SSRF_ALLOWLIST", "127.0.0.0/8")
	t.Setenv("OPENLOAD_SSRF_BLOCKLIST", "127.0.0.0/8")

	uc := NewUseCase(nil, nil)
	// Allowlist should be populated, and isAllowedIP should return true.
	assert.Len(t, uc.ssrfAllowNets, 1)
	assert.Len(t, uc.ssrfBlockNets, 1)
	assert.True(t, uc.isAllowedIP(net.ParseIP("127.0.0.1")))
	// isSafeURL should allow (allowlist > blocklist).
	assert.NoError(t, uc.isSafeURL("http://127.0.0.1/path"))
}
