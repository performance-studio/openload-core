package execution

import (
	"testing"
)

func routeWithInjections(path string, injections []Injection) RouteDefinition {
	return RouteDefinition{
		Method:     "GET",
		Path:       path,
		Injections: injections,
	}
}

// -- Early-exit guards --------------------------------------------------------

func TestApplyInjections_NoInjections_ReturnsRouteUnchanged(t *testing.T) {
	t.Parallel()
	route := routeWithInjections("/api/users/{id}", nil)
	vars := map[string]string{"id": "42"}
	got := ApplyInjections(route, vars)
	if got.Path != route.Path {
		t.Errorf("no injections: path should be unchanged, got %q", got.Path)
	}
}

func TestApplyInjections_EmptyVars_ReturnsRouteUnchanged(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "id", VarName: "id"}}
	route := routeWithInjections("/api/{id}", inj)
	got := ApplyInjections(route, nil)
	if got.Path != "/api/{id}" {
		t.Errorf("empty vars: path should be unchanged, got %q", got.Path)
	}
}

// -- Path injection -----------------------------------------------------------

func TestApplyInjections_Path_ReplacesPlaceholder(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "user_id", VarName: "uid"}}
	route := routeWithInjections("/users/{user_id}", inj)
	got := ApplyInjections(route, map[string]string{"uid": "99"})
	if got.Path != "/users/99" {
		t.Errorf("want '/users/99', got %q", got.Path)
	}
}

func TestApplyInjections_Path_KeyWithBraces_Normalised(t *testing.T) {
	t.Parallel()
	// Key is stored with braces in some callers; the function should strip them.
	inj := []Injection{{Into: InjectionIntoPath, Key: "{id}", VarName: "id"}}
	route := routeWithInjections("/items/{id}", inj)
	got := ApplyInjections(route, map[string]string{"id": "5"})
	if got.Path != "/items/5" {
		t.Errorf("braced key: want '/items/5', got %q", got.Path)
	}
}

func TestApplyInjections_Path_MultiplePlaceholders_SameVar(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "id", VarName: "id"}}
	route := routeWithInjections("/{id}/sub/{id}", inj)
	got := ApplyInjections(route, map[string]string{"id": "7"})
	if got.Path != "/7/sub/7" {
		t.Errorf("want '/7/sub/7', got %q", got.Path)
	}
}

func TestApplyInjections_Path_MissingVar_Skipped(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoPath, Key: "id", VarName: "missing"}}
	route := routeWithInjections("/items/{id}", inj)
	got := ApplyInjections(route, map[string]string{"other": "val"})
	if got.Path != "/items/{id}" {
		t.Errorf("missing var: path should be unchanged, got %q", got.Path)
	}
}

// -- Query injection ----------------------------------------------------------

func TestApplyInjections_Query_AddsParam(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoQuery, Key: "page", VarName: "p"}}
	route := routeWithInjections("/list", inj)
	got := ApplyInjections(route, map[string]string{"p": "3"})
	if got.QueryParams["page"] != "3" {
		t.Errorf("want 'page'='3', got %v", got.QueryParams["page"])
	}
}

func TestApplyInjections_Query_PreservesExistingParams(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoQuery, Key: "token", VarName: "tok"}}
	route := RouteDefinition{
		Path:        "/search",
		Injections:  inj,
		QueryParams: map[string]any{"limit": "10"},
	}
	got := ApplyInjections(route, map[string]string{"tok": "abc"})
	if got.QueryParams["limit"] != "10" {
		t.Errorf("existing query param should be preserved, got %v", got.QueryParams["limit"])
	}
	if got.QueryParams["token"] != "abc" {
		t.Errorf("want 'token'='abc', got %v", got.QueryParams["token"])
	}
}

func TestApplyInjections_Query_DoesNotMutateOriginal(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoQuery, Key: "new", VarName: "n"}}
	original := map[string]any{"existing": "yes"}
	route := RouteDefinition{Path: "/path", Injections: inj, QueryParams: original}
	ApplyInjections(route, map[string]string{"n": "x"})
	if _, exists := original["new"]; exists {
		t.Error("ApplyInjections must not mutate the original QueryParams map")
	}
}

// -- Header injection ---------------------------------------------------------

func TestApplyInjections_Header_AddsHeader(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoHeader, Key: "X-User", VarName: "user"}}
	route := routeWithInjections("/api", inj)
	got := ApplyInjections(route, map[string]string{"user": "alice"})
	if got.Headers["X-User"] != "alice" {
		t.Errorf("want 'X-User'='alice', got %v", got.Headers["X-User"])
	}
}

func TestApplyInjections_Header_PreservesExistingHeaders(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoHeader, Key: "X-New", VarName: "n"}}
	route := RouteDefinition{
		Path:       "/api",
		Injections: inj,
		Headers:    map[string]any{"Content-Type": "application/json"},
	}
	got := ApplyInjections(route, map[string]string{"n": "val"})
	if got.Headers["Content-Type"] != "application/json" {
		t.Error("existing header should be preserved")
	}
}

func TestApplyInjections_Header_DoesNotMutateOriginal(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoHeader, Key: "X-Inject", VarName: "x"}}
	original := map[string]any{"Existing": "yes"}
	route := RouteDefinition{Path: "/p", Injections: inj, Headers: original}
	ApplyInjections(route, map[string]string{"x": "v"})
	if _, exists := original["X-Inject"]; exists {
		t.Error("ApplyInjections must not mutate the original Headers map")
	}
}

// -- Body injection -----------------------------------------------------------

func TestApplyInjections_Body_AddsField(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoBody, Key: "email", VarName: "e"}}
	route := routeWithInjections("/create", inj)
	got := ApplyInjections(route, map[string]string{"e": "user@example.com"})
	if got.BodyPayload["email"] != "user@example.com" {
		t.Errorf("want 'email'='user@example.com', got %v", got.BodyPayload["email"])
	}
}

func TestApplyInjections_Body_PreservesExistingFields(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoBody, Key: "role", VarName: "r"}}
	route := RouteDefinition{
		Path:        "/create",
		Injections:  inj,
		BodyPayload: map[string]any{"name": "Alice"},
	}
	got := ApplyInjections(route, map[string]string{"r": "admin"})
	if got.BodyPayload["name"] != "Alice" {
		t.Error("existing body field should be preserved")
	}
	if got.BodyPayload["role"] != "admin" {
		t.Errorf("want 'role'='admin', got %v", got.BodyPayload["role"])
	}
}

func TestApplyInjections_Body_DoesNotMutateOriginal(t *testing.T) {
	t.Parallel()
	inj := []Injection{{Into: InjectionIntoBody, Key: "injected", VarName: "i"}}
	original := map[string]any{"base": "keep"}
	route := RouteDefinition{Path: "/p", Injections: inj, BodyPayload: original}
	ApplyInjections(route, map[string]string{"i": "val"})
	if _, exists := original["injected"]; exists {
		t.Error("ApplyInjections must not mutate the original BodyPayload map")
	}
}

// -- Multiple injections in one call -----------------------------------------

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

	if got.Path != "/users/123" {
		t.Errorf("path: want '/users/123', got %q", got.Path)
	}
	if got.QueryParams["q"] != "123" {
		t.Errorf("query: want '123', got %v", got.QueryParams["q"])
	}
	if got.Headers["X-ID"] != "123" {
		t.Errorf("header: want '123', got %v", got.Headers["X-ID"])
	}
	if got.BodyPayload["user_id"] != "123" {
		t.Errorf("body: want '123', got %v", got.BodyPayload["user_id"])
	}
}

func TestApplyInjections_MultipleVars_EachApplied(t *testing.T) {
	t.Parallel()
	inj := []Injection{
		{Into: InjectionIntoPath, Key: "uid", VarName: "uid"},
		{Into: InjectionIntoPath, Key: "tid", VarName: "tid"},
	}
	route := routeWithInjections("/users/{uid}/tasks/{tid}", inj)
	got := ApplyInjections(route, map[string]string{"uid": "10", "tid": "20"})
	if got.Path != "/users/10/tasks/20" {
		t.Errorf("want '/users/10/tasks/20', got %q", got.Path)
	}
}
