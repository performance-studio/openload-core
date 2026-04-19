package sequence

import (
	"encoding/json"
	"strings"
)

// Injector injects variable values into HTTP requests.
type Injector struct {
	Into    string // "path" | "header" | "body"
	Key     string // header name, body key, or path placeholder
	VarName string // Variable name to inject
}

// InjectPath injects a variable into a URL path template.
// E.g., "/api/users/{user_id}" + {"user_id": "123"} => "/api/users/123"
func InjectPath(path string, varName string, value string) string {
	placeholder := "{" + varName + "}"
	return strings.ReplaceAll(path, placeholder, value)
}

// InjectHeaders injects a variable into request headers.
func InjectHeaders(headers map[string]string, key string, value string) map[string]string {
	if headers == nil {
		headers = make(map[string]string)
	}
	headers[key] = value
	return headers
}

// InjectBody injects a variable into request body at a JSON key path.
// For now, support flat keys only (e.g., "user_id" in {"user_id": "..."}).
func InjectBody(body map[string]interface{}, key string, value string) map[string]interface{} {
	if body == nil {
		body = make(map[string]interface{})
	}
	body[key] = value
	return body
}

// ApplyInjections applies all injections to a step's path, headers, and body.
func ApplyInjections(path string, headers map[string]string, body map[string]interface{}, injections []Injector, vars map[string]string) (string, map[string]string, map[string]interface{}) {
	for _, inj := range injections {
		value, ok := vars[inj.VarName]
		if !ok {
			continue // Skip if variable not found
		}

		switch inj.Into {
		case "path":
			path = InjectPath(path, inj.Key, value)
		case "header":
			headers = InjectHeaders(headers, inj.Key, value)
		case "body":
			body = InjectBody(body, inj.Key, value)
		}
	}
	return path, headers, body
}

// StepRequest represents an HTTP request built from a step with variables applied.
type StepRequest struct {
	Method  string
	Path    string
	Headers map[string]string
	Body    map[string]interface{}
}

// BuildRequest builds an HTTP request from a step, applying variable injections.
func BuildRequest(stepMethod, stepPath string, stepHeaders map[string]interface{}, stepBody map[string]interface{}, injections []Injector, vars map[string]string) StepRequest {
	// Convert headers from map[string]interface{} to map[string]string
	headers := make(map[string]string)
	for k, v := range stepHeaders {
		if s, ok := v.(string); ok {
			headers[k] = s
		}
	}

	// Convert body from map[string]interface{} (already correct type)
	body := stepBody
	if body == nil {
		body = make(map[string]interface{})
	}

	// Apply injections
	path, headers, body := ApplyInjections(stepPath, headers, body, injections, vars)

	return StepRequest{
		Method:  stepMethod,
		Path:    path,
		Headers: headers,
		Body:    body,
	}
}

// BodyAsJSON converts step body to JSON bytes for HTTP request.
func (sr *StepRequest) BodyAsJSON() ([]byte, error) {
	if len(sr.Body) == 0 {
		return nil, nil
	}
	return json.Marshal(sr.Body)
}
