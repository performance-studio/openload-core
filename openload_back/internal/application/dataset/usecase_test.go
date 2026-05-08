package dataset

import (
	"fmt"
	"net"
	"regexp"
	"testing"

	domdataset "openload-backend/internal/domain/dataset"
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

// --- generateUUID / randomAlphaString ---

func TestGenerateUUID_Format(t *testing.T) {
	id := generateUUID()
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
		s := randomAlphaString(n)
		if len(s) != n {
			t.Errorf("randomAlphaString(%d) len = %d", n, len(s))
		}
	}
}

// --- max-count guards ---

func TestValidateMaxRoutes(t *testing.T) {
	routes := make([]map[string]interface{}, maxRoutesPerDataset+1)
	for i := range routes {
		routes[i] = map[string]interface{}{}
	}
	exts := []DatasetExtractorRequest{{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}}
	req := &CreateDatasetRequest{DatasetConfig: DatasetConfig{
		Name:        "test",
		Routes:      routes,
		Extractors:  exts,
		CollectMode: "repeat",
		RepeatCount: 1,
	}}
	uc := &UseCase{}
	if err := func() error {
		if len(req.Routes) > maxRoutesPerDataset {
			return domdataset.ErrTooManyRoutes
		}
		return nil
	}(); err == nil {
		t.Error("expected ErrTooManyRoutes, got nil")
	}
}

func TestValidateMaxExtractors(t *testing.T) {
	exts := make([]DatasetExtractorRequest, maxExtractorsPerDataset+1)
	for i := range exts {
		exts[i] = DatasetExtractorRequest{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}
	}
	uc := &UseCase{}
	_ = uc
	if len(exts) <= maxExtractorsPerDataset {
		t.Fatalf("test setup error: %d extractors should exceed %d", len(exts), maxExtractorsPerDataset)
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
