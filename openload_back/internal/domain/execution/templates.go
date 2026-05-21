package execution

import (
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// generateUUID returns a random v4 UUID (RFC 4122) using math/rand.
// Values are synthetic test data, not security tokens; math/rand is sufficient.
func generateUUID() string {
	// time_low (32 bits) | time_mid (16 bits)
	// time_hi_and_version: upper nibble = 0x4 (version 4)
	// clock_seq_hi_and_reserved: upper two bits = 0b10 (variant 1)
	// clock_seq_low (8 bits) | node (48 bits)
	timeHiVer := (rand.Uint32()>>16)&0x0fff | 0x4000
	clockSeqHi := (rand.Uint32()>>24)&0x3f | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%08x%04x",
		rand.Uint32(),
		rand.Uint32()>>16,
		timeHiVer,
		clockSeqHi,
		rand.Uint32()>>24,
		rand.Uint32(),
		rand.Uint32()>>16,
	)
}

// randomAlphaString returns an n-character random alphanumeric string.
func randomAlphaString(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}

var templateRegex = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// ResolveTemplates replaces {{variable}} placeholders in s with generated or looked-up values.
//
// Built-in generators:
//
//	{{uuid}}                        random UUID
//	{{timestamp}}                   current Unix timestamp (seconds)
//	{{iso_date}}                    current UTC date as YYYY-MM-DD
//	{{random_int:min:max}}          random integer in [min, max]
//	{{random_string:n}}             n-char random alphanumeric string
//	{{random_email}}                random email like xxxxxxxx@example.com
//	{{time:now:unix}}               current Unix timestamp
//	{{time:now:human}}              current UTC time in RFC3339
//	{{time:DD-MM-YYYY:unix}}        specific date as Unix timestamp
//	{{time:DD-MM-YYYY:human}}       specific date in RFC3339
//	{{time:DATE1:DATE2:unix}}       random Unix timestamp between two dates
//	{{time:DATE1:DATE2:human}}      random date between two dates in RFC3339
//	{{varname}}                     value from vars map (extracted variables)
func ResolveTemplates(s string, vars map[string]string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	return templateRegex.ReplaceAllStringFunc(s, func(match string) string {
		sub := templateRegex.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		inner := strings.TrimSpace(sub[1])
		parts := strings.Split(inner, ":")
		switch parts[0] {
		case "uuid":
			return generateUUID()
		case "timestamp":
			return strconv.FormatInt(time.Now().Unix(), 10)
		case "iso_date":
			return time.Now().UTC().Format("2006-01-02")
		case "random_int":
			minVal, maxVal := 0, 100
			if len(parts) >= 3 {
				if v, err := strconv.Atoi(parts[1]); err == nil {
					minVal = v
				}
				if v, err := strconv.Atoi(parts[2]); err == nil {
					maxVal = v
				}
			}
			if maxVal < minVal {
				maxVal = minVal
			}
			return strconv.Itoa(minVal + rand.Intn(maxVal-minVal+1))
		case "random_string":
			n := 8
			if len(parts) >= 2 {
				if v, err := strconv.Atoi(parts[1]); err == nil && v >= 1 {
					if v > 256 {
						v = 256
					}
					n = v
				}
			}
			return randomAlphaString(n)
		case "random_email":
			return randomAlphaString(8) + "@example.com"
		case "time":
			return resolveTimeTemplate(parts[1:])
		default:
			if v, ok := vars[parts[0]]; ok {
				return v
			}
			return match
		}
	})
}

// ResolveRouteTemplates applies ResolveTemplates to all string-typed fields of a route.
// Call this once per VU iteration before ApplyInjections so every request gets fresh random values.
func ResolveRouteTemplates(route RouteDefinition, vars map[string]string) RouteDefinition {
	route.Path = ResolveTemplates(route.Path, vars)
	route.BodyTemplate = ResolveTemplates(route.BodyTemplate, vars)

	if len(route.Headers) > 0 {
		resolved := make(map[string]any, len(route.Headers))
		for k, v := range route.Headers {
			if s, ok := v.(string); ok {
				resolved[k] = ResolveTemplates(s, vars)
			} else {
				resolved[k] = v
			}
		}
		route.Headers = resolved
	}
	if len(route.QueryParams) > 0 {
		resolved := make(map[string]any, len(route.QueryParams))
		for k, v := range route.QueryParams {
			if s, ok := v.(string); ok {
				resolved[k] = ResolveTemplates(s, vars)
			} else {
				resolved[k] = v
			}
		}
		route.QueryParams = resolved
	}
	if len(route.BodyPayload) > 0 {
		resolved := make(map[string]any, len(route.BodyPayload))
		for k, v := range route.BodyPayload {
			if s, ok := v.(string); ok {
				resolved[k] = ResolveTemplates(s, vars)
			} else {
				resolved[k] = v
			}
		}
		route.BodyPayload = resolved
	}
	return route
}

// resolveTimeTemplate handles the {{time:...}} family of templates.
// parts are the colon-split segments after the leading "time" keyword.
func resolveTimeTemplate(parts []string) string {
	if len(parts) == 0 {
		return strconv.FormatInt(time.Now().Unix(), 10)
	}

	// Last segment is always the format specifier when it is "unix" or "human".
	format := "unix"
	remaining := parts
	if last := parts[len(parts)-1]; last == "unix" || last == "human" {
		format = last
		remaining = parts[:len(parts)-1]
	}

	if len(remaining) == 0 || remaining[0] == "now" {
		return formatTime(time.Now().UTC(), format)
	}

	// Range: DATE1:DATE2 — pick a random instant between the two dates.
	if len(remaining) >= 2 {
		from := parseDate(remaining[0])
		to := parseDate(remaining[1])
		if !from.IsZero() && !to.IsZero() && !to.Before(from) {
			delta := to.Unix() - from.Unix()
			if delta > 0 {
				offset := rand.Int63n(delta)
				return formatTime(from.Add(time.Duration(offset)*time.Second).UTC(), format)
			}
			return formatTime(from.UTC(), format)
		}
	}

	// Single date: time:DATE:FORMAT
	if t := parseDate(remaining[0]); !t.IsZero() {
		return formatTime(t.UTC(), format)
	}

	return strconv.FormatInt(time.Now().Unix(), 10)
}

func formatTime(t time.Time, format string) string {
	if format == "human" {
		return t.UTC().Format(time.RFC3339)
	}
	return strconv.FormatInt(t.Unix(), 10)
}

// parseDate tries DD-MM-YYYY and ISO 8601 date formats; returns zero Time on failure.
func parseDate(s string) time.Time {
	for _, f := range []string{"02-01-2006", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
