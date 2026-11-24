package analytics

import (
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"
)

func BuildExecutionPlan(request CreateRunRequest) (domexec.Plan, error) {
	return (&Usecase{}).buildExecutionPlan(request)
}

type ResultSummary struct {
	Requests   int     `json:"requests"`
	Failures   int     `json:"failures"`
	Median     float64 `json:"median"`
	Average    float64 `json:"average"`
	Minimum    float64 `json:"minimum"`
	Maximum    float64 `json:"maximum"`
	P95        float64 `json:"p95"`
	P99        float64 `json:"p99"`
	ReqPerSec  float64 `json:"req_per_sec"`
	FailPerSec float64 `json:"fail_per_sec"`
}

func SummarizeResult(result domexec.Result, durationSeconds int) ResultSummary {
	if durationSeconds <= 0 {
		durationSeconds = 1
	}
	var allTimes []float64
	summary := ResultSummary{}
	for _, route := range result.Routes {
		summary.Requests += route.Requests
		summary.Failures += route.Failures
		allTimes = append(allTimes, domexec.PreferredLatencyTimes(route.MessageTimesMS, route.HandshakeTimesMS, route.ResponseTimesMS)...)
	}
	summary.Median = percentile(allTimes, 50)
	summary.Average = average(allTimes)
	summary.Minimum = minFloat(allTimes)
	summary.Maximum = maxFloat(allTimes)
	summary.P95 = percentile(allTimes, 95)
	summary.P99 = percentile(allTimes, 99)
	summary.ReqPerSec = float64(summary.Requests) / float64(durationSeconds)
	summary.FailPerSec = float64(summary.Failures) / float64(durationSeconds)
	return summary
}

func BuildRequestStats(result domexec.Result, durationSeconds int) []domanalytics.RequestStat {
	if durationSeconds <= 0 {
		durationSeconds = 1
	}
	stats := make([]domanalytics.RequestStat, 0, len(result.Routes))
	for _, route := range result.Routes {
		preferredTimes := domexec.PreferredLatencyTimes(route.MessageTimesMS, route.HandshakeTimesMS, route.ResponseTimesMS)
		preferredPassTimes := domexec.PreferredLatencyTimes(route.PassMessageTimesMS, route.PassHandshakeTimesMS, route.PassResponseTimesMS)
		preferredFailTimes := domexec.PreferredLatencyTimes(route.FailMessageTimesMS, route.FailHandshakeTimesMS, route.FailResponseTimesMS)
		percData := percentiles(preferredTimes, 50, 66, 75, 80, 90, 95, 98, 99, 99.9, 99.99, 100)
		avgContentSize := 0.0
		if route.Requests > 0 {
			avgContentSize = float64(route.ContentSizeBytes) / float64(route.Requests)
		}
		stats = append(stats, domanalytics.RequestStat{
			Type: route.Method, Name: route.Path, ScenarioRole: route.ScenarioRole,
			Requests: route.Requests, Failures: route.Failures,
			HandshakeCount: route.HandshakeCount, MessageCount: route.MessageCount,
			Median: percData[50], Avg: average(preferredTimes), Min: minFloat(preferredTimes), Max: maxFloat(preferredTimes),
			ContentSize: avgContentSize, ReqPerSec: float64(route.Requests) / float64(durationSeconds),
			FailPerSec: float64(route.Failures) / float64(durationSeconds),
			P50:        percData[50], P66: percData[66], P75: percData[75], P80: percData[80],
			P90: percData[90], P95: percData[95], P98: percData[98], P99: percData[99],
			P999: percData[99.9], P9999: percData[99.99], P100: percData[100],
			PassP50: percentile(preferredPassTimes, 50), PassP75: percentile(preferredPassTimes, 75),
			PassP95: percentile(preferredPassTimes, 95), PassP99: percentile(preferredPassTimes, 99),
			FailP50: percentile(preferredFailTimes, 50), FailP75: percentile(preferredFailTimes, 75),
			FailP95: percentile(preferredFailTimes, 95), FailP99: percentile(preferredFailTimes, 99),
			HandshakeAvg: average(route.HandshakeTimesMS), HandshakeP50: percentile(route.HandshakeTimesMS, 50),
			HandshakeP75: percentile(route.HandshakeTimesMS, 75), HandshakeP95: percentile(route.HandshakeTimesMS, 95),
			HandshakeP99: percentile(route.HandshakeTimesMS, 99), HandshakePassP50: percentile(route.PassHandshakeTimesMS, 50),
			HandshakePassP75: percentile(route.PassHandshakeTimesMS, 75), HandshakePassP95: percentile(route.PassHandshakeTimesMS, 95),
			HandshakePassP99: percentile(route.PassHandshakeTimesMS, 99), HandshakeFailP50: percentile(route.FailHandshakeTimesMS, 50),
			HandshakeFailP75: percentile(route.FailHandshakeTimesMS, 75), HandshakeFailP95: percentile(route.FailHandshakeTimesMS, 95),
			HandshakeFailP99: percentile(route.FailHandshakeTimesMS, 99), MessageAvg: average(route.MessageTimesMS),
			MessageP50: percentile(route.MessageTimesMS, 50), MessageP75: percentile(route.MessageTimesMS, 75),
			MessageP95: percentile(route.MessageTimesMS, 95), MessageP99: percentile(route.MessageTimesMS, 99),
			MessagePassP50: percentile(route.PassMessageTimesMS, 50), MessagePassP75: percentile(route.PassMessageTimesMS, 75),
			MessagePassP95: percentile(route.PassMessageTimesMS, 95), MessagePassP99: percentile(route.PassMessageTimesMS, 99),
			MessageFailP50: percentile(route.FailMessageTimesMS, 50), MessageFailP75: percentile(route.FailMessageTimesMS, 75),
			MessageFailP95: percentile(route.FailMessageTimesMS, 95), MessageFailP99: percentile(route.FailMessageTimesMS, 99),
		})
	}
	return stats
}

func BuildHistoryData(result domexec.Result, scheduledRunID *string) []domanalytics.HistoryData {
	history := make([]domanalytics.HistoryData, 0, len(result.History))
	for _, point := range result.History {
		preferredTimes := domexec.PreferredLatencyTimes(point.MessageTimesMS, point.HandshakeTimesMS, point.ResponseTimesMS)
		preferredPassTimes := domexec.PreferredLatencyTimes(point.PassMessageTimesMS, point.PassHandshakeTimesMS, point.PassResponseTimesMS)
		preferredFailTimes := domexec.PreferredLatencyTimes(point.FailMessageTimesMS, point.FailHandshakeTimesMS, point.FailResponseTimesMS)
		history = append(history, domanalytics.HistoryData{
			Timestamp: point.Timestamp, UserCount: point.UserCount, ReqPerSec: float64(point.Requests),
			FailuresPerSec: float64(point.Failures), Median: percentile(preferredTimes, 50), Avg: average(preferredTimes),
			Min: minFloat(preferredTimes), Max: maxFloat(preferredTimes), P50: percentile(preferredTimes, 50),
			P75: percentile(preferredTimes, 75), P95: percentile(preferredTimes, 95), P99: percentile(preferredTimes, 99),
			PassP50: percentile(preferredPassTimes, 50), PassP75: percentile(preferredPassTimes, 75),
			PassP95: percentile(preferredPassTimes, 95), PassP99: percentile(preferredPassTimes, 99),
			FailP50: percentile(preferredFailTimes, 50), FailP75: percentile(preferredFailTimes, 75),
			FailP95: percentile(preferredFailTimes, 95), FailP99: percentile(preferredFailTimes, 99),
			HandshakeP50: percentile(point.HandshakeTimesMS, 50), HandshakeP75: percentile(point.HandshakeTimesMS, 75),
			HandshakeP95: percentile(point.HandshakeTimesMS, 95), HandshakeP99: percentile(point.HandshakeTimesMS, 99),
			HandshakePassP50: percentile(point.PassHandshakeTimesMS, 50), HandshakePassP75: percentile(point.PassHandshakeTimesMS, 75),
			HandshakePassP95: percentile(point.PassHandshakeTimesMS, 95), HandshakePassP99: percentile(point.PassHandshakeTimesMS, 99),
			HandshakeFailP50: percentile(point.FailHandshakeTimesMS, 50), HandshakeFailP75: percentile(point.FailHandshakeTimesMS, 75),
			HandshakeFailP95: percentile(point.FailHandshakeTimesMS, 95), HandshakeFailP99: percentile(point.FailHandshakeTimesMS, 99),
			MessageP50: percentile(point.MessageTimesMS, 50), MessageP75: percentile(point.MessageTimesMS, 75),
			MessageP95: percentile(point.MessageTimesMS, 95), MessageP99: percentile(point.MessageTimesMS, 99),
			MessagePassP50: percentile(point.PassMessageTimesMS, 50), MessagePassP75: percentile(point.PassMessageTimesMS, 75),
			MessagePassP95: percentile(point.PassMessageTimesMS, 95), MessagePassP99: percentile(point.PassMessageTimesMS, 99),
			MessageFailP50: percentile(point.FailMessageTimesMS, 50), MessageFailP75: percentile(point.FailMessageTimesMS, 75),
			MessageFailP95: percentile(point.FailMessageTimesMS, 95), MessageFailP99: percentile(point.FailMessageTimesMS, 99),
			ScheduledRunID: scheduledRunID,
		})
	}
	return history
}
