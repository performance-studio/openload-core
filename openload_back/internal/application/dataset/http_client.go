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

func (uc *UseCase) makeHTTPRequest(ctx context.Context, client *http.Client, targetURL string, route map[string]interface{}, vars map[string]string) (string, error) {
	method, _ := route["method"].(string)
	if method == "" {
		method = "GET"
	}

	path, _ := route["path"].(string)
	if path == "" {
		path = "/"
	}

	routeTargetURL, _ := route["target_url"].(string)
	if routeTargetURL != "" {
		targetURL = routeTargetURL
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

	if err := isSafeURL(fullURL); err != nil {
		return "", fmt.Errorf("blocked request to %s: %w", fullURL, err)
	}

	var bodyReader io.Reader
	var contentType string
	if bodyPayload, ok := route["body_payload"].(map[string]interface{}); ok {
		contentType, _ = bodyPayload["content_type"].(string)
		if contentType != "" && contentType != "none" {
			textBody, _ := bodyPayload["text_body"].(string)
			textBody = uc.resolveTemplates(textBody, vars)
			bodyReader = strings.NewReader(textBody)
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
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

	if headers, ok := route["headers"].([]interface{}); ok {
		for _, h := range headers {
			if hm, ok := h.(map[string]interface{}); ok {
				key, _ := hm["key"].(string)
				value, _ := hm["value"].(string)
				if key != "" {
					req.Header.Set(key, uc.resolveTemplates(value, vars))
				}
			}
		}
	}

	if queryParams, ok := route["query_params"].([]interface{}); ok {
		q := req.URL.Query()
		for _, p := range queryParams {
			if pm, ok := p.(map[string]interface{}); ok {
				key, _ := pm["key"].(string)
				value, _ := pm["value"].(string)
				if key != "" {
					q.Set(key, uc.resolveTemplates(value, vars))
				}
			}
		}
		req.URL.RawQuery = q.Encode()
	}

	if timeoutRaw, ok := route["timeout_ms"]; ok {
		var ms float64
		switch v := timeoutRaw.(type) {
		case float64:
			ms = v
		case string:
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				ms = n
			}
		}
		if ms > 0 {
			var routeCancel context.CancelFunc
			ctx, routeCancel = context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
			defer routeCancel()
			req = req.WithContext(ctx)
		}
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

	expectedStatus := 200
	if v, ok := route["expected_status_code"]; ok {
		switch s := v.(type) {
		case float64:
			expectedStatus = int(s)
		case int:
			expectedStatus = s
		case string:
			if parsed, err := strconv.Atoi(s); err == nil {
				expectedStatus = parsed
			}
		}
	}
	if resp.StatusCode != expectedStatus {
		return "", fmt.Errorf("unexpected status %d (expected %d): %s", resp.StatusCode, expectedStatus, string(bodyBytes))
	}

	return string(bodyBytes), nil
}

// extractRouteVars reads the route's "vars" array and extracts values from the response body.
// Format: [{"name": "token", "jsonpath": "$.access_token"}, {"name": "id", "regex": "\"id\":(\\d+)"}]
func (uc *UseCase) extractRouteVars(body string, route map[string]interface{}) map[string]string {
	result := map[string]string{}
	varsRaw, ok := route["vars"].([]interface{})
	if !ok {
		return result
	}
	for _, v := range varsRaw {
		vm, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := vm["name"].(string)
		if name == "" {
			continue
		}
		if jp, ok := vm["jsonpath"].(string); ok && jp != "" {
			var data interface{}
			if json.Unmarshal([]byte(body), &data) == nil {
				if val := uc.getJSONPath(data, jp); val != nil {
					result[name] = fmt.Sprintf("%v", val)
				}
			}
		} else if re, ok := vm["regex"].(string); ok && re != "" {
			if compiled, err := uc.getCompiledRegex(re); err == nil {
				if matches := compiled.FindStringSubmatch(body); len(matches) > 1 {
					result[name] = matches[1]
				}
			}
		}
	}
	return result
}
