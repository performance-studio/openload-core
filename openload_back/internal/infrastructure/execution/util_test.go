package execution

import (
	"context"
	"testing"
	"time"

	domexec "openload-backend/internal/domain/execution"

	"github.com/stretchr/testify/assert"
)

func TestMaxInt_LeftLarger(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 10, MaxInt(10, 3))
}

func TestMaxInt_RightLarger(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 10, MaxInt(3, 10))
}

func TestMaxInt_Equal(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5, MaxInt(5, 5))
}

func TestMaxInt_Negatives(t *testing.T) {
	t.Parallel()
	assert.Equal(t, -1, MaxInt(-1, -5))
}

func TestMaxInt_ZeroAndPositive(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 7, MaxInt(0, 7))
}

func TestValidateResponse_NoValidators_ReturnsTrue(t *testing.T) {
	t.Parallel()
	assert.True(t, ValidateResponse(domexec.RouteDefinition{}, []byte("anything")))
}

func TestValidateResponse_Exact_Match(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeExact, Rule: "ok"}},
	}
	assert.True(t, ValidateResponse(route, []byte("ok")))
}

func TestValidateResponse_Exact_Mismatch(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeExact, Rule: "ok"}},
	}
	assert.False(t, ValidateResponse(route, []byte("not ok")))
}

func TestValidateResponse_Regex_Match(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeRegex, Rule: `"status":"success"`}},
	}
	assert.True(t, ValidateResponse(route, []byte(`{"status":"success"}`)))
}

func TestValidateResponse_Regex_Mismatch(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeRegex, Rule: `"status":"success"`}},
	}
	assert.False(t, ValidateResponse(route, []byte(`{"status":"failure"}`)))
}

func TestValidateResponse_Regex_InvalidPattern_ReturnsFalse(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeRegex, Rule: `(invalid`}},
	}
	assert.False(t, ValidateResponse(route, []byte("anything")))
}

func TestValidateResponse_JSONPath_Match(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeJSONPath, Rule: "$.status"}},
	}
	assert.True(t, ValidateResponse(route, []byte(`{"status":"active"}`)))
}

func TestValidateResponse_JSONPath_MissingKey_ReturnsFalse(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeJSONPath, Rule: "$.missing"}},
	}
	assert.False(t, ValidateResponse(route, []byte(`{"other":"val"}`)))
}

func TestValidateResponse_JSONPath_NotJSON_ReturnsFalse(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{{Type: domexec.ValidatorTypeJSONPath, Rule: "$.status"}},
	}
	assert.False(t, ValidateResponse(route, []byte("not json")))
}

func TestValidateResponse_MultipleValidators_AllMustPass(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{
			{Type: domexec.ValidatorTypeExact, Rule: `{"ok":true}`},
			{Type: domexec.ValidatorTypeRegex, Rule: `"ok":true`},
		},
	}
	assert.True(t, ValidateResponse(route, []byte(`{"ok":true}`)))
}

func TestValidateResponse_MultipleValidators_FirstFailsShortCircuits(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{
		Validators: []domexec.Validator{
			{Type: domexec.ValidatorTypeExact, Rule: "wrong"},
			{Type: domexec.ValidatorTypeRegex, Rule: "anything"},
		},
	}
	assert.False(t, ValidateResponse(route, []byte("anything")))
}

func TestCalculateRequestTimeout_ExplicitRoute(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5*time.Second, CalculateRequestTimeout(context.Background(), 5000))
}

func TestCalculateRequestTimeout_ExplicitRoute_CappedAt30s(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 30*time.Second, CalculateRequestTimeout(context.Background(), 60000))
}

func TestCalculateRequestTimeout_NoDeadline_ReturnsMax(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 30*time.Second, CalculateRequestTimeout(context.Background(), 0))
}

func TestCalculateRequestTimeout_DeadlineFar_UsesRemaining(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(20*time.Second))
	defer cancel()
	got := CalculateRequestTimeout(ctx, 0)
	assert.GreaterOrEqual(t, got, 15*time.Second, "far deadline: want ~18s")
	assert.LessOrEqual(t, got, 20*time.Second, "far deadline: want ~18s")
}

func TestCalculateRequestTimeout_DeadlineNear_ReturnsDefault(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(1*time.Second))
	defer cancel()
	assert.Equal(t, 10*time.Second, CalculateRequestTimeout(ctx, 0))
}

func TestCalculateMaxRouteTimeoutSec_NoRoutes_Returns10(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 10, CalculateMaxRouteTimeoutSec(domexec.Plan{}))
}

func TestCalculateMaxRouteTimeoutSec_ExplicitTimeout(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{Routes: []domexec.RouteDefinition{{TimeoutMS: 5000}}}
	assert.Equal(t, 5, CalculateMaxRouteTimeoutSec(plan))
}

func TestCalculateMaxRouteTimeoutSec_RoundsUp(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{Routes: []domexec.RouteDefinition{{TimeoutMS: 1500}}}
	assert.Equal(t, 2, CalculateMaxRouteTimeoutSec(plan))
}

func TestCalculateMaxRouteTimeoutSec_PreferReadTimeoutForWS(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{Routes: []domexec.RouteDefinition{{TimeoutMS: 2000, ReadTimeoutMS: 8000}}}
	assert.Equal(t, 8, CalculateMaxRouteTimeoutSec(plan))
}

func TestCalculateMaxRouteTimeoutSec_MaxAcrossRoutes(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{
			{TimeoutMS: 1000}, {TimeoutMS: 9000}, {TimeoutMS: 3000},
		},
	}
	assert.Equal(t, 9, CalculateMaxRouteTimeoutSec(plan))
}

func TestCalculateMaxRouteTimeoutSec_IncludesScenarioRoutes(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{
		Routes: []domexec.RouteDefinition{{TimeoutMS: 1000}},
		Scenarios: []domexec.Scenario{
			{Routes: []domexec.RouteDefinition{{TimeoutMS: 15000}}},
		},
	}
	assert.Equal(t, 15, CalculateMaxRouteTimeoutSec(plan))
}

// Ensure domexec import is used for RouteResult type in cross-package compilation check.
var _ domexec.RouteResult
