package execution

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func routeWithInjections(path string, injections []Injection) RouteDefinition {
	return RouteDefinition{
		Method:     "GET",
		Path:       path,
		Injections: injections,
	}
}

func TestApplyInjections_NoInjections_ReturnsRouteUnchanged(t *testing.T) {
	t.Parallel()
	route := routeWithInjections("/api/users/{id}", nil)
	got := ApplyInjections(route, map[string]string{"id": "42"})
	assert.Equal(t, route.Path, got.Path, "no injections: path should be unchanged")
}

func TestApplyInjections_EmptyVars_ReturnsRouteUnchanged(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "id", VarName: "id"}}
	route := routeWithInjections("/api/{id}", inj)
	assert.Equal(t, "/api/{id}", ApplyInjections(route, nil).Path, "empty vars: path should be unchanged")
}

func TestApplyInjections_Path_ReplacesPlaceholder(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "user_id", VarName: "uid"}}
	route := routeWithInjections("/users/{user_id}", inj)
	assert.Equal(t, "/users/99", ApplyInjections(route, map[string]string{"uid": "99"}).Path)
}

func TestApplyInjections_Path_KeyWithBraces_Normalised(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "{id}", VarName: "id"}}
	route := routeWithInjections("/items/{id}", inj)
	assert.Equal(t, "/items/5", ApplyInjections(route, map[string]string{"id": "5"}).Path)
}

func TestApplyInjections_Path_MultiplePlaceholders_SameVar(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "id", VarName: "id"}}
	route := routeWithInjections("/{id}/sub/{id}", inj)
	assert.Equal(t, "/7/sub/7", ApplyInjections(route, map[string]string{"id": "7"}).Path)
}

func TestApplyInjections_Path_MissingVar_Skipped(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "id", VarName: "missing"}}
	route := routeWithInjections("/items/{id}", inj)
	assert.Equal(t, "/items/{id}", ApplyInjections(route, map[string]string{"other": "val"}).Path,
		"missing var: path should be unchanged")
}

func TestApplyInjections_Query_AddsParam(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoQuery, Key: "page", VarName: "p"}}
	route := routeWithInjections("/list", inj)
	assert.Equal(t, "3", ApplyInjections(route, map[string]string{"p": "3"}).QueryParams["page"])
}

func TestApplyInjections_Query_PreservesExistingParams(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoQuery, Key: "token", VarName: "tok"}}
	route := RouteDefinition{Path: "/search", Injections: inj, QueryParams: map[string]any{"limit": "10"}}
	got := ApplyInjections(route, map[string]string{"tok": "abc"})
	assert.Equal(t, "10", got.QueryParams["limit"], "existing query param should be preserved")
	assert.Equal(t, "abc", got.QueryParams["token"])
}

func TestApplyInjections_Query_DoesNotMutateOriginal(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoQuery, Key: "new", VarName: "n"}}
	original := map[string]any{"existing": "yes"}
	route := RouteDefinition{Path: "/path", Injections: inj, QueryParams: original}
	ApplyInjections(route, map[string]string{"n": "x"})
	assert.NotContains(t, original, "new", "ApplyInjections must not mutate the original QueryParams map")
}

func TestApplyInjections_Header_AddsHeader(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoHeader, Key: "X-User", VarName: "user"}}
	route := routeWithInjections("/api", inj)
	assert.Equal(t, "alice", ApplyInjections(route, map[string]string{"user": "alice"}).Headers["X-User"])
}

func TestApplyInjections_Header_PreservesExistingHeaders(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoHeader, Key: "X-New", VarName: "n"}}
	route := RouteDefinition{Path: "/api", Injections: inj, Headers: map[string]any{"Content-Type": "application/json"}}
	assert.Equal(t, "application/json", ApplyInjections(route, map[string]string{"n": "val"}).Headers["Content-Type"],
		"existing header should be preserved")
}

func TestApplyInjections_Header_DoesNotMutateOriginal(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoHeader, Key: "X-Inject", VarName: "x"}}
	original := map[string]any{"Existing": "yes"}
	route := RouteDefinition{Path: "/p", Injections: inj, Headers: original}
	ApplyInjections(route, map[string]string{"x": "v"})
	assert.NotContains(t, original, "X-Inject", "ApplyInjections must not mutate the original Headers map")
}

func TestApplyInjections_Body_AddsField(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoBody, Key: "email", VarName: "e"}}
	route := routeWithInjections("/create", inj)
	assert.Equal(t, "user@example.com", ApplyInjections(route, map[string]string{"e": "user@example.com"}).BodyPayload["email"])
}

func TestApplyInjections_Body_PreservesExistingFields(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoBody, Key: "role", VarName: "r"}}
	route := RouteDefinition{Path: "/create", Injections: inj, BodyPayload: map[string]any{"name": "Alice"}}
	got := ApplyInjections(route, map[string]string{"r": "admin"})
	assert.Equal(t, "Alice", got.BodyPayload["name"], "existing body field should be preserved")
	assert.Equal(t, "admin", got.BodyPayload["role"])
}

func TestApplyInjections_Body_DoesNotMutateOriginal(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoBody, Key: "injected", VarName: "i"}}
	original := map[string]any{"base": "keep"}
	route := RouteDefinition{Path: "/p", Injections: inj, BodyPayload: original}
	ApplyInjections(route, map[string]string{"i": "val"})
	assert.NotContains(t, original, "injected", "ApplyInjections must not mutate the original BodyPayload map")
}

func TestApplyInjections_AllTargets_Applied(t *testing.T) {
	t.Parallel()
	inj := []Injection{
		{Into: InjectionIntoPath, Key: "id", VarName: "uid"},
		{Into: InjectionIntoQuery, Key: "q", VarName: "uid"},
		{Into: InjectionIntoHeader, Key: "X-ID", VarName: "uid"},
		{Into: InjectionIntoBody, Key: "user_id", VarName: "uid"},
	}
	route := RouteDefinition{Path: "/users/{id}", Injections: inj}
	got := ApplyInjections(route, map[string]string{"uid": "123"})
	assert.Equal(t, "/users/123", got.Path)
	assert.Equal(t, "123", got.QueryParams["q"])
	assert.Equal(t, "123", got.Headers["X-ID"])
	assert.Equal(t, "123", got.BodyPayload["user_id"])
}

func TestApplyInjections_MultipleVars_EachApplied(t *testing.T) {
	t.Parallel()
	inj := []Injection{
		{Into: InjectionIntoPath, Key: "uid", VarName: "uid"},
		{Into: InjectionIntoPath, Key: "tid", VarName: "tid"},
	}
	route := routeWithInjections("/users/{uid}/tasks/{tid}", inj)
	assert.Equal(t, "/users/10/tasks/20", ApplyInjections(route, map[string]string{"uid": "10", "tid": "20"}).Path)
}
