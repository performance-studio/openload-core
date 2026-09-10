package fleet

import (
	"slices"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
)

// maxMergedErrorEvents bounds the merged error-event list. The per-shard lists
// are already capped, but N shards multiply that cap by N.
const maxMergedErrorEvents = 1000

// MergeResults combines per-shard Results into the single Result the run is
// stored and reported as.
//
// Percentiles are recomputed from concatenated raw samples rather than averaged
// across shards. Averaging quantiles is simply wrong — the mean of four p99s is
// not the p99 of the union — and the error grows with skew between shards,
// which is exactly the condition (one overloaded pod) you most need to see.
//
// Order-independent: shard results arrive in whatever order the network
// delivers them, so the output is sorted by route and timestamp.
func MergeResults(results []domexec.Result) domexec.Result {
	if len(results) == 0 {
		return domexec.Result{Status: domanalytics.RunStatusCompleted}
	}
	if len(results) == 1 {
		return results[0]
	}

	merged := domexec.Result{Status: domanalytics.RunStatusCompleted}

	type routeKey struct{ method, path, role string }
	routes := make(map[routeKey]*domexec.RouteResult)
	routeOrder := make([]routeKey, 0, len(results[0].Routes))

	history := make(map[int]*domexec.HistoryPoint)

	for _, res := range results {
		// One failed shard fails the run. A run that generated three quarters
		// of its requested load is not a passing run at the requested load,
		// and silently reporting it as one would overstate capacity.
		if res.Status == domanalytics.RunStatusFailed {
			merged.Status = domanalytics.RunStatusFailed
		}
		merged.SLAPassed += res.SLAPassed
		merged.SLAFailed += res.SLAFailed

		for _, route := range res.Routes {
			key := routeKey{route.Method, route.Path, route.ScenarioRole}
			existing, ok := routes[key]
			if !ok {
				clone := cloneRouteResult(route)
				routes[key] = &clone
				routeOrder = append(routeOrder, key)
				continue
			}
			mergeRouteInto(existing, route)
		}

		for _, point := range res.History {
			existing, ok := history[point.Timestamp]
			if !ok {
				clone := cloneHistoryPoint(point)
				history[point.Timestamp] = &clone
				continue
			}
			mergeHistoryInto(existing, point)
		}

		merged.ErrorEvents = append(merged.ErrorEvents, res.ErrorEvents...)
	}

	slices.SortFunc(routeOrder, func(a, b routeKey) int {
		if a.path != b.path {
			return compareString(a.path, b.path)
		}
		if a.method != b.method {
			return compareString(a.method, b.method)
		}
		return compareString(a.role, b.role)
	})
	merged.Routes = make([]domexec.RouteResult, 0, len(routeOrder))
	for _, key := range routeOrder {
		merged.Routes = append(merged.Routes, *routes[key])
	}

	timestamps := make([]int, 0, len(history))
	for ts := range history {
		timestamps = append(timestamps, ts)
	}
	slices.Sort(timestamps)
	merged.History = make([]domexec.HistoryPoint, 0, len(timestamps))
	for _, ts := range timestamps {
		merged.History = append(merged.History, *history[ts])
	}

	// Error events are ordered by time so the tail that survives truncation is
	// the most recent, matching what a single-process run reports.
	slices.SortFunc(merged.ErrorEvents, func(a, b domexec.ErrorEvent) int {
		switch {
		case a.Timestamp < b.Timestamp:
			return -1
		case a.Timestamp > b.Timestamp:
			return 1
		default:
			return 0
		}
	})
	if len(merged.ErrorEvents) > maxMergedErrorEvents {
		merged.ErrorEvents = merged.ErrorEvents[len(merged.ErrorEvents)-maxMergedErrorEvents:]
	}

	return merged
}

func compareString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// cloneRouteResult deep-copies the latency slices. Without this the merged
// result would alias the first shard's arrays and the append below would write
// into memory the caller still owns.
func cloneRouteResult(in domexec.RouteResult) domexec.RouteResult {
	out := in
	out.ResponseTimesMS = slices.Clone(in.ResponseTimesMS)
	out.PassResponseTimesMS = slices.Clone(in.PassResponseTimesMS)
	out.FailResponseTimesMS = slices.Clone(in.FailResponseTimesMS)
	out.HandshakeTimesMS = slices.Clone(in.HandshakeTimesMS)
	out.PassHandshakeTimesMS = slices.Clone(in.PassHandshakeTimesMS)
	out.FailHandshakeTimesMS = slices.Clone(in.FailHandshakeTimesMS)
	out.MessageTimesMS = slices.Clone(in.MessageTimesMS)
	out.PassMessageTimesMS = slices.Clone(in.PassMessageTimesMS)
	out.FailMessageTimesMS = slices.Clone(in.FailMessageTimesMS)
	return out
}

func mergeRouteInto(dst *domexec.RouteResult, src domexec.RouteResult) {
	dst.Requests += src.Requests
	dst.Failures += src.Failures
	dst.HandshakeCount += src.HandshakeCount
	dst.MessageCount += src.MessageCount
	dst.ContentSizeBytes += src.ContentSizeBytes

	dst.ResponseTimesMS = append(dst.ResponseTimesMS, src.ResponseTimesMS...)
	dst.PassResponseTimesMS = append(dst.PassResponseTimesMS, src.PassResponseTimesMS...)
	dst.FailResponseTimesMS = append(dst.FailResponseTimesMS, src.FailResponseTimesMS...)
	dst.HandshakeTimesMS = append(dst.HandshakeTimesMS, src.HandshakeTimesMS...)
	dst.PassHandshakeTimesMS = append(dst.PassHandshakeTimesMS, src.PassHandshakeTimesMS...)
	dst.FailHandshakeTimesMS = append(dst.FailHandshakeTimesMS, src.FailHandshakeTimesMS...)
	dst.MessageTimesMS = append(dst.MessageTimesMS, src.MessageTimesMS...)
	dst.PassMessageTimesMS = append(dst.PassMessageTimesMS, src.PassMessageTimesMS...)
	dst.FailMessageTimesMS = append(dst.FailMessageTimesMS, src.FailMessageTimesMS...)
}

func cloneHistoryPoint(in domexec.HistoryPoint) domexec.HistoryPoint {
	out := in
	out.ResponseTimesMS = slices.Clone(in.ResponseTimesMS)
	out.PassResponseTimesMS = slices.Clone(in.PassResponseTimesMS)
	out.FailResponseTimesMS = slices.Clone(in.FailResponseTimesMS)
	out.HandshakeTimesMS = slices.Clone(in.HandshakeTimesMS)
	out.PassHandshakeTimesMS = slices.Clone(in.PassHandshakeTimesMS)
	out.FailHandshakeTimesMS = slices.Clone(in.FailHandshakeTimesMS)
	out.MessageTimesMS = slices.Clone(in.MessageTimesMS)
	out.PassMessageTimesMS = slices.Clone(in.PassMessageTimesMS)
	out.FailMessageTimesMS = slices.Clone(in.FailMessageTimesMS)
	return out
}

// mergeHistoryInto combines two same-second buckets from different shards.
// UserCount sums because the shards' VUs are disjoint and concurrent; the
// per-second bucket for the run is the sum of what every pod had live.
func mergeHistoryInto(dst *domexec.HistoryPoint, src domexec.HistoryPoint) {
	dst.UserCount += src.UserCount
	dst.Requests += src.Requests
	dst.Failures += src.Failures

	dst.ResponseTimesMS = append(dst.ResponseTimesMS, src.ResponseTimesMS...)
	dst.PassResponseTimesMS = append(dst.PassResponseTimesMS, src.PassResponseTimesMS...)
	dst.FailResponseTimesMS = append(dst.FailResponseTimesMS, src.FailResponseTimesMS...)
	dst.HandshakeTimesMS = append(dst.HandshakeTimesMS, src.HandshakeTimesMS...)
	dst.PassHandshakeTimesMS = append(dst.PassHandshakeTimesMS, src.PassHandshakeTimesMS...)
	dst.FailHandshakeTimesMS = append(dst.FailHandshakeTimesMS, src.FailHandshakeTimesMS...)
	dst.MessageTimesMS = append(dst.MessageTimesMS, src.MessageTimesMS...)
	dst.PassMessageTimesMS = append(dst.PassMessageTimesMS, src.PassMessageTimesMS...)
	dst.FailMessageTimesMS = append(dst.FailMessageTimesMS, src.FailMessageTimesMS...)
}

// MergeSnapshots combines live per-shard snapshots for the progress endpoint.
//
// Unlike MergeResults this works on already-aggregated numbers: snapshots carry
// percentiles, not samples. Percentiles therefore combine as a max across
// shards, which is an upper bound rather than the true quantile. That is the
// deliberate trade — sending raw samples every second from every worker would
// cost the master the headroom it exists to protect — and it errs toward
// reporting the worst pod, which is the safer direction for a live view.
// The stored run, merged from full Results, has exact percentiles.
func MergeSnapshots(snapshots []domexec.RunSnapshot) domexec.RunSnapshot {
	if len(snapshots) == 0 {
		return domexec.RunSnapshot{}
	}
	if len(snapshots) == 1 {
		return snapshots[0]
	}

	out := domexec.RunSnapshot{}
	routes := make(map[string]*domexec.RouteSnapshotStat)
	history := make(map[int]*domexec.HistorySnapshotPoint)

	for _, snap := range snapshots {
		// Elapsed and duration describe the run, not a shard, so they are the
		// same everywhere; take the furthest along to avoid a lagging worker
		// dragging the reported clock backwards.
		out.ElapsedSec = maxInt(out.ElapsedSec, snap.ElapsedSec)
		out.DurationSec = maxInt(out.DurationSec, snap.DurationSec)
		out.TotalRequests += snap.TotalRequests
		out.TotalFailures += snap.TotalFailures

		for _, route := range snap.Routes {
			key := route.Method + " " + route.Path
			existing, ok := routes[key]
			if !ok {
				clone := route
				routes[key] = &clone
				continue
			}
			existing.Requests += route.Requests
			existing.Failures += route.Failures
			existing.HandshakeCount += route.HandshakeCount
			existing.MessageCount += route.MessageCount
			existing.P99 = maxFloat(existing.P99, route.P99)
			existing.HandshakeP99 = maxFloat(existing.HandshakeP99, route.HandshakeP99)
			existing.MessageP99 = maxFloat(existing.MessageP99, route.MessageP99)
		}

		for _, point := range snap.History {
			existing, ok := history[point.Timestamp]
			if !ok {
				clone := point
				history[point.Timestamp] = &clone
				continue
			}
			existing.UserCount += point.UserCount
			existing.ReqPerSec += point.ReqPerSec
			existing.FailuresPerSec += point.FailuresPerSec
			mergeSnapshotPercentiles(existing, point)
		}

		out.RecentErrors = append(out.RecentErrors, snap.RecentErrors...)
	}

	if len(out.RecentErrors) > 100 {
		out.RecentErrors = out.RecentErrors[len(out.RecentErrors)-100:]
	}

	routeKeys := make([]string, 0, len(routes))
	for key := range routes {
		routeKeys = append(routeKeys, key)
	}
	slices.Sort(routeKeys)
	out.Routes = make([]domexec.RouteSnapshotStat, 0, len(routeKeys))
	for _, key := range routeKeys {
		out.Routes = append(out.Routes, *routes[key])
	}

	timestamps := make([]int, 0, len(history))
	for ts := range history {
		timestamps = append(timestamps, ts)
	}
	slices.Sort(timestamps)
	out.History = make([]domexec.HistorySnapshotPoint, 0, len(timestamps))
	for _, ts := range timestamps {
		out.History = append(out.History, *history[ts])
	}

	// Composite runs: per-sub-run live progress merges across shards the same
	// way the run totals do — keyed by sub-run name, sums for counts, worst
	// shard for percentiles. Without this a distributed composite's breakdown
	// disappears as soon as a second shard reports (the single-snapshot fast
	// path above passes it through intact, which makes the loss visibly
	// inconsistent).
	subRuns := make(map[string]*domexec.SubRunSnapshot)
	for _, snap := range snapshots {
		for _, sub := range snap.SubRunSnapshots {
			existing, ok := subRuns[sub.Name]
			if !ok {
				clone := sub
				subRuns[sub.Name] = &clone
				continue
			}
			mergeSubRunSnapshotInto(existing, sub)
		}
	}
	subNames := make([]string, 0, len(subRuns))
	for name := range subRuns {
		subNames = append(subNames, name)
	}
	slices.Sort(subNames)
	out.SubRunSnapshots = make([]domexec.SubRunSnapshot, 0, len(subNames))
	for _, name := range subNames {
		out.SubRunSnapshots = append(out.SubRunSnapshots, *subRuns[name])
	}

	return out
}

// mergeSubRunSnapshotInto combines two per-sub-run live snapshots that share a
// name. Same contract as the run-level merge: counts sum across shards and
// percentiles take the worst shard, so the per-sub-run panel reads consistently
// with the totals above it.
func mergeSubRunSnapshotInto(dst *domexec.SubRunSnapshot, src domexec.SubRunSnapshot) {
	dst.ElapsedSec = maxInt(dst.ElapsedSec, src.ElapsedSec)
	dst.DurationSec = maxInt(dst.DurationSec, src.DurationSec)
	dst.TotalRequests += src.TotalRequests
	dst.TotalFailures += src.TotalFailures

	routeIdx := make(map[string]int, len(dst.Routes))
	for i, r := range dst.Routes {
		routeIdx[r.Method+" "+r.Path] = i
	}
	for _, r := range src.Routes {
		key := r.Method + " " + r.Path
		if i, ok := routeIdx[key]; ok {
			existing := &dst.Routes[i]
			existing.Requests += r.Requests
			existing.Failures += r.Failures
			existing.HandshakeCount += r.HandshakeCount
			existing.MessageCount += r.MessageCount
			existing.P99 = maxFloat(existing.P99, r.P99)
			existing.HandshakeP99 = maxFloat(existing.HandshakeP99, r.HandshakeP99)
			existing.MessageP99 = maxFloat(existing.MessageP99, r.MessageP99)
			continue
		}
		routeIdx[key] = len(dst.Routes)
		dst.Routes = append(dst.Routes, r)
	}

	historyIdx := make(map[int]int, len(dst.History))
	for i, p := range dst.History {
		historyIdx[p.Timestamp] = i
	}
	for _, p := range src.History {
		if i, ok := historyIdx[p.Timestamp]; ok {
			existing := &dst.History[i]
			existing.UserCount += p.UserCount
			existing.ReqPerSec += p.ReqPerSec
			existing.FailuresPerSec += p.FailuresPerSec
			mergeSnapshotPercentiles(existing, p)
			continue
		}
		historyIdx[p.Timestamp] = len(dst.History)
		dst.History = append(dst.History, p)
	}

	dst.RecentErrors = append(dst.RecentErrors, src.RecentErrors...)
	if len(dst.RecentErrors) > 100 {
		dst.RecentErrors = dst.RecentErrors[len(dst.RecentErrors)-100:]
	}
}

func mergeSnapshotPercentiles(dst *domexec.HistorySnapshotPoint, src domexec.HistorySnapshotPoint) {
	dst.P50 = maxFloat(dst.P50, src.P50)
	dst.P75 = maxFloat(dst.P75, src.P75)
	dst.P95 = maxFloat(dst.P95, src.P95)
	dst.P99 = maxFloat(dst.P99, src.P99)
	dst.PassP50 = maxFloat(dst.PassP50, src.PassP50)
	dst.PassP75 = maxFloat(dst.PassP75, src.PassP75)
	dst.PassP95 = maxFloat(dst.PassP95, src.PassP95)
	dst.PassP99 = maxFloat(dst.PassP99, src.PassP99)
	dst.FailP50 = maxFloat(dst.FailP50, src.FailP50)
	dst.FailP75 = maxFloat(dst.FailP75, src.FailP75)
	dst.FailP95 = maxFloat(dst.FailP95, src.FailP95)
	dst.FailP99 = maxFloat(dst.FailP99, src.FailP99)
	dst.HandshakeP50 = maxFloat(dst.HandshakeP50, src.HandshakeP50)
	dst.HandshakeP75 = maxFloat(dst.HandshakeP75, src.HandshakeP75)
	dst.HandshakeP95 = maxFloat(dst.HandshakeP95, src.HandshakeP95)
	dst.HandshakeP99 = maxFloat(dst.HandshakeP99, src.HandshakeP99)
	dst.HandshakePassP50 = maxFloat(dst.HandshakePassP50, src.HandshakePassP50)
	dst.HandshakePassP75 = maxFloat(dst.HandshakePassP75, src.HandshakePassP75)
	dst.HandshakePassP95 = maxFloat(dst.HandshakePassP95, src.HandshakePassP95)
	dst.HandshakePassP99 = maxFloat(dst.HandshakePassP99, src.HandshakePassP99)
	dst.HandshakeFailP50 = maxFloat(dst.HandshakeFailP50, src.HandshakeFailP50)
	dst.HandshakeFailP75 = maxFloat(dst.HandshakeFailP75, src.HandshakeFailP75)
	dst.HandshakeFailP95 = maxFloat(dst.HandshakeFailP95, src.HandshakeFailP95)
	dst.HandshakeFailP99 = maxFloat(dst.HandshakeFailP99, src.HandshakeFailP99)
	dst.MessageP50 = maxFloat(dst.MessageP50, src.MessageP50)
	dst.MessageP75 = maxFloat(dst.MessageP75, src.MessageP75)
	dst.MessageP95 = maxFloat(dst.MessageP95, src.MessageP95)
	dst.MessageP99 = maxFloat(dst.MessageP99, src.MessageP99)
	dst.MessagePassP50 = maxFloat(dst.MessagePassP50, src.MessagePassP50)
	dst.MessagePassP75 = maxFloat(dst.MessagePassP75, src.MessagePassP75)
	dst.MessagePassP95 = maxFloat(dst.MessagePassP95, src.MessagePassP95)
	dst.MessagePassP99 = maxFloat(dst.MessagePassP99, src.MessagePassP99)
	dst.MessageFailP50 = maxFloat(dst.MessageFailP50, src.MessageFailP50)
	dst.MessageFailP75 = maxFloat(dst.MessageFailP75, src.MessageFailP75)
	dst.MessageFailP95 = maxFloat(dst.MessageFailP95, src.MessageFailP95)
	dst.MessageFailP99 = maxFloat(dst.MessageFailP99, src.MessageFailP99)
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
