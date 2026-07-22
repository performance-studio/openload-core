// Package injector provides pure helper functions for URL construction,
// parameter resolution, body template rendering, and message extraction.
// All functions are stateless and safe for concurrent use.
package injector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"mime/multipart"
	"net/url"
	"sort"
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

// PreHookCounters holds per-run round-robin counters for pre-hook array
// variables, keyed by variable name.
//
// Scoping the counters to a single run — rather than a process-global map keyed
// only by variable name — keeps concurrent runs and concurrent composite
// sub-runs from interfering with each other's round-robin distribution, and
// makes each run's selection start at a deterministic index (0). The zero value
// is not usable; construct with NewPreHookCounters.
type PreHookCounters struct {
	counters sync.Map // varName → *atomic.Int64
}

// NewPreHookCounters returns an empty, run-scoped counter set. Share one
// instance across all VUs of a single run so they advance the same counters.
func NewPreHookCounters() *PreHookCounters { return &PreHookCounters{} }

// next returns the next round-robin index in [0, n) for varName, advancing the
// counter atomically. It returns 0 when n <= 0.
func (c *PreHookCounters) next(varName string, n int) int {
	if n <= 0 {
		return 0
	}
	actual, _ := c.counters.LoadOrStore(varName, new(atomic.Int64))
	counter := actual.(*atomic.Int64)
	return int(counter.Add(1)-1) % n
}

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

// InjectPreHookVars merges global pre-hook variables into the per-VU vars map
// so that {{var_name}} template placeholders in text_body, headers, and other
// string fields resolve correctly.
//
// Scalar values (string, float64, bool) are inserted only if the key does not
// already exist in vars — per-VU extractors take priority over global pre-hook
// values.
//
// Array values ([]interface{}) are selected round-robin via the supplied
// run-scoped counters (one atomic counter per variable name). Each call
// advances the counter and overwrites the key in vars, enabling {{chat_ids}} in
// a WebSocket text_body to cycle through pre-hook-extracted lists. When counters
// is nil a throwaway set is used, so array selection starts fresh on every call.
func InjectPreHookVars(vars map[string]string, preHookVars domexec.PreHookResult, counters *PreHookCounters) {
	if len(preHookVars) == 0 {
		return
	}
	if counters == nil {
		counters = NewPreHookCounters()
	}
	for k, v := range preHookVars {
		switch val := v.(type) {
		case string:
			if _, exists := vars[k]; !exists {
				vars[k] = val
			}
		case float64:
			if _, exists := vars[k]; !exists {
				vars[k] = fmt.Sprintf("%v", val)
			}
		case bool:
			if _, exists := vars[k]; !exists {
				vars[k] = fmt.Sprintf("%v", val)
			}
		case []interface{}:
			if len(val) == 0 {
				continue
			}
			vars[k] = fmt.Sprint(val[counters.next(k, len(val))])
		default:
			if _, exists := vars[k]; !exists {
				vars[k] = fmt.Sprintf("%v", val)
			}
		}
	}
}

// ResolvePreHookPathParams converts path_params entries that reference a
// global pre-hook variable (via "from": "pre_hook") into the standard
// {"values": [...], "strategy": "..."} format. This is called once after
// the global pre-hook executes and before VU spawning.
//
// Example input:
//
//	{"{chat_id}": {"from": "pre_hook", "var_name": "chat_ids", "strategy": "round-robin"}}
//
// If preHookVars["chat_ids"] = ["uuid-1", "uuid-2"], the result is:
//
//	{"{chat_id}": {"values": ["uuid-1", "uuid-2"], "strategy": "round-robin"}}
func ResolvePreHookPathParams(routes []domexec.RouteDefinition, preHookVars domexec.PreHookResult) []domexec.RouteDefinition {
	if len(preHookVars) == 0 {
		return routes
	}

	resolved := make([]domexec.RouteDefinition, len(routes))
	for i, route := range routes {
		resolved[i] = route
		if len(route.PathParams) == 0 {
			continue
		}

		newParams := make(map[string]any, len(route.PathParams))
		for key, val := range route.PathParams {
			m, ok := val.(map[string]any)
			if !ok {
				newParams[key] = val
				continue
			}
			from, _ := m["from"].(string)
			if from != "pre_hook" {
				newParams[key] = val
				continue
			}

			varName, _ := m["var_name"].(string)
			strategy, _ := m["strategy"].(string)
			if varName == "" {
				newParams[key] = val
				continue
			}

			hookVal, exists := preHookVars[varName]
			if !exists {
				newParams[key] = val
				continue
			}

			// Convert the pre-hook value into a values list.
			var values []string
			switch v := hookVal.(type) {
			case []interface{}:
				for _, item := range v {
					values = append(values, fmt.Sprint(item))
				}
			case []string:
				values = v
			case string:
				values = []string{v}
			default:
				values = []string{fmt.Sprint(v)}
			}

			if strategy == "" {
				strategy = "round-robin"
			}

			newParams[key] = map[string]any{
				"values":   values,
				"strategy": strategy,
			}
		}
		resolved[i].PathParams = newParams
	}
	return resolved
}

// ResolvePreHookBodyPayload converts body_payload entries (including the
// WebSocket text_body key) that reference a global pre-hook variable via
// {"from": "pre_hook", "var_name": "chat_ids", "strategy": "round-robin"}
// into the standard {"values": [...], "strategy": "..."} envelope.
//
// This mirrors ResolvePreHookPathParams but operates on BodyPayload instead
// of PathParams, enabling {{ws.text_body}} and {{http.body_field}} to pull
// values from the global pre-hook using the same declarative syntax.
//
// Scalar pre-hook values are also converted: "single-id" →
// {"values": ["single-id"], "strategy": "round-robin"} so ResolveParamValue
// / ExtractMessageText handle them uniformly without special-casing.
//
// This is called once after the global pre-hook executes and before VU spawning.
func ResolvePreHookBodyPayload(routes []domexec.RouteDefinition, preHookVars domexec.PreHookResult) []domexec.RouteDefinition {
	if len(preHookVars) == 0 {
		return routes
	}

	resolved := make([]domexec.RouteDefinition, len(routes))
	for i, route := range routes {
		resolved[i] = route
		if len(route.BodyPayload) == 0 {
			continue
		}

		resolved[i].BodyPayload = resolveBodyPayloadEntries(route.BodyPayload, preHookVars)
	}
	return resolved
}

// ResolvePreHookHeaders converts header entries that reference a global pre-hook
// variable via {"from": "pre_hook", "var_name": "token", "strategy": "..."}
// into the standard {"values": [...], "strategy": "..."} envelope — mirroring
// ResolvePreHookPathParams for the Headers map.
func ResolvePreHookHeaders(routes []domexec.RouteDefinition, preHookVars domexec.PreHookResult) []domexec.RouteDefinition {
	if len(preHookVars) == 0 {
		return routes
	}

	resolved := make([]domexec.RouteDefinition, len(routes))
	for i, route := range routes {
		resolved[i] = route
		if len(route.Headers) == 0 {
			continue
		}
		resolved[i].Headers = resolvePreHookMap(route.Headers, preHookVars)
	}
	return resolved
}

// ResolvePreHookQueryParams converts query-param entries that reference a
// global pre-hook variable via {"from": "pre_hook", ...} into the standard
// {"values": [...], "strategy": "..."} envelope.
func ResolvePreHookQueryParams(routes []domexec.RouteDefinition, preHookVars domexec.PreHookResult) []domexec.RouteDefinition {
	if len(preHookVars) == 0 {
		return routes
	}

	resolved := make([]domexec.RouteDefinition, len(routes))
	for i, route := range routes {
		resolved[i] = route
		if len(route.QueryParams) == 0 {
			continue
		}
		resolved[i].QueryParams = resolvePreHookMap(route.QueryParams, preHookVars)
	}
	return resolved
}

// resolveBodyPayloadEntries recursively walks a BodyPayload map and replaces
// any value that is a map with "from": "pre_hook" with the resolved
// {"values": [...], "strategy": "..."} envelope.
func resolveBodyPayloadEntries(payload map[string]any, preHookVars domexec.PreHookResult) map[string]any {
	return resolvePreHookMap(payload, preHookVars)
}

// resolvePreHookMap walks a map and replaces any value that is a map with
// "from": "pre_hook" with the resolved {"values": [...], "strategy": "..."}
// envelope. It recurses one level into nested maps (needed for WS text_body
// nested inside body_payload). Empty maps and maps without "from": "pre_hook"
// are kept as-is but their nested entries are still checked.
func resolvePreHookMap(payload map[string]any, preHookVars domexec.PreHookResult) map[string]any {
	resolved := make(map[string]any, len(payload))
	for key, val := range payload {
		m, ok := val.(map[string]any)
		if !ok {
			resolved[key] = val
			continue
		}

		from, _ := m["from"].(string)
		if from != "pre_hook" {
			// Recurse into nested maps (but only one level — typical body_payload
			// nesting is flat or has at most one level for WS text_body).
			if len(m) > 0 {
				resolved[key] = resolveBodyPayloadEntries(m, preHookVars)
			} else {
				resolved[key] = val
			}
			continue
		}

		varName, _ := m["var_name"].(string)
		strategy, _ := m["strategy"].(string)
		if varName == "" {
			resolved[key] = val
			continue
		}

		hookVal, exists := preHookVars[varName]
		if !exists {
			resolved[key] = val
			continue
		}

		// Convert the pre-hook value into a values list.
		values := preHookValueToSlice(hookVal)
		if len(values) == 0 {
			resolved[key] = val
			continue
		}

		if strategy == "" {
			strategy = "round-robin"
		}

		resolved[key] = map[string]any{
			"values":   values,
			"strategy": strategy,
		}
	}
	return resolved
}

// preHookValueToSlice converts a PreHookResult value to a []string slice.
func preHookValueToSlice(hookVal any) []string {
	switch v := hookVal.(type) {
	case []interface{}:
		values := make([]string, 0, len(v))
		for _, item := range v {
			values = append(values, fmt.Sprint(item))
		}
		return values
	case []string:
		return v
	case string:
		return []string{v}
	default:
		return []string{fmt.Sprint(v)}
	}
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

// multipartBoundary is a fixed boundary so BuildRequestBody (which writes the
// multipart body) and the returned Content-Type agree without sharing state.
const multipartBoundary = "openload-form-boundary"

// BuildRequestBody serialises route.BodyPayload into the bytes to put on the wire
// and returns the matching Content-Type.
//
// The frontend sends a JSON body as a bare object (no content_type key) but wraps
// every non-JSON body in an envelope:
//
//	{"content_type":"text"|"raw"|"binary","text_body":"..."}
//	{"content_type":"form-data"|"urlencoded","fields":{"k":"v", ...}}
//
// Bare objects are marshalled as JSON (Content-Type ""); envelopes are unwrapped
// into their real wire representation. Returns ("", "", nil)→(nil,"",nil) when the
// payload is empty. A non-empty contentType is only returned for envelopes; callers
// fall back to application/json when it is empty.
func BuildRequestBody(route domexec.RouteDefinition) ([]byte, string, error) {
	if len(route.BodyPayload) == 0 {
		return nil, "", nil
	}
	stableKey := route.Method + " " + route.Path + "|body|text_body"
	if body, contentType, ok := renderBodyEnvelope(route.BodyPayload, stableKey); ok {
		return body, contentType, nil
	}
	b, err := json.Marshal(route.BodyPayload)
	return b, "", err
}

// renderBodyEnvelope detects and renders the frontend's non-JSON body envelope.
// ok is false for a bare JSON object (the caller should marshal it as JSON).
func renderBodyEnvelope(payload map[string]any, stableKey string) (body []byte, contentType string, ok bool) {
	ct, _ := payload["content_type"].(string)
	switch ct {
	case "text", "raw", "binary":
		text, has := payload["text_body"]
		if !has {
			return nil, "", false
		}
		// A plain string is sent verbatim; a {"from":"pre_hook",...}/
		// {"values":[...],"strategy":...} envelope is resolved through
		// ResolveParamValue — mirroring injector.ExtractMessageText, which the
		// WebSocket runner uses for the same text_body field.
		if str, isStr := text.(string); isStr {
			return []byte(str), bodyTextContentType(ct), true
		}
		return []byte(ResolveParamValue(text, stableKey, NoRotateIdx)), bodyTextContentType(ct), true
	case "urlencoded":
		fields, has := payload["fields"].(map[string]any)
		if !has {
			return nil, "", false
		}
		return []byte(encodeFormFields(fields)), "application/x-www-form-urlencoded", true
	case "form-data":
		fields, has := payload["fields"].(map[string]any)
		if !has {
			return nil, "", false
		}
		return renderMultipartFields(fields)
	}
	return nil, "", false
}

// bodyTextContentType maps a text-family content_type token to its MIME type.
// "raw" returns "" so the caller keeps its application/json default — raw bodies
// are sent verbatim and the user sets a Content-Type header when they need one.
func bodyTextContentType(ct string) string {
	switch ct {
	case "text":
		return "text/plain; charset=utf-8"
	case "binary":
		return "application/octet-stream"
	default:
		return ""
	}
}

// encodeFormFields renders fields as application/x-www-form-urlencoded.
// Values are resolved through ResolveParamValue so {{templates}} and multi-value
// envelopes behave the same as query/path params. url.Values.Encode sorts keys.
func encodeFormFields(fields map[string]any) string {
	vals := url.Values{}
	for key, raw := range fields {
		vals.Set(key, ResolveParamValue(raw, "body|form|"+key, NoRotateIdx))
	}
	return vals.Encode()
}

// renderMultipartFields renders fields as multipart/form-data with a fixed boundary.
func renderMultipartFields(fields map[string]any) ([]byte, string, bool) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.SetBoundary(multipartBoundary)
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys) // deterministic field order
	for _, key := range keys {
		_ = w.WriteField(key, ResolveParamValue(fields[key], "body|multipart|"+key, NoRotateIdx))
	}
	_ = w.Close()
	return buf.Bytes(), w.FormDataContentType(), true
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
		// A bare object (JSON content-type) — send it as JSON, not Go's map[...] format.
		if b, err := json.Marshal(m); err == nil {
			return string(b)
		}
	}
	return fmt.Sprintf("%v", payload)
}
