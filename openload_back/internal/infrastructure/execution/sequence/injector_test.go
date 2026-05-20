package sequence

import (
	"encoding/json"
	"testing"
)

// -- InjectPath ---------------------------------------------------------------

func TestInjectPath_SinglePlaceholder(t *testing.T) {
	t.Parallel()
	got := InjectPath("/api/users/{user_id}", "user_id", "42")
	if got != "/api/users/42" {
		t.Errorf("want '/api/users/42', got %q", got)
	}
}

func TestInjectPath_MultiplePlaceholders_SameVar(t *testing.T) {
	t.Parallel()
	got := InjectPath("/{id}/items/{id}", "id", "99")
	if got != "/99/items/99" {
		t.Errorf("want '/99/items/99', got %q", got)
	}
}

func TestInjectPath_NoPlaceholder_Unchanged(t *testing.T) {
	t.Parallel()
	got := InjectPath("/api/static", "id", "42")
	if got != "/api/static" {
		t.Errorf("no placeholder: want '/api/static', got %q", got)
	}
}

func TestInjectPath_EmptyValue(t *testing.T) {
	t.Parallel()
	got := InjectPath("/api/{id}", "id", "")
	if got != "/api/" {
		t.Errorf("empty value: want '/api/', got %q", got)
	}
}

func TestInjectPath_MismatchedVarName_Unchanged(t *testing.T) {
	t.Parallel()
	got := InjectPath("/api/{user_id}", "order_id", "123")
	if got != "/api/{user_id}" {
		t.Errorf("mismatched var name: path should be unchanged, got %q", got)
	}
}

// -- InjectHeaders ------------------------------------------------------------

func TestInjectHeaders_SetNew(t *testing.T) {
	t.Parallel()
	h := map[string]string{"Content-Type": "application/json"}
	got := InjectHeaders(h, "X-Auth-Token", "secret")
	if got["X-Auth-Token"] != "secret" {
		t.Errorf("want 'secret', got %q", got["X-Auth-Token"])
	}
	if got["Content-Type"] != "application/json" {
		t.Error("existing header should be preserved")
	}
}

func TestInjectHeaders_OverwriteExisting(t *testing.T) {
	t.Parallel()
	h := map[string]string{"Authorization": "Bearer old"}
	got := InjectHeaders(h, "Authorization", "Bearer new")
	if got["Authorization"] != "Bearer new" {
		t.Errorf("want 'Bearer new', got %q", got["Authorization"])
	}
}

func TestInjectHeaders_NilMap_CreatesNew(t *testing.T) {
	t.Parallel()
	got := InjectHeaders(nil, "X-Key", "value")
	if got == nil {
		t.Fatal("InjectHeaders(nil) returned nil map")
	}
	if got["X-Key"] != "value" {
		t.Errorf("want 'value', got %q", got["X-Key"])
	}
}

// -- InjectBody ---------------------------------------------------------------

func TestInjectBody_SetNew(t *testing.T) {
	t.Parallel()
	body := map[string]interface{}{"existing": "field"}
	got := InjectBody(body, "user_id", "42")
	if got["user_id"] != "42" {
		t.Errorf("want '42', got %v", got["user_id"])
	}
	if got["existing"] != "field" {
		t.Error("existing field should be preserved")
	}
}

func TestInjectBody_OverwriteExisting(t *testing.T) {
	t.Parallel()
	body := map[string]interface{}{"role": "user"}
	got := InjectBody(body, "role", "admin")
	if got["role"] != "admin" {
		t.Errorf("want 'admin', got %v", got["role"])
	}
}

func TestInjectBody_NilMap_CreatesNew(t *testing.T) {
	t.Parallel()
	got := InjectBody(nil, "key", "val")
	if got == nil {
		t.Fatal("InjectBody(nil) returned nil map")
	}
	if got["key"] != "val" {
		t.Errorf("want 'val', got %v", got["key"])
	}
}

// -- ApplyInjections ----------------------------------------------------------

func TestApplyInjections_Path(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "path", Key: "user_id", VarName: "uid"}}
	vars := map[string]string{"uid": "7"}
	path, _, _ := ApplyInjections("/users/{user_id}", nil, nil, injections, vars)
	if path != "/users/7" {
		t.Errorf("want '/users/7', got %q", path)
	}
}

func TestApplyInjections_Header(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "header", Key: "X-Session", VarName: "sess"}}
	vars := map[string]string{"sess": "tok999"}
	_, headers, _ := ApplyInjections("/path", nil, nil, injections, vars)
	if headers["X-Session"] != "tok999" {
		t.Errorf("want 'tok999', got %q", headers["X-Session"])
	}
}

func TestApplyInjections_Body(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "body", Key: "email", VarName: "e"}}
	vars := map[string]string{"e": "test@example.com"}
	_, _, body := ApplyInjections("/path", nil, nil, injections, vars)
	if body["email"] != "test@example.com" {
		t.Errorf("want 'test@example.com', got %v", body["email"])
	}
}

func TestApplyInjections_MissingVar_Skipped(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "path", Key: "id", VarName: "missing"}}
	vars := map[string]string{}
	path, _, _ := ApplyInjections("/items/{id}", nil, nil, injections, vars)
	if path != "/items/{id}" {
		t.Errorf("missing var: path should be unchanged, got %q", path)
	}
}

func TestApplyInjections_MultipleTargets(t *testing.T) {
	t.Parallel()
	injections := []Injector{
		{Into: "path", Key: "id", VarName: "uid"},
		{Into: "header", Key: "X-User", VarName: "uid"},
		{Into: "body", Key: "user_id", VarName: "uid"},
	}
	vars := map[string]string{"uid": "55"}
	path, headers, body := ApplyInjections("/users/{id}", nil, nil, injections, vars)
	if path != "/users/55" {
		t.Errorf("path: want '/users/55', got %q", path)
	}
	if headers["X-User"] != "55" {
		t.Errorf("header: want '55', got %q", headers["X-User"])
	}
	if body["user_id"] != "55" {
		t.Errorf("body: want '55', got %v", body["user_id"])
	}
}

func TestApplyInjections_UnknownTarget_Ignored(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "query", Key: "page", VarName: "p"}}
	vars := map[string]string{"p": "2"}
	// Should not panic; path/headers/body should be unchanged.
	path, headers, body := ApplyInjections("/list", nil, nil, injections, vars)
	if path != "/list" {
		t.Errorf("unknown target: path should be unchanged, got %q", path)
	}
	if len(headers) != 0 || len(body) != 0 {
		t.Error("unknown target: headers/body should remain empty")
	}
}

func TestApplyInjections_EmptyInjections(t *testing.T) {
	t.Parallel()
	path, headers, body := ApplyInjections("/path", map[string]string{"k": "v"}, map[string]interface{}{"x": 1}, nil, map[string]string{"a": "b"})
	if path != "/path" {
		t.Errorf("no injections: path unchanged, got %q", path)
	}
	if headers["k"] != "v" {
		t.Error("no injections: headers unchanged")
	}
	if body["x"] != 1 {
		t.Error("no injections: body unchanged")
	}
}

// -- BuildRequest -------------------------------------------------------------

func TestBuildRequest_ConvertsMixedHeaders(t *testing.T) {
	t.Parallel()
	stepHeaders := map[string]interface{}{
		"Content-Type": "application/json",
		"X-Skip":       12345, // non-string values should be skipped
	}
	req := BuildRequest("POST", "/path", stepHeaders, nil, nil, nil)
	if req.Headers["Content-Type"] != "application/json" {
		t.Errorf("want 'application/json', got %q", req.Headers["Content-Type"])
	}
	if _, exists := req.Headers["X-Skip"]; exists {
		t.Error("non-string header value should be dropped")
	}
}

func TestBuildRequest_NilBody_InitialisedEmpty(t *testing.T) {
	t.Parallel()
	req := BuildRequest("GET", "/path", nil, nil, nil, nil)
	if req.Body == nil {
		t.Error("nil body should be initialised to empty map")
	}
}

func TestBuildRequest_AppliesInjections(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "path", Key: "id", VarName: "userId"}}
	vars := map[string]string{"userId": "88"}
	req := BuildRequest("GET", "/users/{id}", nil, nil, injections, vars)
	if req.Path != "/users/88" {
		t.Errorf("want '/users/88', got %q", req.Path)
	}
}

func TestBuildRequest_MethodPreserved(t *testing.T) {
	t.Parallel()
	req := BuildRequest("DELETE", "/res/1", nil, nil, nil, nil)
	if req.Method != "DELETE" {
		t.Errorf("want 'DELETE', got %q", req.Method)
	}
}

// -- StepRequest.BodyAsJSON ---------------------------------------------------

func TestBodyAsJSON_EmptyBody_ReturnsNil(t *testing.T) {
	t.Parallel()
	sr := StepRequest{}
	data, err := sr.BodyAsJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data != nil {
		t.Errorf("empty body: want nil, got %v", data)
	}
}

func TestBodyAsJSON_NonEmptyBody_ReturnsJSON(t *testing.T) {
	t.Parallel()
	sr := StepRequest{Body: map[string]interface{}{"key": "value"}}
	data, err := sr.BodyAsJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if decoded["key"] != "value" {
		t.Errorf("want 'value', got %v", decoded["key"])
	}
}

func TestBodyAsJSON_MultipleFields(t *testing.T) {
	t.Parallel()
	sr := StepRequest{Body: map[string]interface{}{"a": "1", "b": "2"}}
	data, err := sr.BodyAsJSON()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("result is not valid JSON: %v", err)
	}
	if len(decoded) != 2 {
		t.Errorf("want 2 fields, got %d", len(decoded))
	}
}
