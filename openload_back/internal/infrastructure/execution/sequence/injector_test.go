package sequence

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInjectPath_SinglePlaceholder(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/api/users/42", InjectPath("/api/users/{user_id}", "user_id", "42"))
}

func TestInjectPath_MultiplePlaceholders_SameVar(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/99/items/99", InjectPath("/{id}/items/{id}", "id", "99"))
}

func TestInjectPath_NoPlaceholder_Unchanged(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/api/static", InjectPath("/api/static", "id", "42"))
}

func TestInjectPath_EmptyValue(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/api/", InjectPath("/api/{id}", "id", ""))
}

func TestInjectPath_MismatchedVarName_Unchanged(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/api/{user_id}", InjectPath("/api/{user_id}", "order_id", "123"))
}

func TestInjectHeaders_SetNew(t *testing.T) {
	t.Parallel()
	h := map[string]string{"Content-Type": "application/json"}
	got := InjectHeaders(h, "X-Auth-Token", "secret")
	assert.Equal(t, "secret", got["X-Auth-Token"])
	assert.Equal(t, "application/json", got["Content-Type"])
}

func TestInjectHeaders_OverwriteExisting(t *testing.T) {
	t.Parallel()
	h := map[string]string{"Authorization": "Bearer old"}
	got := InjectHeaders(h, "Authorization", "Bearer new")
	assert.Equal(t, "Bearer new", got["Authorization"])
}

func TestInjectHeaders_NilMap_CreatesNew(t *testing.T) {
	t.Parallel()
	got := InjectHeaders(nil, "X-Key", "value")
	require.NotNil(t, got, "InjectHeaders(nil) returned nil map")
	assert.Equal(t, "value", got["X-Key"])
}

func TestInjectBody_SetNew(t *testing.T) {
	t.Parallel()
	body := map[string]interface{}{"existing": "field"}
	got := InjectBody(body, "user_id", "42")
	assert.Equal(t, "42", got["user_id"])
	assert.Equal(t, "field", got["existing"])
}

func TestInjectBody_OverwriteExisting(t *testing.T) {
	t.Parallel()
	body := map[string]interface{}{"role": "user"}
	got := InjectBody(body, "role", "admin")
	assert.Equal(t, "admin", got["role"])
}

func TestInjectBody_NilMap_CreatesNew(t *testing.T) {
	t.Parallel()
	got := InjectBody(nil, "key", "val")
	require.NotNil(t, got, "InjectBody(nil) returned nil map")
	assert.Equal(t, "val", got["key"])
}

func TestApplyInjections_Path(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "path", Key: "user_id", VarName: "uid"}}
	vars := map[string]string{"uid": "7"}
	path, _, _ := ApplyInjections("/users/{user_id}", nil, nil, injections, vars)
	assert.Equal(t, "/users/7", path)
}

func TestApplyInjections_Header(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "header", Key: "X-Session", VarName: "sess"}}
	vars := map[string]string{"sess": "tok999"}
	_, headers, _ := ApplyInjections("/path", nil, nil, injections, vars)
	assert.Equal(t, "tok999", headers["X-Session"])
}

func TestApplyInjections_Body(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "body", Key: "email", VarName: "e"}}
	vars := map[string]string{"e": "test@example.com"}
	_, _, body := ApplyInjections("/path", nil, nil, injections, vars)
	assert.Equal(t, "test@example.com", body["email"])
}

func TestApplyInjections_MissingVar_Skipped(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "path", Key: "id", VarName: "missing"}}
	vars := map[string]string{}
	path, _, _ := ApplyInjections("/items/{id}", nil, nil, injections, vars)
	assert.Equal(t, "/items/{id}", path)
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
	assert.Equal(t, "/users/55", path)
	assert.Equal(t, "55", headers["X-User"])
	assert.Equal(t, "55", body["user_id"])
}

func TestApplyInjections_UnknownTarget_Ignored(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "query", Key: "page", VarName: "p"}}
	vars := map[string]string{"p": "2"}
	path, headers, body := ApplyInjections("/list", nil, nil, injections, vars)
	assert.Equal(t, "/list", path)
	assert.Empty(t, headers)
	assert.Empty(t, body)
}

func TestApplyInjections_EmptyInjections(t *testing.T) {
	t.Parallel()
	path, headers, body := ApplyInjections("/path", map[string]string{"k": "v"}, map[string]interface{}{"x": 1}, nil, map[string]string{"a": "b"})
	assert.Equal(t, "/path", path)
	assert.Equal(t, "v", headers["k"])
	assert.Equal(t, 1, body["x"])
}

func TestBuildRequest_ConvertsMixedHeaders(t *testing.T) {
	t.Parallel()
	stepHeaders := map[string]interface{}{
		"Content-Type": "application/json",
		"X-Skip":       12345,
	}
	req := BuildRequest("POST", "/path", stepHeaders, nil, nil, nil)
	assert.Equal(t, "application/json", req.Headers["Content-Type"])
	assert.NotContains(t, req.Headers, "X-Skip")
}

func TestBuildRequest_NilBody_InitialisedEmpty(t *testing.T) {
	t.Parallel()
	req := BuildRequest("GET", "/path", nil, nil, nil, nil)
	assert.NotNil(t, req.Body)
}

func TestBuildRequest_AppliesInjections(t *testing.T) {
	t.Parallel()
	injections := []Injector{{Into: "path", Key: "id", VarName: "userId"}}
	vars := map[string]string{"userId": "88"}
	req := BuildRequest("GET", "/users/{id}", nil, nil, injections, vars)
	assert.Equal(t, "/users/88", req.Path)
}

func TestBuildRequest_MethodPreserved(t *testing.T) {
	t.Parallel()
	req := BuildRequest("DELETE", "/res/1", nil, nil, nil, nil)
	assert.Equal(t, "DELETE", req.Method)
}

func TestBodyAsJSON_EmptyBody_ReturnsNil(t *testing.T) {
	t.Parallel()
	sr := StepRequest{}
	data, err := sr.BodyAsJSON()
	require.NoError(t, err)
	assert.Nil(t, data)
}

func TestBodyAsJSON_NonEmptyBody_ReturnsJSON(t *testing.T) {
	t.Parallel()
	sr := StepRequest{Body: map[string]interface{}{"key": "value"}}
	data, err := sr.BodyAsJSON()
	require.NoError(t, err)
	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &decoded))
	assert.Equal(t, "value", decoded["key"])
}

func TestBodyAsJSON_MultipleFields(t *testing.T) {
	t.Parallel()
	sr := StepRequest{Body: map[string]interface{}{"a": "1", "b": "2"}}
	data, err := sr.BodyAsJSON()
	require.NoError(t, err)
	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &decoded))
	assert.Len(t, decoded, 2)
}
