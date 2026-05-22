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
	assert.Error(t, isSafeURL("://bad-url"))
}

func TestIsSafeURL_LocalhostBlocked(t *testing.T) {
	assert.Error(t, isSafeURL("http://localhost/path"))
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

func TestStatusConstants(t *testing.T) {
	assert.Equal(t, "draft", domdataset.StatusDraft)
	assert.Equal(t, "running", domdataset.StatusRunning)
	assert.Equal(t, "completed", domdataset.StatusCompleted)
	assert.Equal(t, "failed", domdataset.StatusFailed)
}
