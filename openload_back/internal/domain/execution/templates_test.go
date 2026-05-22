package execution

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func noVars() map[string]string { return map[string]string{} }

func TestResolveTemplates_NoPlaceholder(t *testing.T) {
	t.Parallel()
	in := "hello world"
	assert.Equal(t, in, ResolveTemplates(in, noVars()))
}

func TestResolveTemplates_Empty(t *testing.T) {
	t.Parallel()
	assert.Empty(t, ResolveTemplates("", noVars()))
}

func TestResolveTemplates_UUID(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{uuid}}", noVars())
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{8}[0-9a-f]{4}$`)
	assert.Regexp(t, uuidRe, out)
	assert.Equal(t, byte('4'), out[14], "UUID %q: expected version nibble '4' at index 14", out)
	assert.Contains(t, []byte{'8', '9', 'a', 'b'}, out[19], "UUID %q: expected variant nibble 8/9/a/b at index 19", out)
}

func TestResolveTemplates_UUID_Unique(t *testing.T) {
	t.Parallel()
	a := ResolveTemplates("{{uuid}}", noVars())
	b := ResolveTemplates("{{uuid}}", noVars())
	assert.NotEqual(t, a, b, "expected two different UUIDs")
}

func TestResolveTemplates_Timestamp(t *testing.T) {
	t.Parallel()
	before := time.Now().Unix()
	out := ResolveTemplates("{{timestamp}}", noVars())
	after := time.Now().Unix()

	v, err := strconv.ParseInt(out, 10, 64)
	require.NoErrorf(t, err, "timestamp %q is not a valid integer", out)
	assert.GreaterOrEqual(t, v, before, "timestamp out of range")
	assert.LessOrEqual(t, v, after, "timestamp out of range")
}

func TestResolveTemplates_ISODate(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{iso_date}}", noVars())
	_, err := time.Parse("2006-01-02", out)
	assert.NoErrorf(t, err, "iso_date %q is not YYYY-MM-DD", out)
}

func TestResolveTemplates_RandomInt_InRange(t *testing.T) {
	t.Parallel()
	for range 100 {
		out := ResolveTemplates("{{random_int:10:20}}", noVars())
		v, err := strconv.Atoi(out)
		require.NoErrorf(t, err, "random_int returned non-integer %q", out)
		assert.GreaterOrEqual(t, v, 10)
		assert.LessOrEqual(t, v, 20)
	}
}

func TestResolveTemplates_RandomInt_InclusiveUpperBound(t *testing.T) {
	t.Parallel()
	seenMax := false
	for i := 0; i < 2000; i++ {
		if ResolveTemplates("{{random_int:10:20}}", noVars()) == "20" {
			seenMax = true
			break
		}
	}
	require.True(t, seenMax, "random_int never produced upper bound 20")
}

func TestResolveTemplates_RandomInt_Defaults(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_int}}", noVars())
	v, err := strconv.Atoi(out)
	require.NoErrorf(t, err, "random_int (defaults) returned non-integer %q", out)
	assert.GreaterOrEqual(t, v, 0)
	assert.LessOrEqual(t, v, 100)
}

func TestResolveTemplates_RandomInt_InvertedRange(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "5", ResolveTemplates("{{random_int:5:5}}", noVars()))
}

func TestResolveTemplates_RandomString_Length(t *testing.T) {
	t.Parallel()
	for _, n := range []int{1, 8, 16, 64} {
		out := ResolveTemplates("{{random_string:"+strconv.Itoa(n)+"}}", noVars())
		assert.Lenf(t, out, n, "random_string:%d produced length %d", n, len(out))
	}
}

func TestResolveTemplates_RandomString_DefaultLength(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_string}}", noVars())
	assert.Len(t, out, 8, "random_string default length")
}

func TestResolveTemplates_RandomString_AlphanumericOnly(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_string:32}}", noVars())
	assert.Regexp(t, regexp.MustCompile(`^[a-z0-9]+$`), out)
}

func TestResolveTemplates_RandomEmail(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{random_email}}", noVars())
	assert.True(t, strings.HasSuffix(out, "@example.com"), "random_email %q does not end with @example.com", out)
	local := strings.TrimSuffix(out, "@example.com")
	assert.Len(t, local, 8, "random_email local part length want 8")
}

func TestResolveTemplates_TimeNowUnix(t *testing.T) {
	t.Parallel()
	before := time.Now().Unix()
	out := ResolveTemplates("{{time:now:unix}}", noVars())
	after := time.Now().Unix()

	v, err := strconv.ParseInt(out, 10, 64)
	require.NoErrorf(t, err, "time:now:unix %q is not an integer", out)
	assert.GreaterOrEqual(t, v, before)
	assert.LessOrEqual(t, v, after)
}

func TestResolveTemplates_TimeNowHuman_RFC3339(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{time:now:human}}", noVars())
	parsed, err := time.Parse(time.RFC3339, out)
	require.NoErrorf(t, err, "time:now:human %q is not RFC3339", out)
	assert.Equal(t, time.UTC, parsed.Location())
	assert.True(t, strings.HasSuffix(out, "Z"), "time:now:human %q must end with Z for strict UTC", out)
}

func TestResolveTemplates_TimeSpecificDate_Unix(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{time:01-01-2000:unix}}", noVars())
	v, err := strconv.ParseInt(out, 10, 64)
	require.NoErrorf(t, err, "time:01-01-2000:unix %q is not an integer", out)
	expected, _ := time.Parse("02-01-2006", "01-01-2000")
	assert.Equal(t, expected.Unix(), v)
}

func TestResolveTemplates_TimeSpecificDate_Human(t *testing.T) {
	t.Parallel()
	out := ResolveTemplates("{{time:01-01-2000:human}}", noVars())
	parsed, err := time.Parse(time.RFC3339, out)
	require.NoErrorf(t, err, "time:01-01-2000:human %q is not RFC3339", out)
	assert.Equal(t, 2000, parsed.Year())
	assert.Equal(t, time.January, parsed.Month())
	assert.Equal(t, 1, parsed.Day())
}

func TestResolveTemplates_TimeRange_Unix_InBounds(t *testing.T) {
	t.Parallel()
	from, _ := time.Parse("02-01-2006", "01-01-2020")
	to, _ := time.Parse("02-01-2006", "31-12-2020")

	for range 50 {
		out := ResolveTemplates("{{time:01-01-2020:31-12-2020:unix}}", noVars())
		v, err := strconv.ParseInt(out, 10, 64)
		require.NoErrorf(t, err, "time range unix %q is not an integer", out)
		assert.GreaterOrEqual(t, v, from.Unix())
		assert.LessOrEqual(t, v, to.Unix())
	}
}

func TestResolveTemplates_TimeRange_Human_InBounds(t *testing.T) {
	t.Parallel()
	from, _ := time.Parse("02-01-2006", "01-01-2020")
	to, _ := time.Parse("02-01-2006", "31-12-2020")

	out := ResolveTemplates("{{time:01-01-2020:31-12-2020:human}}", noVars())
	parsed, err := time.Parse(time.RFC3339, out)
	require.NoErrorf(t, err, "time range human %q is not RFC3339", out)
	assert.False(t, parsed.Before(from), "time range %v before %v", parsed, from)
	assert.False(t, parsed.After(to), "time range %v after %v", parsed, to)
}

func TestResolveTemplates_VarLookup(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"token": "abc123"}
	assert.Equal(t, "Bearer abc123", ResolveTemplates("Bearer {{token}}", vars))
}

func TestResolveTemplates_VarLookup_Missing_Preserved(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "{{missing}}", ResolveTemplates("{{missing}}", noVars()))
}

func TestResolveTemplates_MultiplePlaceholders(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"user": "alice"}
	out := ResolveTemplates("{{user}}-{{random_string:4}}", vars)
	assert.True(t, strings.HasPrefix(out, "alice-") && len(out) == len("alice-")+4, "multiple placeholders: got %q", out)
}

func TestResolveRouteTemplates_Path(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path: "/users/{{uuid}}",
	}
	resolved := ResolveRouteTemplates(route, noVars())
	assert.Regexp(t, regexp.MustCompile(`^/users/[0-9a-f]{8}-`), resolved.Path)
}

func TestResolveRouteTemplates_Headers(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:    "/",
		Headers: map[string]any{"X-Request-ID": "{{uuid}}"},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	headerVal, _ := resolved.Headers["X-Request-ID"].(string)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{8}-`), headerVal)
}

func TestResolveRouteTemplates_QueryParams(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:        "/search",
		QueryParams: map[string]any{"ts": "{{timestamp}}"},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	tsStr, _ := resolved.QueryParams["ts"].(string)
	_, err := strconv.ParseInt(tsStr, 10, 64)
	assert.NoErrorf(t, err, "query param ts not resolved to integer: %q", tsStr)
}

func TestResolveRouteTemplates_BodyPayload(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:        "/",
		BodyPayload: map[string]any{"id": "{{uuid}}"},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	idVal, _ := resolved.BodyPayload["id"].(string)
	assert.Regexp(t, regexp.MustCompile(`^[0-9a-f]{8}-`), idVal)
}

func TestResolveRouteTemplates_BodyTemplate(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:         "/",
		BodyTemplate: `{"ts":"{{timestamp}}"}`,
	}
	resolved := ResolveRouteTemplates(route, noVars())
	assert.NotContains(t, resolved.BodyTemplate, "{{timestamp}}")
}

func TestResolveRouteTemplates_NonStringHeaderPreserved(t *testing.T) {
	t.Parallel()
	route := RouteDefinition{
		Path:    "/",
		Headers: map[string]any{"Retry-Count": 3},
	}
	resolved := ResolveRouteTemplates(route, noVars())
	assert.Equal(t, 3, resolved.Headers["Retry-Count"])
}
