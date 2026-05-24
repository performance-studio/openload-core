// Package injector provides pure helper functions for URL construction,
// parameter resolution, body template rendering, and message extraction.
// All functions are stateless and safe for concurrent use.
package injector

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	domexec "openload-backend/internal/domain/execution"
)

// NoRotateIdx signals ResolveParamValue / ResolveHeaderValue to advance the
// internal per-key round-robin counter rather than use an externally-supplied
// slot index. Pass a non-negative index to pin all params in a single URL build
// to the same list position (e.g. WebSocket dial rotation).
const NoRotateIdx int64 = -1

// roundRobinCounters holds one *atomic.Int64 per stable key so that concurrent
// goroutines advance independent counters without locking.
var roundRobinCounters sync.Map // stableKey → *atomic.Int64

// ResolveParamValue extracts a typed string value from a plain or structured param.
//
// The frontend serialises multi-value params as:
//
//	{"values": ["a", "b"], "strategy": "round-robin"}  // or "random"
//
// stableKey must be globally unique for the param (e.g. "GET /pet/{id}|path|{id}")
// so the round-robin counter persists correctly across goroutines.
// Pass NoRotateIdx to use the internal counter; pass a non-negative index to
// use an externally supplied slot (all params in one URL build share the slot).
func ResolveParamValue(val any, stableKey string, rotateIdx int64) string {
	m, ok := val.(map[string]any)
	if !ok {
		raw := fmt.Sprint(AutoDetectType(fmt.Sprint(val)))
		return domexec.ResolveTemplates(raw, nil)
	}

	rawValues, hasValues := m["values"]
	if !hasValues {
		return fmt.Sprint(val)
	}

	values := toStringSlice(rawValues)
	strategy, _ := m["strategy"].(string)
	return domexec.ResolveTemplates(pickFromList(values, strategy, stableKey, rotateIdx), nil)
}

// ResolveHeaderValue extracts a header value from a plain or structured param.
// Supports the same {"values", "strategy"} envelope as ResolveParamValue.
func ResolveHeaderValue(val any, stableKey string, rotateIdx int64) string {
	m, ok := val.(map[string]any)
	if !ok {
		return domexec.ResolveTemplates(fmt.Sprint(val), nil)
	}

	rawValues, hasValues := m["values"]
	if !hasValues {
		return domexec.ResolveTemplates(fmt.Sprint(val), nil)
	}

	values := toStringSlice(rawValues)
	strategy, _ := m["strategy"].(string)
	return domexec.ResolveTemplates(pickFromList(values, strategy, stableKey, rotateIdx), nil)
}

// pickFromList selects one element from values using the given strategy.
// Returns "" for empty slices; returns values[0] for unknown strategies.
func pickFromList(values []string, strategy, stableKey string, rotateIdx int64) string {
	if len(values) == 0 {
		return ""
	}
	if len(values) == 1 {
		return values[0]
	}
	switch strategy {
	case "random":
		return values[rand.Intn(len(values))]
	case "round-robin":
		if rotateIdx >= 0 {
			return values[int(rotateIdx)%len(values)]
		}
		actual, _ := roundRobinCounters.LoadOrStore(stableKey, new(atomic.Int64))
		counter := actual.(*atomic.Int64)
		idx := int(counter.Add(1)-1) % len(values)
		return values[idx]
	}
	return values[0]
}

func toStringSlice(raw any) []string {
	var out []string
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			out = append(out, fmt.Sprint(item))
		}
	case []string:
		out = v
	}
	return out
}

// AutoDetectType parses a string and returns the most specific Go type:
// bool, int64, float64, or the original string.
func AutoDetectType(s string) any {
	t := strings.TrimSpace(s)
	switch strings.ToLower(t) {
	case "true":
		return true
	case "false":
		return false
	}
	if !strings.ContainsAny(t, ".eE") {
		if n, err := strconv.ParseInt(t, 10, 64); err == nil {
			return n
		}
	}
	if f, err := strconv.ParseFloat(t, 64); err == nil {
		return f
	}
	return s
}

// IsAllDigits returns true if s is a non-empty ASCII digit sequence,
// optionally prefixed with a single '-' for negative integers.
func IsAllDigits(s string) bool {
	if s == "" {
		return false
	}
	start := 0
	if s[0] == '-' {
		start = 1
		if len(s) == 1 {
			return false
		}
	}
	for i := start; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// JSONEncodeValue converts a raw string to its JSON literal representation:
//   - All-digit strings (integers) → unchanged (JSON number)
//   - "true", "false", "null" → unchanged (JSON keyword)
//   - Everything else → JSON-quoted and escaped string
func JSONEncodeValue(raw string) string {
	if IsAllDigits(raw) {
		return raw
	}
	if raw == "true" || raw == "false" || raw == "null" {
		return raw
	}
	b, _ := json.Marshal(raw)
	return string(b)
}

// BuildRequestBody serialises route.BodyPayload to JSON, returning nil when the
// payload is empty.
func BuildRequestBody(route domexec.RouteDefinition) ([]byte, error) {
	if len(route.BodyPayload) == 0 {
		return nil, nil
	}
	return json.Marshal(route.BodyPayload)
}

// BuildRouteURL constructs the fully-resolved request URL from baseURL + route.
// Path and query params are resolved via ResolveParamValue.
// Pass NoRotateIdx as rotateIdx to use the internal round-robin counter,
// or a non-negative index to pin all params to the same slot in one build.
func BuildRouteURL(baseURL string, route domexec.RouteDefinition, rotateIdx int64) (string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", err
	}

	resolvedPath := route.Path
	for key, val := range route.PathParams {
		placeholder := key
		if !strings.HasPrefix(placeholder, "{") {
			placeholder = "{" + placeholder + "}"
		}
		stableKey := route.Method + " " + route.Path + "|path|" + key
		resolvedPath = strings.ReplaceAll(resolvedPath, placeholder, ResolveParamValue(val, stableKey, rotateIdx))
	}

	parsedURL.Path = strings.TrimRight(parsedURL.Path, "/") + resolvedPath
	if route.Scheme != nil && strings.TrimSpace(*route.Scheme) != "" {
		parsedURL.Scheme = strings.TrimSpace(*route.Scheme)
	}

	queryValues := parsedURL.Query()
	for key, value := range route.QueryParams {
		stableKey := route.Method + " " + route.Path + "|query|" + key
		queryValues.Set(key, ResolveParamValue(value, stableKey, rotateIdx))
	}
	parsedURL.RawQuery = queryValues.Encode()
	return parsedURL.String(), nil
}

// RouteKey returns the canonical map key for a route: "METHOD /path".
func RouteKey(route domexec.RouteDefinition) string {
	return route.Method + " " + route.Path
}

// RouteKeyWithRole appends a scenario role suffix when role is non-empty.
func RouteKeyWithRole(route domexec.RouteDefinition, role string) string {
	if role == "" {
		return RouteKey(route)
	}
	return fmt.Sprintf("%s %s [%s]", route.Method, route.Path, role)
}

// ApplyBodyParams substitutes $varname placeholders in BodyTemplate, selects
// values round-robin by iterationCount, then parses the result into BodyPayload.
// Uses json.Decoder.UseNumber to preserve integer precision through JSON round-trips.
func ApplyBodyParams(route domexec.RouteDefinition, iterationCount int) domexec.RouteDefinition {
	if len(route.BodyParams) == 0 || route.BodyTemplate == "" {
		return route
	}

	pairs := make([]string, 0, len(route.BodyParams)*2)
	for _, param := range route.BodyParams {
		if len(param.Values) == 0 {
			continue
		}
		value := param.Values[iterationCount%len(param.Values)]
		pairs = append(pairs, "$"+param.Name, JSONEncodeValue(value))
	}

	body := strings.NewReplacer(pairs...).Replace(route.BodyTemplate)
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var parsed map[string]any
	if err := dec.Decode(&parsed); err == nil {
		route.BodyPayload = parsed
	}
	return route
}

// ExtractMessageText extracts the WebSocket send-text from a route's BodyPayload.
// When the payload is a map with a "text_body" key the value is returned directly
// (or resolved if it is a parameterised list). Otherwise the payload is converted
// to a string via fmt.Sprintf.
func ExtractMessageText(payload any, stableKey string, rotateIdx int64) string {
	if payload == nil {
		return ""
	}
	if m, ok := payload.(map[string]any); ok {
		if text, exists := m["text_body"]; exists {
			if str, ok := text.(string); ok {
				return str
			}
			return ResolveParamValue(text, stableKey, rotateIdx)
		}
	}
	return fmt.Sprintf("%v", payload)
}

