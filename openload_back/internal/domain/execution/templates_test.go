package execution

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// â”€â”€ helpers â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func noVars() map[string]string { return map[string]string{} }

// â”€â”€ passthrough â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_NoPlaceholder(t *testing.T) {
	t.Parallel()
	in := "hello world"
	if got := ResolveTemplates(in, noVars()); got != in {
		t.Errorf("want %q, got %q", in, got)
	}
}

func TestResolveTemplates_Empty(t *testing.T) {
	t.Parallel()
	if got := ResolveTemplates("", noVars()); got != "" {
		t.Errorf("want empty, got %q", got)
	}
}

// â”€â”€ uuid â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_UUID(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{uuid}}", noVars())
	// 8-4-4-4-12 hex with dashes
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{8}[0-9a-f]{4}$`)
	if !uuidRe.MatchString(out) {
		t.Errorf("UUID %q does not match expected pattern", out)
	}
	// RFC 4122 version 4: 3rd group must start with '4'
	if out[14] != '4' {
		t.Errorf("UUID %q: expected version nibble '4' at index 14, got %c", out, out[14])
	}
	// RFC 4122 variant 1: 4th group first nibble must be 8, 9, a, or b
	variant := out[19]
	if variant != '8' && variant != '9' && variant != 'a' && variant != 'b' {
		t.Errorf("UUID %q: expected variant nibble 8/9/a/b at index 19, got %c", out, variant)
	}
}

func TestResolveTemplates_UUID_Unique(t *testing.T) {
	t.Parallel()
	a := ResolveTemplates("{{uuid}}", noVars())
	b := ResolveTemplates("{{uuid}}", noVars())
	if a == b {
		t.Errorf("expected two different UUIDs, both got %q", a)
	}
}

// â”€â”€ timestamp / iso_date â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_Timestamp(t *testing.T) {
	t.Parallel()
	before := time.Now().Unix()
	out := ResolveTemplates("{{timestamp}}", noVars())
	after := time.Now().Unix()

	v, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		t.Fatalf("timestamp %q is not a valid integer: %v", out, err)
	}
	if v < before || v > after {
		t.Errorf("timestamp %d out of range [%d, %d]", v, before, after)
	}
}

func TestResolveTemplates_ISODate(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{iso_date}}", noVars())
	_, err := time.Parse("2006-01-02", out)
	if err != nil {
		t.Errorf("iso_date %q is not YYYY-MM-DD: %v", out, err)
	}
}

// â”€â”€ random_int â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_RandomInt_InRange(t *testing.T) {
	t.Parallel()
	for range 100 {
		out := ResolveTemplates("{{random_int:10:20}}", noVars())
		v, err := strconv.Atoi(out)
		if err != nil {
			t.Fatalf("random_int returned non-integer %q: %v", out, err)
		}
		if v < 10 || v > 20 {
			t.Errorf("random_int %d out of [10,20]", v)
		}
	}
}

func TestResolveTemplates_RandomInt_InclusiveUpperBound(t *testing.T) {
	t.Parallel()
	seenMax := false
	for i := 0; i < 2000; i++ {
		out := ResolveTemplates("{{random_int:10:20}}", noVars())
		if out == "20" {
			seenMax = true
			break
		}
	}
	if !seenMax {
		t.Fatalf("random_int never produced upper bound 20")
	}
}

func TestResolveTemplates_RandomInt_Defaults(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_int}}", noVars())
	v, err := strconv.Atoi(out)
	if err != nil {
		t.Fatalf("random_int (defaults) returned non-integer %q", out)
	}
	if v < 0 || v > 100 {
		t.Errorf("random_int default %d out of [0,100]", v)
	}
}

func TestResolveTemplates_RandomInt_InvertedRange(t *testing.T) {
	t.Parallel()
	// When max <= min the implementation bumps max to min+1, so output == min.
	out := ResolveTemplates("{{random_int:5:5}}", noVars())
	if out != "5" {
		t.Errorf("expected 5 for equal min/max, got %q", out)
	}
}

// â”€â”€ random_string â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_RandomString_Length(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 8, 16, 64} {
		out := ResolveTemplates("{{random_string:"+strconv.Itoa(n)+"}}", noVars())
		if len(out) != n {
			t.Errorf("random_string:%d produced length %d", n, len(out))
		}
	}
}

func TestResolveTemplates_RandomString_DefaultLength(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_string}}", noVars())
	if len(out) != 8 {
		t.Errorf("random_string default length want 8, got %d", len(out))
	}
}

func TestResolveTemplates_RandomString_AlphanumericOnly(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_string:32}}", noVars())
	alphanumRe := regexp.MustCompile(`^[a-z0-9]+$`)
	if !alphanumRe.MatchString(out) {
		t.Errorf("random_string contains non-alphanumeric chars: %q", out)
	}
}

// â”€â”€ random_email â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_RandomEmail(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_email}}", noVars())
	if !strings.HasSuffix(out, "@example.com") {
		t.Errorf("random_email %q does not end with @example.com", out)
	}
	local := strings.TrimSuffix(out, "@example.com")
	if len(local) != 8 {
		t.Errorf("random_email local part length want 8, got %d", len(local))
	}
}

// â”€â”€ {{time:now:unix}} â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_TimeNowUnix(t *testing.T) {
	t.Parallel()
	before := time.Now().Unix()
	out := ResolveTemplates("{{time:now:unix}}", noVars())
	after := time.Now().Unix()

	v, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		t.Fatalf("time:now:unix %q is not an integer: %v", out, err)
	}
	if v < before || v > after {
		t.Errorf("time:now:unix %d out of range [%d, %d]", v, before, after)
	}
}

// â”€â”€ {{time:now:human}} â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_TimeNowHuman_RFC3339(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{time:now:human}}", noVars())
	parsed, err := time.Parse(time.RFC3339, out)
	if err != nil {
		t.Fatalf("time:now:human %q is not RFC3339: %v", out, err)
	}
	if parsed.Location() != time.UTC {
		t.Errorf("time:now:human %q is not UTC", out)
	}
	if !strings.HasSuffix(out, "Z") {
		t.Errorf("time:now:human %q must end with Z for strict UTC", out)
	}
}

// â”€â”€ {{time:DD-MM-YYYY:unix}} â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_TimeSpecificDate_Unix(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{time:01-01-2000:unix}}", noVars())
	v, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		t.Fatalf("time:01-01-2000:unix %q is not an integer: %v", out, err)
	}
	expected, _ := time.Parse("02-01-2006", "01-01-2000")
	if v != expected.Unix() {
		t.Errorf("time:01-01-2000:unix want %d, got %d", expected.Unix(), v)
	}
}

func TestResolveTemplates_TimeSpecificDate_Human(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{time:01-01-2000:human}}", noVars())
	parsed, err := time.Parse(time.RFC3339, out)
	if err != nil {
		t.Fatalf("time:01-01-2000:human %q is not RFC3339: %v", out, err)
	}
	if parsed.Year() != 2000 || parsed.Month() != 1 || parsed.Day() != 1 {
		t.Errorf("time:01-01-2000:human parsed to unexpected date %v", parsed)
	}
}

// â”€â”€ {{time:DATE1:DATE2:unix}} â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_TimeRange_Unix_InBounds(t *testing.T) {
	t.Parallel()
	from, _ := time.Parse("02-01-2006", "01-01-2020")
	to, _ := time.Parse("02-01-2006", "31-12-2020")

	for range 50 {
		out := ResolveTemplates("{{time:01-01-2020:31-12-2020:unix}}", noVars())
		v, err := strconv.ParseInt(out, 10, 64)
		if err != nil {
			t.Fatalf("time range unix %q is not an integer: %v", out, err)
		}
		if v < from.Unix() || v > to.Unix() {
			t.Errorf("time range %d outside [%d, %d]", v, from.Unix(), to.Unix())
		}
	}
}

func TestResolveTemplates_TimeRange_Human_InBounds(t *testing.T) {
	t.Parallel()
	from, _ := time.Parse("02-01-2006", "01-01-2020")
	to, _ := time.Parse("02-01-2006", "31-12-2020")

	out := ResolveTemplates("{{time:01-01-2020:31-12-2020:human}}", noVars())
	parsed, err := time.Parse(time.RFC3339, out)
	if err != nil {
		t.Fatalf("time range human %q is not RFC3339: %v", out, err)
	}
	if parsed.Before(from) || parsed.After(to) {
		t.Errorf("time range %v outside [%v, %v]", parsed, from, to)
	}
}

// â”€â”€ vars lookup â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_VarLookup(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"token": "abc123"}
	out := ResolveTemplates("Bearer {{token}}", vars)
	if out != "Bearer abc123" {
		t.Errorf("var lookup: want %q, got %q", "Bearer abc123", out)
	}
}

func TestResolveTemplates_VarLookup_Missing_Preserved(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{missing}}", noVars())
	// Unknown placeholders that aren't a built-in are left intact.
	if out != "{{missing}}" {
		t.Errorf("missing var: want placeholder preserved, got %q", out)
	}
}

// â”€â”€ multiple placeholders â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveTemplates_MultiplePlaceholders(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"user": "alice"}
	out := ResolveTemplates("{{user}}-{{random_string:4}}", vars)
	if !strings.HasPrefix(out, "alice-") || len(out) != len("alice-")+4 {
		t.Errorf("multiple placeholders: got %q", out)
	}
}

// â”€â”€ ResolveRouteTemplates â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

func TestResolveRouteTemplates_Path(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path: "/users/{{uuid}}",
	}
	resolved := ResolveRouteTemplates(route, noVars())
	uuidRe := regexp.MustCompile(`^/users/[0-9a-f]{8}-`)
	if !uuidRe.MatchString(resolved.Path) {
		t.Errorf("path not resolved: %q", resolved.Path)
	}
}

func TestResolveRouteTemplates_Headers(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:    "/",
		Headers: map[string]any{"X-Request-ID": "{{uuid}}"},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-`)
	headerVal, _ := resolved.Headers["X-Request-ID"].(string)
	if !uuidRe.MatchString(headerVal) {
		t.Errorf("header not resolved: %q", headerVal)
	}
}

func TestResolveRouteTemplates_QueryParams(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:        "/search",
		QueryParams: map[string]any{"ts": "{{timestamp}}"},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	tsStr, _ := resolved.QueryParams["ts"].(string)
	if _, err := strconv.ParseInt(tsStr, 10, 64); err != nil {
		t.Errorf("query param ts not resolved to integer: %q", tsStr)
	}
}

func TestResolveRouteTemplates_BodyPayload(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:        "/",
		BodyPayload: map[string]any{"id": "{{uuid}}"},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	idVal, _ := resolved.BodyPayload["id"].(string)
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-`)
	if !uuidRe.MatchString(idVal) {
		t.Errorf("body payload not resolved: %q", idVal)
	}
}

func TestResolveRouteTemplates_BodyTemplate(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:         "/",
		BodyTemplate: `{"ts":"{{timestamp}}"}`,
	}
	resolved := ResolveRouteTemplates(route, noVars())
	if strings.Contains(resolved.BodyTemplate, "{{timestamp}}") {
		t.Errorf("BodyTemplate not resolved: %q", resolved.BodyTemplate)
	}
}

func TestResolveRouteTemplates_NonStringHeaderPreserved(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:    "/",
		Headers: map[string]any{"Retry-Count": 3},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	if resolved.Headers["Retry-Count"] != 3 {
		t.Errorf("non-string header should be preserved: %v", resolved.Headers["Retry-Count"])
	}
}
