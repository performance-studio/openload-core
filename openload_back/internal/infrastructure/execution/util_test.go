package execution

import (
	"context"
	"testing"
	"time"

	domexec "openload-backend/internal/domain/execution"
)

// -- MaxInt -------------------------------------------------------------------

func TestMaxInt_LeftLarger(t *testing.T) {
	t.Parallel()
	if got := MaxInt(10, 3); got != 10 {
		t.Errorf("want 10, got %d", got)
	}
}

func TestMaxInt_RightLarger(t *testing.T) {
	t.Parallel()
	if got := MaxInt(3, 10); got != 10 {
		t.Errorf("want 10, got %d", got)
	}
}

func TestMaxInt_Equal(t *testing.T) {
	t.Parallel()
	if got := MaxInt(5, 5); got != 5 {
		t.Errorf("want 5, got %d", got)
	}
}

func TestMaxInt_Negatives(t *testing.T) {
	t.Parallel()
	if got := MaxInt(-1, -5); got != -1 {
		t.Errorf("want -1, got %d", got)
	}
}

func TestMaxInt_ZeroAndPositive(t *testing.T) {
	t.Parallel()
	if got := MaxInt(0, 7); got != 7 {
		t.Errorf("want 7, got %d", got)
	}
}

// -- ValidateResponse ---------------------------------------------------------

func TestValidateResponse_NoValidators_ReturnsTrue(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{}
	if !ValidateResponse(route, []byte("anything")) {
		t.Error("no validators: want true")
	}
}

func TestValidateResponse_Exact_Match(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeExact, Rule: "ok"}},
	}
	if !ValidateResponse(route, []byte("ok")) {
		t.Error("exact match: want true")
	}
}

func TestValidateResponse_Exact_Mismatch(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeExact, Rule: "ok"}},
	}
	if ValidateResponse(route, []byte("not ok")) {
		t.Error("exact mismatch: want false")
	}
}

func TestValidateResponse_Regex_Match(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeRegex, Rule: `"status":"success"`}},
	}
	if !ValidateResponse(route, []byte(`{"status":"success"}`)) {
		t.Error("regex match: want true")
	}
}

func TestValidateResponse_Regex_Mismatch(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeRegex, Rule: `"status":"success"`}},
	}
	if ValidateResponse(route, []byte(`{"status":"failure"}`)) {
		t.Error("regex mismatch: want false")
	}
}

func TestValidateResponse_Regex_InvalidPattern_ReturnsFalse(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeRegex, Rule: `(invalid`}},
	}
	if ValidateResponse(route, []byte("anything")) {
		t.Error("invalid regex: want false")
	}
}

func TestValidateResponse_JSONPath_Match(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeJSONPath, Rule: "$.status"}},
	}
	if !ValidateResponse(route, []byte(`{"status":"active"}`)) {
		t.Error("jsonpath match: want true")
	}
}

func TestValidateResponse_JSONPath_MissingKey_ReturnsFalse(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeJSONPath, Rule: "$.missing"}},
	}
	if ValidateResponse(route, []byte(`{"other":"val"}`)) {
		t.Error("jsonpath missing key: want false")
	}
}

func TestValidateResponse_JSONPath_NotJSON_ReturnsFalse(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeJSONPath, Rule: "$.status"}},
	}
	if ValidateResponse(route, []byte("not json")) {
		t.Error("jsonpath on non-json: want false")
	}
}

func TestValidateResponse_MultipleValidators_AllMustPass(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{
			{Type: domexec.ValidatorTypeExact, Rule: `{"ok":true}`},
			{Type: domexec.ValidatorTypeRegex, Rule: `"ok":true`},
		},
	}
	if !ValidateResponse(route, []byte(`{"ok":true}`)) {
		t.Error("all validators pass: want true")
	}
}

func TestValidateResponse_MultipleValidators_FirstFailsShortCircuits(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{
			{Type: domexec.ValidatorTypeExact, Rule: "wrong"},
			{Type: domexec.ValidatorTypeRegex, Rule: "anything"},
		},
	}
	if ValidateResponse(route, []byte("anything")) {
		t.Error("first validator fails: want false")
	}
}

// -- CalculateRequestTimeout --------------------------------------------------

func TestCalculateRequestTimeout_ExplicitRoute(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	got := CalculateRequestTimeout(ctx, 5000)
	if got != 5*time.Second {
		t.Errorf("want 5s, got %v", got)
	}
}

func TestCalculateRequestTimeout_ExplicitRoute_CappedAt30s(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	got := CalculateRequestTimeout(ctx, 60000) // 60 seconds
	if got != 30*time.Second {
		t.Errorf("explicit route >30s: want 30s, got %v", got)
	}
}

func TestCalculateRequestTimeout_NoDeadline_ReturnsMax(t *testing.T) {
	t.Parallel()
	ctx := context.Background() // no deadline
	got := CalculateRequestTimeout(ctx, 0)
	if got != 30*time.Second {
		t.Errorf("no deadline: want 30s, got %v", got)
	}
}

func TestCalculateRequestTimeout_DeadlineFar_UsesRemaining(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(20*time.Second))
	defer cancel()
	got := CalculateRequestTimeout(ctx, 0)
	// Should be ~18s (20s - 2s buffer), allow 2s tolerance
	if got < 15*time.Second || got > 20*time.Second {
		t.Errorf("far deadline: want ~18s, got %v", got)
	}
}

func TestCalculateRequestTimeout_DeadlineNear_ReturnsDefault(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(1*time.Second))
	defer cancel()
	got := CalculateRequestTimeout(ctx, 0)
	if got != 10*time.Second {
		t.Errorf("near deadline: want 10s default, got %v", got)
	}
}

// -- CalculateMaxRouteTimeoutSec ----------------------------------------------

func TestCalculateMaxRouteTimeoutSec_NoRoutes_Returns10(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{}
	if got := CalculateMaxRouteTimeoutSec(plan); got != 10 {
		t.Errorf("no routes: want 10, got %d", got)
	}
}

func TestCalculateMaxRouteTimeoutSec_ExplicitTimeout(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{{TimeoutMS: 5000}},
	}
	if got := CalculateMaxRouteTimeoutSec(plan); got != 5 {
		t.Errorf("5000ms: want 5, got %d", got)
	}
}

func TestCalculateMaxRouteTimeoutSec_RoundsUp(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{{TimeoutMS: 1500}},
	}
	if got := CalculateMaxRouteTimeoutSec(plan); got != 2 {
		t.Errorf("1500ms: want 2 (ceil), got %d", got)
	}
}

func TestCalculateMaxRouteTimeoutSec_PreferReadTimeoutForWS(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{{TimeoutMS: 2000, ReadTimeoutMS: 8000}},
	}
	if got := CalculateMaxRouteTimeoutSec(plan); got != 8 {
		t.Errorf("readTimeout 8000ms: want 8, got %d", got)
	}
}

func TestCalculateMaxRouteTimeoutSec_MaxAcrossRoutes(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{
			{TimeoutMS: 1000},
			{TimeoutMS: 9000},
			{TimeoutMS: 3000},
		},
	}
	if got := CalculateMaxRouteTimeoutSec(plan); got != 9 {
		t.Errorf("max across routes: want 9, got %d", got)
	}
}

func TestCalculateMaxRouteTimeoutSec_IncludesScenarioRoutes(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{{TimeoutMS: 1000}},
		Scenarios: []domexec.Scenario{
			{Routes: []domexec.RouteDefinition{{TimeoutMS: 15000}}},
		},
	}
	if got := CalculateMaxRouteTimeoutSec(plan); got != 15 {
		t.Errorf("scenario route 15000ms: want 15, got %d", got)
	}
}
