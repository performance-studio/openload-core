// Package status provides helpers for mapping protocol errors to HTTP-style
// status codes and for computing the final run status from aggregated metrics.
package status

import (
	"strings"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
)

// ApplyFailureStatus sets result.Status based on the failure rate across all
// routes relative to thresholdPercent:
//   - 0 routes or 0 requests → RunStatusFailed
//   - failure% > threshold   → RunStatusCompletedWithErrors
//   - otherwise              → RunStatusCompleted
func ApplyFailureStatus(result *domexec.Result, thresholdPercent int) {
	if len(result.Routes) == 0 {
		if result.Status == "" {
			result.Status = domanalytics.RunStatusCompleted
		}
		return
	}

	totalRequests := 0
	totalFailures := 0
	for _, r := range result.Routes {
		totalRequests += r.Requests
		totalFailures += r.Failures
	}

	if totalRequests == 0 {
		result.Status = domanalytics.RunStatusFailed
		return
	}

	failurePercent := float64(totalFailures) / float64(totalRequests) * 100.0
	if failurePercent > float64(thresholdPercent) {
		result.Status = domanalytics.RunStatusCompletedWithErrors
	} else {
		result.Status = domanalytics.RunStatusCompleted
	}
}

// NetworkStatusCode maps a transport-level error to a synthetic HTTP status code
// for use when no HTTP response is available from the server.
//
//   - Timeout / deadline errors → 504 (Gateway Timeout)
//   - Connection refused / DNS / dial errors → 502 (Bad Gateway)
//   - Unknown errors → 502
func NetworkStatusCode(err error) int {
	if err == nil {
		return 0
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "deadline exceeded") {
		return 504
	}
	if strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "dial") {
		return 502
	}
	return 502
}
