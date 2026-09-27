package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// toDatasetRoute converts a raw map (from JSON storage) to a typed DatasetRoute.
// Unknown fields in the raw map are intentionally ignored — they are UI-only metadata
// not needed during execution.
func toDatasetRoute(raw map[string]interface{}) DatasetRoute {
	r := DatasetRoute{
		Method:    rawString(raw, "method"),
		Path:      rawString(raw, "path"),
		TargetURL: rawString(raw, "target_url"),
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	if r.Path == "" {
		r.Path = "/"
	}

	if bp, ok := raw["body_payload"].(map[string]interface{}); ok {
		r.BodyPayload = &DatasetRouteBodyPayload{
			ContentType: rawString(bp, "content_type"),
			TextBody:    rawString(bp, "text_body"),
		}
	}

	if hs, ok := raw["headers"].([]interface{}); ok {
		for _, h := range hs {
			if hm, ok := h.(map[string]interface{}); ok {
				if key := rawString(hm, "key"); key != "" {
					r.Headers = append(r.Headers, DatasetRouteKV{Key: key, Value: rawString(hm, "value")})
				}
			}
		}
	}

	if qs, ok := raw["query_params"].([]interface{}); ok {
		for _, q := range qs {
			if qm, ok := q.(map[string]interface{}); ok {
				if key := rawString(qm, "key"); key != "" {
					r.QueryParams = append(r.QueryParams, DatasetRouteKV{Key: key, Value: rawString(qm, "value")})
				}
			}
		}
	}

	switch v := raw["timeout_ms"].(type) {
	case float64:
		r.TimeoutMS = v
	case string:
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			r.TimeoutMS = n
		}
	}

	r.ExpectedStatusCode = 200
	switch v := raw["expected_status_code"].(type) {
	case float64:
		r.ExpectedStatusCode = int(v)
	case int:
		r.ExpectedStatusCode = v
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			r.ExpectedStatusCode = n
		}
	}

	if vs, ok := raw["vars"].([]interface{}); ok {
		for _, v := range vs {
			if vm, ok := v.(map[string]interface{}); ok {
				name := rawString(vm, "name")
				if name == "" {
					continue
				}
				r.Vars = append(r.Vars, DatasetRouteVar{
					Name:     name,
					JSONPath: rawString(vm, "jsonpath"),
					Regex:    rawString(vm, "regex"),
				})
			}
		}
	}
	return r
}

// rawString extracts a string field from map[string]interface{}, returning "" when
// the key is absent or its value is not a string.
func rawString(m map[string]interface{}, key string) string {
	v, _ := m[key].(string)
	return v
}

func (uc *UseCase) makeHTTPRequest(ctx context.Context, client *http.Client, targetURL string, route DatasetRoute, vars map[string]string) (string, error) {
	path := uc.resolveTemplates(route.Path, vars)

	if route.TargetURL != "" {
		targetURL = route.TargetURL
	}

	var fullURL string
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		fullURL = path
	} else if targetURL != "" {
		fullURL = strings.TrimRight(targetURL, "/") + path
	} else {
		return "", fmt.Errorf("route has no target URL and no global target URL is set (path: %s)", path)
	}

	fullURL = uc.resolveTemplates(fullURL, vars)

	if err := uc.checkSafeHost(fullURL); err != nil {
		return "", fmt.Errorf("blocked request to %s: %w", fullURL, err)
	}

	var contentType string
	var bodyStr string
	if route.BodyPayload != nil && route.BodyPayload.ContentType != "" && route.BodyPayload.ContentType != "none" {
		contentType = route.BodyPayload.ContentType
		bodyStr = uc.resolveTemplates(route.BodyPayload.TextBody, vars)
	}

	var reqCtx context.Context
	var cancel context.CancelFunc
	if route.TimeoutMS > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, time.Duration(route.TimeoutMS)*time.Millisecond)
		defer cancel()
	} else {
		reqCtx = ctx
	}

	var reqBody io.Reader
	if bodyStr != "" {
		reqBody = strings.NewReader(bodyStr)
	}

	req, err := http.NewRequestWithContext(reqCtx, route.Method, fullURL, reqBody)
	if err != nil {
		return "", err
	}

	switch contentType {
	case "json":
		req.Header.Set("Content-Type", "application/json")
	case "text":
		req.Header.Set("Content-Type", "text/plain")
	case "urlencoded":
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	for _, h := range route.Headers {
		req.Header.Set(h.Key, uc.resolveTemplates(h.Value, vars))
	}

	if len(route.QueryParams) > 0 {
		q := req.URL.Query()
		for _, p := range route.QueryParams {
			q.Set(p.Key, uc.resolveTemplates(p.Value, vars))
		}
		req.URL.RawQuery = q.Encode()
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return "", err
	}

	if resp.StatusCode != route.ExpectedStatusCode {
		return "", fmt.Errorf("unexpected status %d (expected %d): %s",
			resp.StatusCode, route.ExpectedStatusCode, string(bodyBytes))
	}

	return string(bodyBytes), nil
}

// extractRouteVars reads the route's Vars list and extracts named values from the response body.
func (uc *UseCase) extractRouteVars(body string, route DatasetRoute) map[string]string {
	result := map[string]string{}
	for _, rv := range route.Vars {
		if rv.Name == "" {
			continue
		}
		if rv.JSONPath != "" {
			var data interface{}
			if json.Unmarshal([]byte(body), &data) == nil {
				if val := uc.getJSONPath(data, rv.JSONPath); val != nil {
					result[rv.Name] = fmt.Sprintf("%v", val)
				}
			}
		} else if rv.Regex != "" {
			if compiled, err := uc.getCompiledRegex(rv.Regex); err == nil {
				if matches := compiled.FindStringSubmatch(body); len(matches) > 1 {
					result[rv.Name] = matches[1]
				}
			}
		}
	}
	return result
}
