package injector

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"
)

// ── AutoDetectType ────────────────────────────────────────────────────────────

func TestAutoDetectType_Int(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(7), AutoDetectType("7"))
}

func TestAutoDetectType_NegativeInt(t *testing.T) {
	t.Parallel()
	assert.Equal(t, int64(-3), AutoDetectType("-3"))
}

func TestAutoDetectType_Float(t *testing.T) {
	t.Parallel()
	got := AutoDetectType("2.71")
	f, ok := got.(float64)
	require.True(t, ok, "expected float64, got %T", got)
	assert.InDelta(t, 2.71, f, 1e-9)
}

func TestAutoDetectType_BoolTrue(t *testing.T) {
	t.Parallel()
	assert.Equal(t, true, AutoDetectType("true"))
}

func TestAutoDetectType_BoolFalse(t *testing.T) {
	t.Parallel()
	assert.Equal(t, false, AutoDetectType("false"))
}

func TestAutoDetectType_String(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "world", AutoDetectType("world"))
}

func TestAutoDetectType_ScientificNotation_ReturnedAsFloat(t *testing.T) {
	t.Parallel()
	got := AutoDetectType("1e5")
	_, ok := got.(float64)
	assert.True(t, ok, "expected float64 for '1e5'")
}

// ── IsAllDigits ───────────────────────────────────────────────────────────────

func TestIsAllDigits_Digits(t *testing.T) {
	t.Parallel()
	assert.True(t, IsAllDigits("1234"))
}

func TestIsAllDigits_Negative(t *testing.T) {
	t.Parallel()
	assert.True(t, IsAllDigits("-42"))
}

func TestIsAllDigits_Empty(t *testing.T) {
	t.Parallel()
	assert.False(t, IsAllDigits(""))
}

func TestIsAllDigits_Float(t *testing.T) {
	t.Parallel()
	assert.False(t, IsAllDigits("1.5"))
}

func TestIsAllDigits_Alpha(t *testing.T) {
	t.Parallel()
	assert.False(t, IsAllDigits("abc"))
}

func TestIsAllDigits_OnlyMinus(t *testing.T) {
	t.Parallel()
	assert.False(t, IsAllDigits("-"))
}

// ── JSONEncodeValue ───────────────────────────────────────────────────────────

func TestJSONEncodeValue_Integer(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "10", JSONEncodeValue("10"))
}

func TestJSONEncodeValue_Negative(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "-5", JSONEncodeValue("-5"))
}

func TestJSONEncodeValue_True(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "true", JSONEncodeValue("true"))
}

func TestJSONEncodeValue_False(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "false", JSONEncodeValue("false"))
}

func TestJSONEncodeValue_Null(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "null", JSONEncodeValue("null"))
}

func TestJSONEncodeValue_String(t *testing.T) {
	t.Parallel()
	assert.Equal(t, `"hello"`, JSONEncodeValue("hello"))
}

func TestJSONEncodeValue_StringWithSpecialChars(t *testing.T) {
	t.Parallel()
	got := JSONEncodeValue(`say "hi"`)
	assert.True(t, strings.HasPrefix(got, `"`), "should be JSON-quoted")
}

// ── ResolveParamValue ─────────────────────────────────────────────────────────

func TestResolveParamValue_PlainString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "hello", ResolveParamValue("hello", "k", NoRotateIdx))
}

func TestResolveParamValue_SingleValueMap(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only"}}
	assert.Equal(t, "only", ResolveParamValue(val, "k", NoRotateIdx))
}

func TestResolveParamValue_RandomStrategy_ReturnsValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"a", "b", "c"}, "strategy": "random"}
	got := ResolveParamValue(val, "k-rand", NoRotateIdx)
	assert.Contains(t, []string{"a", "b", "c"}, got)
}

func TestResolveParamValue_RoundRobin_InternalCounter(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"x", "y"}, "strategy": "round-robin"}
	key := "rr-internal-unique-injector-test"
	got0 := ResolveParamValue(val, key, NoRotateIdx)
	got1 := ResolveParamValue(val, key, NoRotateIdx)
	assert.NotEqual(t, got0, got1, "internal counter should advance")
}

func TestResolveParamValue_RoundRobin_ExternalIndex(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"p", "q", "r"}, "strategy": "round-robin"}
	assert.Equal(t, "p", ResolveParamValue(val, "ext-key", 0))
	assert.Equal(t, "q", ResolveParamValue(val, "ext-key", 1))
	assert.Equal(t, "r", ResolveParamValue(val, "ext-key", 2))
	assert.Equal(t, "p", ResolveParamValue(val, "ext-key", 3)) // wraps
}

func TestResolveParamValue_EmptyValues(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	assert.Equal(t, "", ResolveParamValue(val, "k", NoRotateIdx))
}

func TestResolveParamValue_NoValuesKey(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "field"}
	got := ResolveParamValue(val, "k", NoRotateIdx)
	assert.NotEmpty(t, got)
}

// ── ResolveHeaderValue ────────────────────────────────────────────────────────

func TestResolveHeaderValue_PlainString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Bearer tok", ResolveHeaderValue("Bearer tok", "h", NoRotateIdx))
}

func TestResolveHeaderValue_SingleValue(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"only-hdr"}}
	assert.Equal(t, "only-hdr", ResolveHeaderValue(val, "h", NoRotateIdx))
}

func TestResolveHeaderValue_EmptyValues(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{}}
	assert.Equal(t, "", ResolveHeaderValue(val, "h", NoRotateIdx))
}

func TestResolveHeaderValue_RoundRobin_ExternalIndex(t *testing.T) {
	t.Parallel()
	val := map[string]any{"values": []any{"t1", "t2"}, "strategy": "round-robin"}
	assert.Equal(t, "t1", ResolveHeaderValue(val, "h", 0))
	assert.Equal(t, "t2", ResolveHeaderValue(val, "h", 1))
}

// ── BuildRouteURL ─────────────────────────────────────────────────────────────

func TestBuildRouteURL_SimplePath(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/items"}
	got, err := BuildRouteURL("http://example.com", route, NoRotateIdx)
	require.NoError(t, err)
	assert.Equal(t, "http://example.com/items", got)
}

func TestBuildRouteURL_PathParam(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:     "GET",
		Path:       "/pet/{id}",
		PathParams: map[string]any{"{id}": "42"},
	}
	got, err := BuildRouteURL("http://api.test", route, NoRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "/pet/42")
}

func TestBuildRouteURL_QueryParam(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:      "GET",
		Path:        "/search",
		QueryParams: map[string]any{"q": "hello"},
	}
	got, err := BuildRouteURL("http://api.test", route, NoRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "q=hello")
}

func TestBuildRouteURL_InvalidBase_ReturnsError(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/"}
	_, err := BuildRouteURL("://bad-url", route, NoRotateIdx)
	assert.Error(t, err)
}

func TestBuildRouteURL_TrailingSlashStripped(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/v1"}
	got, err := BuildRouteURL("http://api.test/", route, NoRotateIdx)
	require.NoError(t, err)
	assert.NotContains(t, got, "//v1")
}

// ── RouteKey / RouteKeyWithRole ───────────────────────────────────────────────

func TestRouteKey_Format(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/users"}
	assert.Equal(t, "GET /users", RouteKey(route))
}

func TestRouteKeyWithRole_EmptyRole(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "POST", Path: "/login"}
	assert.Equal(t, "POST /login", RouteKeyWithRole(route, ""))
}

func TestRouteKeyWithRole_WithRole(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "GET", Path: "/health"}
	assert.Equal(t, "GET /health [pre]", RouteKeyWithRole(route, "pre"))
}

// ── BuildRequestBody ──────────────────────────────────────────────────────────

func TestBuildRequestBody_Empty_ReturnsNil(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Nil(t, b)
	assert.Empty(t, ct)
}

func TestBuildRequestBody_Payload_ReturnsJSON(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{"key": "value"}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"key"`)
	assert.Empty(t, ct, "bare JSON object carries no explicit content-type")
}

func TestBuildRequestBody_TextEnvelope_UnwrapsTextBody(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "text",
		"text_body":    "hello world",
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Equal(t, "hello world", string(b))
	assert.Equal(t, "text/plain; charset=utf-8", ct)
}

func TestBuildRequestBody_RawEnvelope_UnwrapsVerbatim(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "raw",
		"text_body":    `<xml>hi</xml>`,
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Equal(t, `<xml>hi</xml>`, string(b))
	assert.Empty(t, ct, "raw bodies leave the content-type to the caller/header")
}

func TestBuildRequestBody_URLEncodedEnvelope_EncodesFields(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "urlencoded",
		"fields":       map[string]any{"a": "1", "b": "two words"},
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Equal(t, "application/x-www-form-urlencoded", ct)
	assert.Equal(t, "a=1&b=two+words", string(b))
}

func TestBuildRequestBody_FormDataEnvelope_WritesMultipart(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "form-data",
		"fields":       map[string]any{"name": "alice"},
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Contains(t, ct, "multipart/form-data; boundary=")
	assert.Contains(t, string(b), `name="name"`)
	assert.Contains(t, string(b), "alice")
}

func TestBuildRequestBody_ContentTypeKeyWithoutCompanion_TreatedAsJSON(t *testing.T) {
	t.Parallel()
	// A genuine JSON body that happens to carry a content_type field but no
	// text_body/fields companion must NOT be mistaken for an envelope.
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "text",
		"id":           42,
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Empty(t, ct)
	assert.Contains(t, string(b), `"content_type"`)
	assert.Contains(t, string(b), `"id"`)
}

// ── ApplyBodyParams ───────────────────────────────────────────────────────────

func TestApplyBodyParams_NoParams_Unchanged(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyTemplate: `{"x":1}`}
	out := ApplyBodyParams(route, 0)
	assert.Nil(t, out.BodyPayload) // no params, no change
}

func TestApplyBodyParams_Substitutes_RoundRobin(t *testing.T) {
	t.Parallel()
	// Placeholder is NOT quoted in the template: JSONEncodeValue adds the quotes.
	route := domexec.RouteDefinition{
		BodyTemplate: `{"user":$name}`,
		BodyParams:   []domexec.BodyParam{{Name: "name", Values: []string{"alice", "bob"}}},
	}
	out0 := ApplyBodyParams(route, 0)
	out1 := ApplyBodyParams(route, 1)
	assert.Equal(t, "alice", out0.BodyPayload["user"])
	assert.Equal(t, "bob", out1.BodyPayload["user"])
}

func TestApplyBodyParams_EmptyParamValues_Skipped(t *testing.T) {
	t.Parallel()
	// Empty Values slice → placeholder not substituted → JSON decode fails → BodyPayload nil.
	route := domexec.RouteDefinition{
		BodyTemplate: `{"x":$val}`,
		BodyParams:   []domexec.BodyParam{{Name: "val", Values: []string{}}},
	}
	out := ApplyBodyParams(route, 0)
	assert.Nil(t, out.BodyPayload)
}

// ── ExtractMessageText ────────────────────────────────────────────────────────

func TestExtractMessageText_Nil(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "", ExtractMessageText(nil, "k", NoRotateIdx))
}

func TestExtractMessageText_MapWithTextBody(t *testing.T) {
	t.Parallel()
	payload := map[string]any{"text_body": "hello ws"}
	assert.Equal(t, "hello ws", ExtractMessageText(payload, "k", NoRotateIdx))
}

func TestExtractMessageText_MapWithoutTextBody(t *testing.T) {
	t.Parallel()
	payload := map[string]any{"other": "field"}
	got := ExtractMessageText(payload, "k", NoRotateIdx)
	assert.NotEmpty(t, got)
}

func TestExtractMessageText_PlainString(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "raw", ExtractMessageText("raw", "k", NoRotateIdx))
}

func TestExtractMessageText_ParameterisedTextBody_ExternalIndex(t *testing.T) {
	t.Parallel()
	payload := map[string]any{
		"text_body": map[string]any{"values": []any{"alpha", "beta"}, "strategy": "round-robin"},
	}
	assert.Equal(t, "alpha", ExtractMessageText(payload, "k", 0))
	assert.Equal(t, "beta", ExtractMessageText(payload, "k", 1))
}

// ── ResolvePreHookPathParams ─────────────────────────────────────────────────

func TestResolvePreHookPathParams_NoPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/users/{id}", PathParams: map[string]any{
			"{id}": map[string]any{"values": []any{"1", "2"}, "strategy": "round-robin"},
		}},
	}
	result := ResolvePreHookPathParams(routes, nil)
	assert.Equal(t, routes, result)
}

func TestResolvePreHookPathParams_EmptyPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/users/{id}", PathParams: map[string]any{
			"{id}": map[string]any{"values": []any{"1", "2"}, "strategy": "round-robin"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{})
	assert.Equal(t, routes, result)
}

func TestResolvePreHookPathParams_FromPreHook_StringToValues(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "POST", Path: "/chats/{chat_id}/messages", PathParams: map[string]any{
			"{chat_id}": map[string]any{
				"from":     "pre_hook",
				"var_name": "chat_ids",
				"strategy": "round-robin",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"chat_ids": "single-id",
	}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 1)
	resolvedParam, ok := result[0].PathParams["{chat_id}"].(map[string]any)
	require.True(t, ok, "expected map[string]any at path param")
	values, ok := resolvedParam["values"].([]string)
	require.True(t, ok, "expected []string values")
	assert.Equal(t, []string{"single-id"}, values)
	assert.Equal(t, "round-robin", resolvedParam["strategy"])
}

func TestResolvePreHookPathParams_FromPreHook_ArrayOfStrings(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "POST", Path: "/chats/{chat_id}/messages", PathParams: map[string]any{
			"{chat_id}": map[string]any{
				"from":     "pre_hook",
				"var_name": "chat_ids",
				"strategy": "round-robin",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"chat_ids": []interface{}{"uuid-1", "uuid-2", "uuid-3"},
	}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 1)
	resolvedParam, ok := result[0].PathParams["{chat_id}"].(map[string]any)
	require.True(t, ok)
	values, ok := resolvedParam["values"].([]string)
	require.True(t, ok)
	assert.Equal(t, []string{"uuid-1", "uuid-2", "uuid-3"}, values)
	assert.Equal(t, "round-robin", resolvedParam["strategy"])
}

func TestResolvePreHookPathParams_FromPreHook_ArrayOfFloats(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/items/{item_id}", PathParams: map[string]any{
			"{item_id}": map[string]any{
				"from":     "pre_hook",
				"var_name": "item_ids",
				"strategy": "random",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"item_ids": []interface{}{float64(1), float64(2), float64(3)},
	}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 1)
	resolvedParam, ok := result[0].PathParams["{item_id}"].(map[string]any)
	require.True(t, ok)
	values, ok := resolvedParam["values"].([]string)
	require.True(t, ok)
	assert.Equal(t, []string{"1", "2", "3"}, values)
	assert.Equal(t, "random", resolvedParam["strategy"])
}

func TestResolvePreHookPathParams_FromPreHook_VarNotFound_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{
		"from":     "pre_hook",
		"var_name": "missing_var",
		"strategy": "round-robin",
	}
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/items/{id}", PathParams: map[string]any{
			"{id}": original,
		}},
	}
	preHookVars := domexec.PreHookResult{"other_var": "value"}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 1)
	// Should keep the original since var_name was not found.
	assert.Equal(t, original, result[0].PathParams["{id}"])
}

func TestResolvePreHookPathParams_FromPreHook_NoVarName_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{
		"from":     "pre_hook",
		"strategy": "round-robin",
	}
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/items/{id}", PathParams: map[string]any{
			"{id}": original,
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Equal(t, original, result[0].PathParams["{id}"])
}

func TestResolvePreHookPathParams_Mixed_ScalarAndPreHook(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/{org}/{chat_id}", PathParams: map[string]any{
			"{org}":     "my-org",
			"{chat_id}": map[string]any{"from": "pre_hook", "var_name": "ids", "strategy": "round-robin"},
		}},
	}
	preHookVars := domexec.PreHookResult{"ids": []interface{}{"a", "b"}}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 1)
	// Scalar param unchanged.
	assert.Equal(t, "my-org", result[0].PathParams["{org}"])
	// Pre-hook param resolved.
	resolved, ok := result[0].PathParams["{chat_id}"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []string{"a", "b"}, resolved["values"])
}

func TestResolvePreHookPathParams_DefaultStrategyRoundRobin(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/items/{id}", PathParams: map[string]any{
			"{id}": map[string]any{
				"from":     "pre_hook",
				"var_name": "ids",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{"ids": []interface{}{"x", "y"}}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 1)
	resolved, ok := result[0].PathParams["{id}"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "round-robin", resolved["strategy"])
}

func TestResolvePreHookPathParams_MultipleRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/chats/{chat_id}", PathParams: map[string]any{
			"{chat_id}": map[string]any{"from": "pre_hook", "var_name": "ids", "strategy": "round-robin"},
		}},
		{Method: "POST", Path: "/users/{user_id}", PathParams: map[string]any{
			"{user_id}": map[string]any{"from": "pre_hook", "var_name": "uids", "strategy": "random"},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"ids":  []interface{}{"c1", "c2"},
		"uids": []interface{}{"u1", "u2", "u3"},
	}
	result := ResolvePreHookPathParams(routes, preHookVars)

	require.Len(t, result, 2)
	r1, _ := result[0].PathParams["{chat_id}"].(map[string]any)
	assert.Equal(t, []string{"c1", "c2"}, r1["values"])
	assert.Equal(t, "round-robin", r1["strategy"])

	r2, _ := result[1].PathParams["{user_id}"].(map[string]any)
	assert.Equal(t, []string{"u1", "u2", "u3"}, r2["values"])
	assert.Equal(t, "random", r2["strategy"])
}

func TestResolvePreHookPathParams_NonMapParam_KeptAsIs(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/fixed", PathParams: map[string]any{
			"{fixed}": "static-value",
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Equal(t, "static-value", result[0].PathParams["{fixed}"])
}

func TestResolvePreHookPathParams_RouteWithNoPathParams(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/no-params"},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Nil(t, result[0].PathParams)
}

func TestResolvePreHookPathParams_NotFromPreHook_KeptAsIs(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/item/{id}", PathParams: map[string]any{
			"{id}": map[string]any{"from": "dataset", "var_name": "uid"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{"uid": "val1"})
	require.Len(t, result, 1)
	param := result[0].PathParams["{id}"].(map[string]any)
	assert.Equal(t, "dataset", param["from"])
}

func TestResolvePreHookPathParams_NoVarName_KeptAsIs(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/x/{p}", PathParams: map[string]any{
			"{p}": map[string]any{"from": "pre_hook"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{"p": "v"})
	require.Len(t, result, 1)
	param := result[0].PathParams["{p}"].(map[string]any)
	_, hasVarName := param["var_name"]
	assert.False(t, hasVarName, "param without var_name should be kept as-is")
}

func TestResolvePreHookPathParams_VarNotInPreHook_KeptAsIs(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/x/{p}", PathParams: map[string]any{
			"{p}": map[string]any{"from": "pre_hook", "var_name": "missing"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{"other": "v"})
	require.Len(t, result, 1)
	param := result[0].PathParams["{p}"].(map[string]any)
	assert.Equal(t, "pre_hook", param["from"])
}

func TestResolvePreHookPathParams_PreHookValueStringSlice(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/chats/{id}", PathParams: map[string]any{
			"{id}": map[string]any{"from": "pre_hook", "var_name": "ids"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{
		"ids": []string{"a", "b"},
	})
	require.Len(t, result, 1)
	param := result[0].PathParams["{id}"].(map[string]any)
	assert.Equal(t, []string{"a", "b"}, param["values"])
}

func TestResolvePreHookPathParams_PreHookValueDefaultType(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/x/{p}", PathParams: map[string]any{
			"{p}": map[string]any{"from": "pre_hook", "var_name": "val"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{
		"val": float64(42),
	})
	require.Len(t, result, 1)
	param := result[0].PathParams["{p}"].(map[string]any)
	assert.Equal(t, "round-robin", param["strategy"])
}

func TestResolvePreHookPathParams_NoStrategy_DefaultsToRoundRobin(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/x/{p}", PathParams: map[string]any{
			"{p}": map[string]any{"from": "pre_hook", "var_name": "val"},
		}},
	}
	result := ResolvePreHookPathParams(routes, domexec.PreHookResult{
		"val": "single",
	})
	require.Len(t, result, 1)
	param := result[0].PathParams["{p}"].(map[string]any)
	assert.Equal(t, "round-robin", param["strategy"])
}

// ── ResolvePreHookBodyPayload ────────────────────────────────────────────────

func TestResolvePreHookBodyPayload_NoPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "ids"},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, nil)
	assert.Equal(t, routes, result)
}

func TestResolvePreHookBodyPayload_EmptyPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "ids"},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{})
	assert.Equal(t, routes, result)
}

func TestResolvePreHookBodyPayload_WS_TextBody_FromPreHook_StringToValues(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{
				"from":     "pre_hook",
				"var_name": "chat_ids",
				"strategy": "round-robin",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"chat_ids": "single-id",
	}
	result := ResolvePreHookBodyPayload(routes, preHookVars)

	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	values, ok := resolved["values"].([]string)
	require.True(t, ok, "expected []string values")
	assert.Equal(t, []string{"single-id"}, values)
	assert.Equal(t, "round-robin", resolved["strategy"])
}

func TestResolvePreHookBodyPayload_WS_TextBody_FromPreHook_ArrayOfStrings(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{
				"from":     "pre_hook",
				"var_name": "chat_ids",
				"strategy": "round-robin",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"chat_ids": []interface{}{"uuid-1", "uuid-2", "uuid-3"},
	}
	result := ResolvePreHookBodyPayload(routes, preHookVars)

	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	values, ok := resolved["values"].([]string)
	require.True(t, ok)
	assert.Equal(t, []string{"uuid-1", "uuid-2", "uuid-3"}, values)
	assert.Equal(t, "round-robin", resolved["strategy"])
}

func TestResolvePreHookBodyPayload_WS_TextBody_FromPreHook_DefaultStrategy(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{
				"from":     "pre_hook",
				"var_name": "ids",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"ids": []interface{}{"a", "b"},
	}
	result := ResolvePreHookBodyPayload(routes, preHookVars)

	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, "round-robin", resolved["strategy"])
}

func TestResolvePreHookBodyPayload_WS_TextBody_FromPreHook_VarNotFound_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{
		"from":     "pre_hook",
		"var_name": "missing_var",
		"strategy": "round-robin",
	}
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": original,
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{"other": "v"})
	require.Len(t, result, 1)
	assert.Equal(t, original, result[0].BodyPayload["text_body"])
}

func TestResolvePreHookBodyPayload_WS_TextBody_FromPreHook_NoVarName_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{"from": "pre_hook", "strategy": "round-robin"}
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": original,
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Equal(t, original, result[0].BodyPayload["text_body"])
}

func TestResolvePreHookBodyPayload_WS_TextBody_PlainString_Unchanged(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": "hello world",
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{"ids": "v"})
	require.Len(t, result, 1)
	assert.Equal(t, "hello world", result[0].BodyPayload["text_body"])
}

func TestResolvePreHookBodyPayload_WS_TextBody_NonPreHookMap_Recurses(t *testing.T) {
	t.Parallel()
	// A text_body with a nested map that does NOT use from: pre_hook should be
	// recursed into (the map itself is kept but inner entries are checked).
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{
				"nested": map[string]any{
					"from":     "pre_hook",
					"var_name": "ids",
				},
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"ids": []interface{}{"nested-val"},
	}
	result := ResolvePreHookBodyPayload(routes, preHookVars)

	require.Len(t, result, 1)
	textBody := result[0].BodyPayload["text_body"].(map[string]any)
	nested := textBody["nested"].(map[string]any)
	values, ok := nested["values"].([]string)
	require.True(t, ok, "nested pre_hook should be resolved")
	assert.Equal(t, []string{"nested-val"}, values)
}

func TestResolvePreHookBodyPayload_HTTP_BodyField_FromPreHook(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "POST", Path: "/messages", BodyPayload: map[string]any{
			"chat_id": map[string]any{
				"from":     "pre_hook",
				"var_name": "chat_ids",
				"strategy": "random",
			},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"chat_ids": []interface{}{"c1", "c2"},
	}
	result := ResolvePreHookBodyPayload(routes, preHookVars)

	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["chat_id"].(map[string]any)
	values, ok := resolved["values"].([]string)
	require.True(t, ok)
	assert.Equal(t, []string{"c1", "c2"}, values)
	assert.Equal(t, "random", resolved["strategy"])
}

func TestResolvePreHookBodyPayload_RouteWithNoBodyPayload(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/no-body"},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Nil(t, result[0].BodyPayload)
}

func TestResolvePreHookBodyPayload_MultipleRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws1", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "a", "strategy": "round-robin"},
		}},
		{Method: "WS", Path: "/ws2", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "b", "strategy": "random"},
		}},
	}
	preHookVars := domexec.PreHookResult{
		"a": []interface{}{"a1", "a2"},
		"b": []interface{}{"b1", "b2", "b3"},
	}
	result := ResolvePreHookBodyPayload(routes, preHookVars)

	require.Len(t, result, 2)
	r1 := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, []string{"a1", "a2"}, r1["values"])
	assert.Equal(t, "round-robin", r1["strategy"])

	r2 := result[1].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, []string{"b1", "b2", "b3"}, r2["values"])
	assert.Equal(t, "random", r2["strategy"])
}

func TestResolvePreHookBodyPayload_PreHookValueStringSlice(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "ids"},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{
		"ids": []string{"a", "b"},
	})
	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, []string{"a", "b"}, resolved["values"])
}

func TestResolvePreHookBodyPayload_PreHookValueFloatSlice(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "nums"},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{
		"nums": []interface{}{float64(1), float64(2)},
	})
	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, []string{"1", "2"}, resolved["values"])
}

func TestResolvePreHookBodyPayload_PreHookValueEmptySlice_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{"from": "pre_hook", "var_name": "empty"}
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": original,
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{
		"empty": []interface{}{},
	})
	require.Len(t, result, 1)
	assert.Equal(t, original, result[0].BodyPayload["text_body"])
}

func TestResolvePreHookBodyPayload_NotFromPreHook_KeptAsIs(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "dataset", "var_name": "uid"},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{"uid": "val1"})
	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, "dataset", resolved["from"])
}

func TestResolvePreHookBodyPayload_NoStrategy_DefaultsToRoundRobin(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{"from": "pre_hook", "var_name": "val"},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{
		"val": "single",
	})
	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Equal(t, "round-robin", resolved["strategy"])
}

// ── preHookValueToSlice ─────────────────────────────────────────────────────

func TestPreHookValueToSlice_String(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"hello"}, preHookValueToSlice("hello"))
}

func TestPreHookValueToSlice_Float64(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"3.14"}, preHookValueToSlice(float64(3.14)))
}

func TestPreHookValueToSlice_Bool(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"true"}, preHookValueToSlice(true))
}

func TestPreHookValueToSlice_IntSlice(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"1", "2"}, preHookValueToSlice([]interface{}{1, 2}))
}

func TestPreHookValueToSlice_StringSlice(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{"a", "b"}, preHookValueToSlice([]string{"a", "b"}))
}

func TestPreHookValueToSlice_EmptyInterfaceSlice(t *testing.T) {
	t.Parallel()
	assert.Empty(t, preHookValueToSlice([]interface{}{}))
}

// ── InjectPreHookVars ───────────────────────────────────────────────────────

func TestInjectPreHookVars_NilPreHookVars_NoOp(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"existing": "val"}
	InjectPreHookVars(vars, nil, NewPreHookCounters())
	assert.Equal(t, "val", vars["existing"])
	assert.Len(t, vars, 1)
}

func TestInjectPreHookVars_EmptyPreHookVars_NoOp(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"existing": "val"}
	InjectPreHookVars(vars, domexec.PreHookResult{}, NewPreHookCounters())
	assert.Equal(t, "val", vars["existing"])
	assert.Len(t, vars, 1)
}

func TestInjectPreHookVars_ScalarString_InjectsWhenMissing(t *testing.T) {
	t.Parallel()
	vars := map[string]string{}
	InjectPreHookVars(vars, domexec.PreHookResult{"token": "abc123"}, NewPreHookCounters())
	assert.Equal(t, "abc123", vars["token"])
}

func TestInjectPreHookVars_ScalarString_DoesNotOverwrite(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"token": "extracted-val"}
	InjectPreHookVars(vars, domexec.PreHookResult{"token": "pre-hook-val"}, NewPreHookCounters())
	assert.Equal(t, "extracted-val", vars["token"],
		"extractors take priority over pre-hook vars")
}

func TestInjectPreHookVars_ScalarFloat64(t *testing.T) {
	t.Parallel()
	vars := map[string]string{}
	InjectPreHookVars(vars, domexec.PreHookResult{"count": float64(42)}, NewPreHookCounters())
	assert.Equal(t, "42", vars["count"])
}

func TestInjectPreHookVars_ScalarBool(t *testing.T) {
	t.Parallel()
	vars := map[string]string{}
	InjectPreHookVars(vars, domexec.PreHookResult{"enabled": true}, NewPreHookCounters())
	assert.Equal(t, "true", vars["enabled"])
}

func TestInjectPreHookVars_Array_RoundRobin(t *testing.T) {
	t.Parallel()
	// A run-scoped counter set makes selection deterministic: it always starts
	// at the first element regardless of any other run's state.
	counters := NewPreHookCounters()
	key := "ids"
	preHookVars := domexec.PreHookResult{
		key: []interface{}{"a", "b", "c"},
	}

	vars := map[string]string{}
	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "a", vars[key])

	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "b", vars[key])

	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "c", vars[key])

	// Wraps around
	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "a", vars[key])
}

func TestPreHookCounters_Next_NonPositiveN_ReturnsZero(t *testing.T) {
	t.Parallel()
	c := NewPreHookCounters()
	assert.Equal(t, 0, c.next("x", 0))
	assert.Equal(t, 0, c.next("x", -1))
}

func TestInjectPreHookVars_Array_NilCounters_StartsFresh(t *testing.T) {
	t.Parallel()
	// A nil counter set falls back to a throwaway set per call, so array
	// selection restarts at the first element every time.
	preHookVars := domexec.PreHookResult{"ids": []interface{}{"a", "b", "c"}}
	for i := 0; i < 3; i++ {
		vars := map[string]string{}
		InjectPreHookVars(vars, preHookVars, nil)
		assert.Equal(t, "a", vars["ids"])
	}
}

func TestInjectPreHookVars_Array_CounterIsolationBetweenRuns(t *testing.T) {
	t.Parallel()
	// Two independent counter sets (two runs) must not interfere: each starts
	// its round-robin at index 0. This is the guarantee that a process-global
	// counter keyed only by variable name failed to provide.
	preHookVars := domexec.PreHookResult{"ids": []interface{}{"a", "b", "c"}}
	runA := NewPreHookCounters()
	runB := NewPreHookCounters()

	varsA := map[string]string{}
	InjectPreHookVars(varsA, preHookVars, runA)
	InjectPreHookVars(varsA, preHookVars, runA) // advance run A to "b"
	assert.Equal(t, "b", varsA["ids"])

	// Run B is untouched by run A's advances.
	varsB := map[string]string{}
	InjectPreHookVars(varsB, preHookVars, runB)
	assert.Equal(t, "a", varsB["ids"], "run B must start fresh at index 0")
}

func TestInjectPreHookVars_Array_Empty_NoOp(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"other": "val"}
	InjectPreHookVars(vars, domexec.PreHookResult{"ids": []interface{}{}}, NewPreHookCounters())
	assert.Equal(t, "val", vars["other"])
	assert.NotContains(t, vars, "ids")
}

func TestInjectPreHookVars_Array_Overwrites(t *testing.T) {
	t.Parallel()
	// Array values always overwrite (unlike scalars) because they're meant
	// for round-robin cycling.
	key := "ids_ow_" + t.Name()
	vars := map[string]string{key: "old"}
	InjectPreHookVars(vars, domexec.PreHookResult{key: []interface{}{"new"}}, NewPreHookCounters())
	assert.Equal(t, "new", vars[key])
}

func TestInjectPreHookVars_Mixed_ScalarsAndArrays(t *testing.T) {
	t.Parallel()
	counters := NewPreHookCounters()
	chatKey := "chat_ids"
	preHookVars := domexec.PreHookResult{
		"token": "secret",
		chatKey: []interface{}{"c1", "c2"},
	}
	vars := map[string]string{}
	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "secret", vars["token"])
	assert.Equal(t, "c1", vars[chatKey])

	// Second injection: token stays (scalar, already exists), chatKey advances
	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "secret", vars["token"], "scalar should not be overwritten")
	assert.Equal(t, "c2", vars[chatKey], "array should advance")
}

func TestInjectPreHookVars_MultipleArrays(t *testing.T) {
	t.Parallel()
	counters := NewPreHookCounters()
	aKey := "a_ma"
	bKey := "b_ma"
	preHookVars := domexec.PreHookResult{
		aKey: []interface{}{"a1", "a2"},
		bKey: []interface{}{"b1", "b2", "b3"},
	}
	vars := map[string]string{}
	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "a1", vars[aKey])
	assert.Equal(t, "b1", vars[bKey])

	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "a2", vars[aKey])
	assert.Equal(t, "b2", vars[bKey])

	// a wraps, b continues
	InjectPreHookVars(vars, preHookVars, counters)
	assert.Equal(t, "a1", vars[aKey])
	assert.Equal(t, "b3", vars[bKey])
}

func TestInjectPreHookVars_DefaultType_Int(t *testing.T) {
	t.Parallel()
	// Non-string/non-float/non-bool/non-array types hit the default branch,
	// which uses fmt.Sprintf to convert the value.
	vars := map[string]string{}
	InjectPreHookVars(vars, domexec.PreHookResult{"count": int(7)}, NewPreHookCounters())
	assert.Equal(t, "7", vars["count"])
}

func TestInjectPreHookVars_DefaultType_DoesNotOverwrite(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"count": "existing"}
	InjectPreHookVars(vars, domexec.PreHookResult{"count": int(99)}, NewPreHookCounters())
	assert.Equal(t, "existing", vars["count"],
		"default-type values follow the same no-overwrite rule as scalars")
}

func TestResolvePreHookBodyPayload_EmptyMapValue_NonPreHook_KeptAsIs(t *testing.T) {
	t.Parallel()
	// An empty map value (not from: pre_hook) hits the else branch in
	// resolveBodyPayloadEntries: resolved[key] = val (unchanged).
	routes := []domexec.RouteDefinition{
		{Method: "WS", Path: "/ws", BodyPayload: map[string]any{
			"text_body": map[string]any{},
		}},
	}
	result := ResolvePreHookBodyPayload(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	resolved := result[0].BodyPayload["text_body"].(map[string]any)
	assert.Empty(t, resolved)
}

// ── ResolvePreHookHeaders ───────────────────────────────────────────────────

func TestResolvePreHookHeaders_NoPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{
			"Authorization": map[string]any{"from": "pre_hook", "var_name": "token"},
		}},
	}
	result := ResolvePreHookHeaders(routes, nil)
	assert.Equal(t, routes, result)
}

func TestResolvePreHookHeaders_EmptyPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{
			"Authorization": map[string]any{"from": "pre_hook", "var_name": "token"},
		}},
	}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{})
	assert.Equal(t, routes, result)
}

func TestResolvePreHookHeaders_FromPreHook_StringToValues(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{
			"Authorization": map[string]any{
				"from": "pre_hook", "var_name": "token", "strategy": "round-robin",
			},
		}},
	}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{"token": "abc"})
	require.Len(t, result, 1)
	h := result[0].Headers["Authorization"].(map[string]any)
	assert.Equal(t, []string{"abc"}, h["values"])
}

func TestResolvePreHookHeaders_FromPreHook_ArrayOfStrings(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{
			"X-API-Key": map[string]any{"from": "pre_hook", "var_name": "keys"},
		}},
	}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{
		"keys": []interface{}{"k1", "k2", "k3"},
	})
	require.Len(t, result, 1)
	h := result[0].Headers["X-API-Key"].(map[string]any)
	assert.Equal(t, []string{"k1", "k2", "k3"}, h["values"])
	assert.Equal(t, "round-robin", h["strategy"])
}

func TestResolvePreHookHeaders_VarNotFound_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{"from": "pre_hook", "var_name": "missing"}
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{"X": original}},
	}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{"other": "v"})
	require.Len(t, result, 1)
	assert.Equal(t, original, result[0].Headers["X"])
}

func TestResolvePreHookHeaders_PlainString_Unchanged(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{"X": "plain"}},
	}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{"ids": "v"})
	require.Len(t, result, 1)
	assert.Equal(t, "plain", result[0].Headers["X"])
}

func TestResolvePreHookHeaders_NoHeaders_NoOp(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{{Method: "GET", Path: "/api"}}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Nil(t, result[0].Headers)
}

func TestResolvePreHookHeaders_DefaultStrategy(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", Headers: map[string]any{
			"X": map[string]any{"from": "pre_hook", "var_name": "v"},
		}},
	}
	result := ResolvePreHookHeaders(routes, domexec.PreHookResult{"v": "val"})
	require.Len(t, result, 1)
	h := result[0].Headers["X"].(map[string]any)
	assert.Equal(t, "round-robin", h["strategy"])
}

// ── ResolvePreHookQueryParams ───────────────────────────────────────────────

func TestResolvePreHookQueryParams_FromPreHook_StringToValues(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/search", QueryParams: map[string]any{
			"q": map[string]any{"from": "pre_hook", "var_name": "query"},
		}},
	}
	result := ResolvePreHookQueryParams(routes, domexec.PreHookResult{"query": "hello"})
	require.Len(t, result, 1)
	q := result[0].QueryParams["q"].(map[string]any)
	assert.Equal(t, []string{"hello"}, q["values"])
	assert.Equal(t, "round-robin", q["strategy"])
}

func TestResolvePreHookQueryParams_FromPreHook_Array(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/items", QueryParams: map[string]any{
			"filter": map[string]any{"from": "pre_hook", "var_name": "filters", "strategy": "random"},
		}},
	}
	result := ResolvePreHookQueryParams(routes, domexec.PreHookResult{
		"filters": []interface{}{"active", "pending"},
	})
	require.Len(t, result, 1)
	f := result[0].QueryParams["filter"].(map[string]any)
	assert.Equal(t, []string{"active", "pending"}, f["values"])
	assert.Equal(t, "random", f["strategy"])
}

func TestResolvePreHookQueryParams_NoQueryParams_NoOp(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{{Method: "GET", Path: "/api"}}
	result := ResolvePreHookQueryParams(routes, domexec.PreHookResult{"x": "y"})
	require.Len(t, result, 1)
	assert.Nil(t, result[0].QueryParams)
}

func TestResolvePreHookQueryParams_PlainString_Unchanged(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", QueryParams: map[string]any{"page": "1"}},
	}
	result := ResolvePreHookQueryParams(routes, domexec.PreHookResult{"ids": "v"})
	require.Len(t, result, 1)
	assert.Equal(t, "1", result[0].QueryParams["page"])
}

func TestResolvePreHookQueryParams_VarNotFound_KeepsOriginal(t *testing.T) {
	t.Parallel()
	original := map[string]any{"from": "pre_hook", "var_name": "nope"}
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", QueryParams: map[string]any{"q": original}},
	}
	result := ResolvePreHookQueryParams(routes, domexec.PreHookResult{"other": "v"})
	require.Len(t, result, 1)
	assert.Equal(t, original, result[0].QueryParams["q"])
}

func TestResolvePreHookQueryParams_EmptyPreHookVars_ReturnsSameRoutes(t *testing.T) {
	t.Parallel()
	routes := []domexec.RouteDefinition{
		{Method: "GET", Path: "/api", QueryParams: map[string]any{
			"q": map[string]any{"from": "pre_hook", "var_name": "query"},
		}},
	}
	result := ResolvePreHookQueryParams(routes, domexec.PreHookResult{})
	assert.Equal(t, routes, result)
}

func TestResolveHeaderValue_MapWithoutValuesKey(t *testing.T) {
	t.Parallel()
	val := map[string]any{"other": "field"}
	result := ResolveHeaderValue(val, "h", NoRotateIdx)
	assert.NotEmpty(t, result)
}

func TestResolveHeaderValue_NonMapValue(t *testing.T) {
	t.Parallel()
	result := ResolveHeaderValue(42, "h", NoRotateIdx)
	assert.NotEmpty(t, result)
}

func TestPickFromList_UnknownStrategy_ReturnsFirst(t *testing.T) {
	t.Parallel()
	result := pickFromList([]string{"a", "b", "c"}, "unknown-strategy", "k", NoRotateIdx)
	assert.Equal(t, "a", result)
}

func TestPickFromList_SingleElement(t *testing.T) {
	t.Parallel()
	result := pickFromList([]string{"only"}, "round-robin", "k", NoRotateIdx)
	assert.Equal(t, "only", result)
}

func TestToStringSlice_StringSlice(t *testing.T) {
	t.Parallel()
	result := toStringSlice([]string{"x", "y"})
	assert.Equal(t, []string{"x", "y"}, result)
}

func TestToStringSlice_Nil_ReturnsNil(t *testing.T) {
	t.Parallel()
	result := toStringSlice(nil)
	assert.Nil(t, result)
}

func TestBuildRequestBody_BinaryEnvelope(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "binary",
		"text_body":    "\x00\x01\x02",
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Equal(t, "\x00\x01\x02", string(b))
	assert.Equal(t, "application/octet-stream", ct)
}

// TestBuildRequestBody_TextEnvelope_ResolvesPreHookValuesEnvelope is the
// regression guard for the HTTP body_payload half of
// docs/BUG_composite_prehookvars_clobber.md: once a "from":"pre_hook" field is
// resolved by ResolvePreHookBodyPayload into {"values":[...],"strategy":...},
// BuildRequestBody must pick a concrete value from it (as the WebSocket runner's
// ExtractMessageText does) instead of stringifying the raw envelope map.
func TestBuildRequestBody_TextEnvelope_ResolvesPreHookValuesEnvelope(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method: "POST",
		Path:   "/chat",
		BodyPayload: map[string]any{
			"content_type": "text",
			"text_body": map[string]any{
				"values":   []string{"chat-42"},
				"strategy": "round-robin",
			},
		},
	}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	assert.Equal(t, "chat-42", string(b))
	assert.Equal(t, "text/plain; charset=utf-8", ct)
}

func TestBuildRequestBody_TextEnvelope_NoTextBody(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "text",
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	// Falls back to JSON because renderBodyEnvelope returns !ok
	assert.Empty(t, ct)
	assert.Contains(t, string(b), `"content_type"`)
}

func TestBuildRequestBody_FormDataEnvelope_NoFields(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "form-data",
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	// Falls back to JSON because renderBodyEnvelope returns !ok
	assert.Empty(t, ct)
	assert.Contains(t, string(b), `"content_type"`)
}

func TestBuildRequestBody_URLEncodedEnvelope_NoFields(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{BodyPayload: map[string]any{
		"content_type": "urlencoded",
	}}
	b, ct, err := BuildRequestBody(route)
	require.NoError(t, err)
	// Falls back to JSON because renderBodyEnvelope returns !ok
	assert.Empty(t, ct)
	assert.Contains(t, string(b), `"content_type"`)
}

func TestBuildRouteURL_PathParamWithoutBraces(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Method:     "GET",
		Path:       "/pet/{id}",
		PathParams: map[string]any{"id": "42"}, // key without braces
	}
	got, err := BuildRouteURL("http://api.test", route, NoRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "/pet/42")
}

func TestBuildRouteURL_CustomScheme(t *testing.T) {
	t.Parallel()
	scheme := "https"
	route := domexec.RouteDefinition{
		Method: "GET",
		Path:   "/secure",
		Scheme: &scheme,
	}
	got, err := BuildRouteURL("http://api.test", route, NoRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "https://")
}

func TestBuildRouteURL_CustomScheme_EmptyString(t *testing.T) {
	t.Parallel()
	scheme := ""
	route := domexec.RouteDefinition{
		Method: "GET",
		Path:   "/secure",
		Scheme: &scheme,
	}
	got, err := BuildRouteURL("http://api.test", route, NoRotateIdx)
	require.NoError(t, err)
	assert.Contains(t, got, "http://")
}
