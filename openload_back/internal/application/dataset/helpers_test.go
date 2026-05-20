package dataset

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domdataset "openload-backend/internal/domain/dataset"
)

// -- isValidTargetURL (additional cases) ---------------------------------------

func TestIsValidTargetURL_HTTP_Valid(t *testing.T) {
	t.Parallel()
	assert.True(t, isValidTargetURL("http://example.com"))
}

func TestIsValidTargetURL_HTTPS_Valid(t *testing.T) {
	t.Parallel()
	assert.True(t, isValidTargetURL("https://api.example.com"))
}

func TestIsValidTargetURL_NoScheme_Invalid(t *testing.T) {
	t.Parallel()
	assert.False(t, isValidTargetURL("example.com"))
}

func TestIsValidTargetURL_FTPScheme_Invalid(t *testing.T) {
	t.Parallel()
	assert.False(t, isValidTargetURL("ftp://example.com"))
}

func TestIsValidTargetURL_WithUserinfo_Invalid(t *testing.T) {
	t.Parallel()
	assert.False(t, isValidTargetURL("https://user@example.com"))
}

func TestIsValidTargetURL_EmptyHost_Invalid(t *testing.T) {
	t.Parallel()
	assert.False(t, isValidTargetURL("http://"))
}

// -- applyDatasetConfigDefaults (additional cases) ----------------------------

func TestApplyDatasetConfigDefaults2_MissingName_ReturnsError(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.Name = ""
	assert.ErrorIs(t, applyDatasetConfigDefaults(&cfg), domdataset.ErrInvalidName)
}

func TestApplyDatasetConfigDefaults2_NoRoutes_ReturnsError(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.Routes = nil
	assert.ErrorIs(t, applyDatasetConfigDefaults(&cfg), domdataset.ErrInvalidRoutes)
}

func TestApplyDatasetConfigDefaults2_NoExtractors_ReturnsError(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.Extractors = nil
	assert.ErrorIs(t, applyDatasetConfigDefaults(&cfg), domdataset.ErrInvalidExtractors)
}

func TestApplyDatasetConfigDefaults2_InvalidTargetURL_ReturnsError(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.TargetURL = "not-a-url"
	assert.ErrorIs(t, applyDatasetConfigDefaults(&cfg), domdataset.ErrInvalidTargetURL)
}

func TestApplyDatasetConfigDefaults2_DefaultsCollectMode(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.CollectMode = ""
	require.NoError(t, applyDatasetConfigDefaults(&cfg))
	assert.Equal(t, "repeat", cfg.CollectMode)
}

func TestApplyDatasetConfigDefaults2_DefaultsScope(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.Scope = ""
	require.NoError(t, applyDatasetConfigDefaults(&cfg))
	assert.Equal(t, "global", cfg.Scope)
}

func TestApplyDatasetConfigDefaults2_DefaultsVisibility(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.Visibility = ""
	require.NoError(t, applyDatasetConfigDefaults(&cfg))
	assert.Equal(t, "owner", cfg.Visibility)
}

func TestApplyDatasetConfigDefaults2_RepeatCount_Zero_ReturnsError(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.RepeatCount = 0
	assert.ErrorIs(t, applyDatasetConfigDefaults(&cfg), domdataset.ErrRepeatCountOutOfRange)
}

func TestApplyDatasetConfigDefaults2_BatchMode_WithArrayPath_Succeeds(t *testing.T) {
	t.Parallel()
	cfg := goodConfig()
	cfg.CollectMode = "batch"
	cfg.BatchArrayPath = "$.items"
	require.NoError(t, applyDatasetConfigDefaults(&cfg))
}

// -- getCompiledRegex & extract (additional cases) ----------------------------

func newUCForTest() *UseCase {
	return &UseCase{regexCache: newBoundedRegexCache()}
}

func TestGetCompiledRegex_Valid(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	re, err := uc.getCompiledRegex(`(\d+)`)
	require.NoError(t, err)
	require.NotNil(t, re)
}

func TestGetCompiledRegex_CachesResult(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	re1, err := uc.getCompiledRegex(`\w+`)
	require.NoError(t, err)
	re2, _ := uc.getCompiledRegex(`\w+`)
	assert.Same(t, re1, re2)
}

func TestGetCompiledRegex_Invalid_ReturnsError(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	_, err := uc.getCompiledRegex(`(invalid`)
	assert.Error(t, err)
}

func TestExtract_RegexMatch(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ext := DatasetExtractorRequest{ExtractorType: "regex", Path: `id=(\d+)`}
	got := uc.extract(`id=42&name=foo`, ext)
	assert.Equal(t, "42", got)
}

func TestExtract_RegexNoMatch_ReturnsNil(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ext := DatasetExtractorRequest{ExtractorType: "regex", Path: `token=(\w+)`}
	got := uc.extract(`no token here`, ext)
	assert.Nil(t, got)
}

func TestExtract_JSONPath_Match(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ext := DatasetExtractorRequest{ExtractorType: "jsonpath", Path: "$.name"}
	got := uc.extract(`{"name":"alice"}`, ext)
	assert.Equal(t, "alice", got)
}

func TestExtract_JSONPath_NotJSON_ReturnsNil(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ext := DatasetExtractorRequest{ExtractorType: "jsonpath", Path: "$.name"}
	got := uc.extract(`not json`, ext)
	assert.Nil(t, got)
}

func TestExtract_InvalidRegex_ReturnsNil(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ext := DatasetExtractorRequest{ExtractorType: "regex", Path: `(invalid`}
	got := uc.extract(`anything`, ext)
	assert.Nil(t, got)
}

// -- resolveTemplates (additional cases) --------------------------------------

func TestResolveTemplates2_ISODate_Format(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	got := uc.resolveTemplates("{{iso_date}}", nil)
	_, err := time.Parse("2006-01-02", got)
	require.NoError(t, err, "iso_date should produce YYYY-MM-DD: %q", got)
}

func TestResolveTemplates2_UnknownVar_LeftAsIs(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	got := uc.resolveTemplates("{{missing}}", nil)
	assert.Equal(t, "{{missing}}", got)
}

func TestResolveTemplates2_RandomEmail_HasAtSign(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	got := uc.resolveTemplates("{{random_email}}", nil)
	assert.Contains(t, got, "@")
}

// -- entityToResponse (additional cases) --------------------------------------

func TestEntityToResponse2_SampleRowsCapped5(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ds := &domdataset.Dataset{
		DatasetID:      "ds_2",
		RoutesJSON:     `[]`,
		ExtractorsJSON: `[]`,
		ColumnsJSON:    `[]`,
		RowsJSON:       `[{"a":1},{"a":2},{"a":3},{"a":4},{"a":5},{"a":6},{"a":7}]`,
	}
	resp, err := uc.entityToResponse(ds)
	require.NoError(t, err)
	assert.Len(t, resp.SampleRows, 5)
}

func TestEntityToResponse2_ColumnsPopulated(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ds := &domdataset.Dataset{
		DatasetID:      "ds_3",
		Name:           "Test",
		RoutesJSON:     `[{"method":"GET"}]`,
		ExtractorsJSON: `[]`,
		ColumnsJSON:    `["id","name"]`,
		RowsJSON:       `[]`,
	}
	resp, err := uc.entityToResponse(ds)
	require.NoError(t, err)
	assert.Equal(t, []string{"id", "name"}, resp.Columns)
}

// -- toDatasetRoute -----------------------------------------------------------

func TestToDatasetRoute_Defaults_WhenEmpty(t *testing.T) {
	t.Parallel()
	r := toDatasetRoute(map[string]interface{}{})
	assert.Equal(t, "GET", r.Method)
	assert.Equal(t, "/", r.Path)
}

func TestToDatasetRoute_SetsMethodAndPath(t *testing.T) {
	t.Parallel()
	r := toDatasetRoute(map[string]interface{}{"method": "POST", "path": "/api"})
	assert.Equal(t, "POST", r.Method)
	assert.Equal(t, "/api", r.Path)
}

func TestToDatasetRoute_ParsesHeaders(t *testing.T) {
	t.Parallel()
	raw := map[string]interface{}{
		"headers": []interface{}{
			map[string]interface{}{"key": "X-Token", "value": "abc"},
		},
	}
	r := toDatasetRoute(raw)
	require.Len(t, r.Headers, 1)
	assert.Equal(t, "X-Token", r.Headers[0].Key)
	assert.Equal(t, "abc", r.Headers[0].Value)
}

func TestToDatasetRoute_ParsesQueryParams(t *testing.T) {
	t.Parallel()
	raw := map[string]interface{}{
		"query_params": []interface{}{
			map[string]interface{}{"key": "q", "value": "search"},
		},
	}
	r := toDatasetRoute(raw)
	require.Len(t, r.QueryParams, 1)
	assert.Equal(t, "q", r.QueryParams[0].Key)
}

func TestToDatasetRoute_ParsesBodyPayload(t *testing.T) {
	t.Parallel()
	raw := map[string]interface{}{
		"body_payload": map[string]interface{}{"content_type": "application/json", "text_body": `{"x":1}`},
	}
	r := toDatasetRoute(raw)
	require.NotNil(t, r.BodyPayload)
	assert.Equal(t, "application/json", r.BodyPayload.ContentType)
}

func TestToDatasetRoute_TimeoutMS_Float(t *testing.T) {
	t.Parallel()
	raw := map[string]interface{}{"timeout_ms": float64(5000)}
	r := toDatasetRoute(raw)
	assert.Equal(t, float64(5000), r.TimeoutMS)
}

// -- unmarshalRoutes ----------------------------------------------------------

func TestUnmarshalRoutes_ValidData(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ds := &domdataset.Dataset{
		RoutesJSON:     `[{"method":"GET","path":"/a"}]`,
		ExtractorsJSON: `[{"column":"id","extractor_type":"jsonpath","path":"$.id"}]`,
	}
	main, _, _, extractors, err := uc.unmarshalRoutes(ds)
	require.NoError(t, err)
	assert.Len(t, main, 1)
	assert.Len(t, extractors, 1)
}

func TestUnmarshalRoutes_CorruptRoutesJSON_ReturnsError(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ds := &domdataset.Dataset{RoutesJSON: `not json`, ExtractorsJSON: `[]`}
	_, _, _, _, err := uc.unmarshalRoutes(ds)
	assert.Error(t, err)
}

func TestUnmarshalRoutes_CorruptExtractorsJSON_ReturnsError(t *testing.T) {
	t.Parallel()
	uc := newUCForTest()
	ds := &domdataset.Dataset{RoutesJSON: `[]`, ExtractorsJSON: `not json`}
	_, _, _, _, err := uc.unmarshalRoutes(ds)
	assert.Error(t, err)
}

// -- helpers ------------------------------------------------------------------

func goodConfig() DatasetConfig {
	return DatasetConfig{
		Name:        "My Dataset",
		TargetURL:   "https://api.example.com",
		CollectMode: "repeat",
		RepeatCount: 5,
		Scope:       "global",
		Visibility:  "owner",
		Routes:      []map[string]interface{}{{"method": "GET", "path": "/items"}},
		Extractors:  []DatasetExtractorRequest{{Column: "id", ExtractorType: "jsonpath", Path: "$.id"}},
	}
}
