package status

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
)

// ── ApplyFailureStatus ────────────────────────────────────────────────────────

func TestApplyFailureStatus_NoRoutes_EmptyStatus_SetsCompleted(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{}
	ApplyFailureStatus(result, 10)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestApplyFailureStatus_NoRoutes_PreexistingStatus_Preserved(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{Status: domanalytics.RunStatusFailed}
	ApplyFailureStatus(result, 10)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestApplyFailureStatus_ZeroRequests_SetsFailed(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 0, Failures: 0}},
	}
	ApplyFailureStatus(result, 10)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestApplyFailureStatus_BelowThreshold_SetsCompleted(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 5}},
	}
	ApplyFailureStatus(result, 10) // 5% < 10%
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestApplyFailureStatus_ExactlyAtThreshold_SetsCompleted(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 10}},
	}
	ApplyFailureStatus(result, 10) // 10% == threshold, NOT strictly greater
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestApplyFailureStatus_AboveThreshold_SetsCompletedWithErrors(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 11}},
	}
	ApplyFailureStatus(result, 10) // 11% > 10%
	assert.Equal(t, domanalytics.RunStatusCompletedWithErrors, result.Status)
}

func TestApplyFailureStatus_MultipleRoutes_AggregatesAcrossAll(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{
		Routes: []domexec.RouteResult{
			{Requests: 50, Failures: 0},
			{Requests: 50, Failures: 15}, // 15/100 = 15% overall
		},
	}
	ApplyFailureStatus(result, 10)
	assert.Equal(t, domanalytics.RunStatusCompletedWithErrors, result.Status)
}

func TestApplyFailureStatus_ZeroThreshold_AnyFailureFlagged(t *testing.T) {
	t.Parallel()
	result := &domexec.Result{
		Routes: []domexec.RouteResult{{Requests: 100, Failures: 1}},
	}
	ApplyFailureStatus(result, 0) // 1% > 0%
	assert.Equal(t, domanalytics.RunStatusCompletedWithErrors, result.Status)
}

// ── NetworkStatusCode ─────────────────────────────────────────────────────────

func TestNetworkStatusCode_NilErr_ReturnsZero(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 0, NetworkStatusCode(nil))
}

func TestNetworkStatusCode_TimeoutError_Returns504(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 504, NetworkStatusCode(errors.New("request timeout")))
}

func TestNetworkStatusCode_IOTimeoutError_Returns504(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 504, NetworkStatusCode(errors.New("i/o timeout occurred")))
}

func TestNetworkStatusCode_DeadlineExceededError_Returns504(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 504, NetworkStatusCode(errors.New("context deadline exceeded")))
}

func TestNetworkStatusCode_ConnectionRefused_Returns502(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, NetworkStatusCode(errors.New("connection refused")))
}

func TestNetworkStatusCode_NoSuchHost_Returns502(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, NetworkStatusCode(errors.New("no such host")))
}

func TestNetworkStatusCode_DialError_Returns502(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, NetworkStatusCode(errors.New("dial tcp: connection refused")))
}

func TestNetworkStatusCode_UnknownError_Returns502(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 502, NetworkStatusCode(errors.New("some unknown transport error")))
}
