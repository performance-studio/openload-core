package sequence

import (
	"strings"
	"testing"
)

// -- ValidateRule -------------------------------------------------------------

func TestValidateRule_Status_AlwaysValid(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "status", Rule: ""}
	if err := e.ValidateRule(); err != nil {
		t.Errorf("status extractor with empty rule: unexpected error: %v", err)
	}
}

func TestValidateRule_Body_ValidRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `"token":"([^"]+)"`}
	if err := e.ValidateRule(); err != nil {
		t.Errorf("valid regex: unexpected error: %v", err)
	}
	if e.compiledRegex == nil {
		t.Error("compiledRegex should be non-nil after ValidateRule")
	}
}

func TestValidateRule_Header_ValidRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `Bearer (.+)`}
	if err := e.ValidateRule(); err != nil {
		t.Errorf("valid regex: unexpected error: %v", err)
	}
	if e.compiledRegex == nil {
		t.Error("compiledRegex should be non-nil after ValidateRule")
	}
}

func TestValidateRule_InvalidRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `(unclosed`}
	if err := e.ValidateRule(); err == nil {
		t.Error("invalid regex: expected error, got nil")
	}
}

func TestValidateRule_RuleTooLong(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: strings.Repeat("a", 10001)}
	err := e.ValidateRule()
	if err == nil {
		t.Error("rule >10000 chars: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "too long") {
		t.Errorf("error should mention 'too long', got: %v", err)
	}
}

func TestValidateRule_RuleExactly10000Chars_Valid(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: strings.Repeat("a", 10000)}
	if err := e.ValidateRule(); err != nil {
		t.Errorf("rule exactly 10000 chars should be valid: %v", err)
	}
}

func TestValidateRule_UnknownSource_DoesNotCompileRegex(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "unknown", Rule: `(.+)`}
	if err := e.ValidateRule(); err != nil {
		t.Errorf("unknown source: unexpected error: %v", err)
	}
	if e.compiledRegex != nil {
		t.Error("unknown source should not compile regex")
	}
}

// -- Extract: status source ---------------------------------------------------

func TestExtract_Status_ReturnsCodeAsString(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "status"}
	val, err := e.Extract(200, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "200" {
		t.Errorf("want '200', got %q", val)
	}
}

func TestExtract_Status_404(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "status"}
	val, err := e.Extract(404, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "404" {
		t.Errorf("want '404', got %q", val)
	}
}

// -- Extract: header source ---------------------------------------------------

func TestExtract_Header_MatchesCaptureGroup(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `Bearer (.+)`}
	_ = e.ValidateRule()
	headers := map[string][]string{
		"Authorization": {"Bearer abc123"},
	}
	val, err := e.Extract(200, headers, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "abc123" {
		t.Errorf("want 'abc123', got %q", val)
	}
}

func TestExtract_Header_NoMatch_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `Bearer (.+)`}
	_ = e.ValidateRule()
	headers := map[string][]string{
		"Content-Type": {"application/json"},
	}
	val, err := e.Extract(200, headers, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "" {
		t.Errorf("want empty string, got %q", val)
	}
}

func TestExtract_Header_NilHeaders_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `(.+)`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "" {
		t.Errorf("want empty string, got %q", val)
	}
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
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Either "first" or "second" is acceptable — map iteration order is undefined.
	if val != "first" && val != "second" {
		t.Errorf("want 'first' or 'second', got %q", val)
	}
}

func TestExtract_Header_NotValidated_ReturnsError(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "header", Rule: `(.+)`}
	// Intentionally skip ValidateRule so compiledRegex is nil.
	_, err := e.Extract(200, map[string][]string{"X-Foo": {"bar"}}, nil)
	if err == nil {
		t.Error("expected error when compiledRegex is nil, got nil")
	}
}

// -- Extract: body source — JSONPath -----------------------------------------

func TestExtract_Body_JSONPath_StringValue(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.token`}
	_ = e.ValidateRule()
	body := []byte(`{"token": "xyz789"}`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "xyz789" {
		t.Errorf("want 'xyz789', got %q", val)
	}
}

func TestExtract_Body_JSONPath_NumericValue(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.count`}
	_ = e.ValidateRule()
	body := []byte(`{"count": 42}`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "42" {
		t.Errorf("want '42', got %q", val)
	}
}

func TestExtract_Body_JSONPath_BoolValue(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.active`}
	_ = e.ValidateRule()
	body := []byte(`{"active": true}`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "true" {
		t.Errorf("want 'true', got %q", val)
	}
}

func TestExtract_Body_JSONPath_NestedField(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.data.id`}
	_ = e.ValidateRule()
	body := []byte(`{"data": {"id": "nested-id"}}`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "nested-id" {
		t.Errorf("want 'nested-id', got %q", val)
	}
}

func TestExtract_Body_JSONPath_MissingKey_FallsBackToRegex(t *testing.T) {
	t.Parallel()
	// Rule is not a valid JSONPath expression — falls back to regex.
	e := &Extractor{Source: "body", Rule: `"fallback":"([^"]+)"`}
	_ = e.ValidateRule()
	body := []byte(`{"fallback":"regexmatch"}`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "regexmatch" {
		t.Errorf("want 'regexmatch', got %q", val)
	}
}

// -- Extract: body source — regex fallback ------------------------------------

func TestExtract_Body_Regex_PlainText(t *testing.T) {
	t.Parallel()
	// Non-JSON body always falls back to regex.
	e := &Extractor{Source: "body", Rule: `session_id=(\w+)`}
	_ = e.ValidateRule()
	body := []byte(`HTTP/1.1 200 OK\r\nSet-Cookie: session_id=abc456; Path=/`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "abc456" {
		t.Errorf("want 'abc456', got %q", val)
	}
}

func TestExtract_Body_Regex_NoCaptureGroup_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `no_capture`}
	_ = e.ValidateRule()
	body := []byte(`no_capture_here`)
	val, err := e.Extract(200, nil, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "" {
		t.Errorf("regex without capture group: want empty, got %q", val)
	}
}

func TestExtract_Body_EmptyBody_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `$.token`}
	_ = e.ValidateRule()
	val, err := e.Extract(200, nil, []byte{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "" {
		t.Errorf("empty body: want empty, got %q", val)
	}
}

func TestExtract_Body_NotValidated_ReturnsError(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "body", Rule: `no_jsonpath_no_compile`}
	// compiledRegex is nil and the rule isn't a valid JSONPath.
	_, err := e.Extract(200, nil, []byte(`not json`))
	if err == nil {
		t.Error("expected error when compiledRegex is nil, got nil")
	}
}

// -- Extract: unknown source --------------------------------------------------

func TestExtract_UnknownSource_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	e := &Extractor{Source: "grpc", Rule: "anything"}
	val, err := e.Extract(200, nil, []byte(`data`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != "" {
		t.Errorf("unknown source: want empty, got %q", val)
	}
}

// -- stringify ----------------------------------------------------------------

func TestStringify_String(t *testing.T) {
	t.Parallel()
	if got := stringify("hello"); got != "hello" {
		t.Errorf("want 'hello', got %q", got)
	}
}

func TestStringify_Float(t *testing.T) {
	t.Parallel()
	if got := stringify(float64(3.14)); got != "3.14" {
		t.Errorf("want '3.14', got %q", got)
	}
}

func TestStringify_FloatInteger(t *testing.T) {
	t.Parallel()
	// Float64(42) must not produce "42.000000"
	if got := stringify(float64(42)); got != "42" {
		t.Errorf("want '42', got %q", got)
	}
}

func TestStringify_BoolTrue(t *testing.T) {
	t.Parallel()
	if got := stringify(true); got != "true" {
		t.Errorf("want 'true', got %q", got)
	}
}

func TestStringify_BoolFalse(t *testing.T) {
	t.Parallel()
	if got := stringify(false); got != "false" {
		t.Errorf("want 'false', got %q", got)
	}
}

func TestStringify_Map_ProducesJSON(t *testing.T) {
	t.Parallel()
	// Non-scalar falls back to json.Marshal
	got := stringify(map[string]interface{}{"k": "v"})
	if !strings.Contains(got, "\"k\"") {
		t.Errorf("map stringify should produce JSON, got %q", got)
	}
}
