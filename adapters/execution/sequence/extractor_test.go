package sequence

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateRule_Status_AlwaysValid(t *testing.T) {
	t.Parallel()
	assert.NoError(t, (&Extractor{Source: "status", Rule: ""}).ValidateRule())
}

func TestValidateRule_Body_ValidRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `"token":"([^"]+)"`}
	require.NoError(t, e.ValidateRule())
	assert.NotNil(t, e.compiledRegex)
}

func TestValidateRule_Header_ValidRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `Bearer (.+)`}
	require.NoError(t, e.ValidateRule())
	assert.NotNil(t, e.compiledRegex)
}

func TestValidateRule_InvalidRegex(t *testing.T) {
	t.Parallel()
	assert.Error(t, (&Extractor{Source: "body", Rule: `(unclosed`}).ValidateRule())
}

func TestValidateRule_RuleTooLong(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: strings.Repeat("a", 10001)}
	err := e.ValidateRule()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too long")
}

func TestValidateRule_RuleExactly10000Chars_Valid(t *testing.T) {
	t.Parallel()
	assert.NoError(t, (&Extractor{Source: "body", Rule: strings.Repeat("a", 10000)}).ValidateRule())
}

func TestValidateRule_UnknownSource_DoesNotCompileRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "unknown", Rule: `(.+)`}
	require.NoError(t, e.ValidateRule())
	assert.Nil(t, e.compiledRegex)
}

func TestExtract_Status_ReturnsCodeAsString(t *testing.T) {
	t.Parallel()
	val, err := (&Extractor{Source: "status"}).Extract(200, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "200", val)
}

func TestExtract_Status_404(t *testing.T) {
	t.Parallel()
	val, err := (&Extractor{Source: "status"}).Extract(404, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "404", val)
}

func TestExtract_Header_MatchesCaptureGroup(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `Bearer (.+)`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, map[string][]string{"Authorization": {"Bearer abc123"}}, nil)
	require.NoError(t, err)
	assert.Equal(t, "abc123", val)
}

func TestExtract_Header_NoMatch_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `Bearer (.+)`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, map[string][]string{"Content-Type": {"application/json"}}, nil)
	require.NoError(t, err)
	assert.Empty(t, val)
}

func TestExtract_Header_NilHeaders_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `(.+)`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, val)
}

func TestExtract_Header_MultipleHeaders_FirstMatchWins(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `token=(\w+)`}
	_ = e.ValidateRule()
	headers := map[string][]string{
		"X-Token": {"token=first"},
		"X-Other": {"token=second"},
	}
	val, err := e.Extract(200, headers, nil)
	require.NoError(t, err)
	assert.True(t, val == "first" || val == "second", "want 'first' or 'second', got %q", val)
}

func TestExtract_Header_NotValidated_ReturnsError(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `(.+)`}
	_, err := e.Extract(200, map[string][]string{"X-Foo": {"bar"}}, nil)
	assert.Error(t, err, "expected error when compiledRegex is nil")
}

func TestExtract_Body_JSONPath_StringValue(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.token`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`{"token": "xyz789"}`))
	require.NoError(t, err)
	assert.Equal(t, "xyz789", val)
}

func TestExtract_Body_JSONPath_NumericValue(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.count`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`{"count": 42}`))
	require.NoError(t, err)
	assert.Equal(t, "42", val)
}

func TestExtract_Body_JSONPath_BoolValue(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.active`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`{"active": true}`))
	require.NoError(t, err)
	assert.Equal(t, "true", val)
}

func TestExtract_Body_JSONPath_NestedField(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.data.id`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`{"data": {"id": "nested-id"}}`))
	require.NoError(t, err)
	assert.Equal(t, "nested-id", val)
}

func TestExtract_Body_JSONPath_MissingKey_FallsBackToRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `"fallback":"([^"]+)"`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`{"fallback":"regexmatch"}`))
	require.NoError(t, err)
	assert.Equal(t, "regexmatch", val)
}

func TestExtract_Body_Regex_PlainText(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `session_id=(\w+)`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`HTTP/1.1 200 OK\r\nSet-Cookie: session_id=abc456; Path=/`))
	require.NoError(t, err)
	assert.Equal(t, "abc456", val)
}

func TestExtract_Body_Regex_NoCaptureGroup_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `no_capture`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte(`no_capture_here`))
	require.NoError(t, err)
	assert.Empty(t, val)
}

func TestExtract_Body_EmptyBody_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.token`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte{})
	require.NoError(t, err)
	assert.Empty(t, val)
}

func TestExtract_Body_NotValidated_ReturnsError(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `no_jsonpath_no_compile`}
	_, err := e.Extract(200, nil, []byte(`not json`))
	assert.Error(t, err, "expected error when compiledRegex is nil")
}

func TestExtract_UnknownSource_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	val, err := (&Extractor{Source: "grpc", Rule: "anything"}).Extract(200, nil, []byte(`data`))
	require.NoError(t, err)
	assert.Empty(t, val)
}

func TestStringify_String(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "hello", stringify("hello"))
}

func TestStringify_Float(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "3.14", stringify(float64(3.14)))
}

func TestStringify_FloatInteger(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "42", stringify(float64(42)))
}

func TestStringify_BoolTrue(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "true", stringify(true))
}

func TestStringify_BoolFalse(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "false", stringify(false))
}

func TestStringify_Map_ProducesJSON(t *testing.T) {
	t.Parallel()
	assert.Contains(t, stringify(map[string]interface{}{"k": "v"}), `"k"`)
}
