package fleet

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
)

func TestMergeResults_EmptyAndSingle(t *testing.T) {
	assert.Equal(t, domanalytics.RunStatusCompleted, MergeResults(nil).Status)

	only := domexec.Result{Status: domanalytics.RunStatusCompleted, SLAPassed: 3}
	assert.Equal(t, only, MergeResults([]domexec.Result{only}))
}

func TestMergeResults_SumsCountsAndUnionsSamples(t *testing.T) {
	shardA := domexec.Result{
		Status:    domanalytics.RunStatusCompleted,
		SLAPassed: 1,
		Routes: []domexec.RouteResult{{
			Method: "GET", Path: "/chats/unread",
			Requests: 100, Failures: 2, HandshakeCount: 5, MessageCount: 7,
			ContentSizeBytes: 1000,
			ResponseTimesMS:  []float64{10, 20},
		}},
	}
	shardB := domexec.Result{
		Status:    domanalytics.RunStatusCompleted,
		SLAPassed: 2,
		Routes: []domexec.RouteResult{{
			Method: "GET", Path: "/chats/unread",
			Requests: 50, Failures: 1, HandshakeCount: 3, MessageCount: 4,
			ContentSizeBytes: 500,
			ResponseTimesMS:  []float64{30},
		}},
	}

	got := MergeResults([]domexec.Result{shardA, shardB})

	require.Len(t, got.Routes, 1)
	assert.Equal(t, 150, got.Routes[0].Requests)
	assert.Equal(t, 3, got.Routes[0].Failures)
	assert.Equal(t, 8, got.Routes[0].HandshakeCount)
	assert.Equal(t, 11, got.Routes[0].MessageCount)
	assert.Equal(t, int64(1500), got.Routes[0].ContentSizeBytes)
	assert.Equal(t, []float64{10, 20, 30}, got.Routes[0].ResponseTimesMS)
	assert.Equal(t, 3, got.SLAPassed)
}

func TestMergeResults_KeepsRawSamplesSoPercentilesStayExact(t *testing.T) {
	// The reason results carry raw arrays at all: the true p99 of the union is
	// not recoverable from per-shard percentiles. One slow shard must show up.
	fast := make([]float64, 99)
	for i := range fast {
		fast[i] = 10
	}
	shardA := domexec.Result{Routes: []domexec.RouteResult{{
		Method: "GET", Path: "/x", Requests: 99, ResponseTimesMS: fast,
	}}}
	shardB := domexec.Result{Routes: []domexec.RouteResult{{
		Method: "GET", Path: "/x", Requests: 1, ResponseTimesMS: []float64{5000},
	}}}

	got := MergeResults([]domexec.Result{shardA, shardB})

	require.Len(t, got.Routes, 1)
	assert.Len(t, got.Routes[0].ResponseTimesMS, 100)
	assert.Contains(t, got.Routes[0].ResponseTimesMS, 5000.0)
}

func TestMergeResults_DistinctRoutesStaySeparate(t *testing.T) {
	got := MergeResults([]domexec.Result{
		{Routes: []domexec.RouteResult{{Method: "GET", Path: "/a", Requests: 1}}},
		{Routes: []domexec.RouteResult{{Method: "POST", Path: "/a", Requests: 2}}},
		{Routes: []domexec.RouteResult{{Method: "GET", Path: "/b", Requests: 4}}},
	})

	require.Len(t, got.Routes, 3)
}

func TestMergeResults_ScenarioRoleDistinguishesRoutes(t *testing.T) {
	// Same method+path can appear as a pre-scenario and as a main route; they
	// are different measurements and must not collapse into one.
	got := MergeResults([]domexec.Result{
		{Routes: []domexec.RouteResult{{Method: "GET", Path: "/a", ScenarioRole: "pre", Requests: 1}}},
		{Routes: []domexec.RouteResult{{Method: "GET", Path: "/a", Requests: 9}}},
	})

	require.Len(t, got.Routes, 2)
}

func TestMergeResults_HistoryMergesByTimestamp(t *testing.T) {
	got := MergeResults([]domexec.Result{
		{History: []domexec.HistoryPoint{
			{Timestamp: 1, UserCount: 100, Requests: 10, Failures: 1, ResponseTimesMS: []float64{5}},
			{Timestamp: 2, UserCount: 200, Requests: 20},
		}},
		{History: []domexec.HistoryPoint{
			{Timestamp: 1, UserCount: 150, Requests: 15, Failures: 2, ResponseTimesMS: []float64{7}},
		}},
	})

	require.Len(t, got.History, 2)
	assert.Equal(t, 1, got.History[0].Timestamp)
	assert.Equal(t, 250, got.History[0].UserCount, "concurrent VUs across pods sum")
	assert.Equal(t, 25, got.History[0].Requests)
	assert.Equal(t, 3, got.History[0].Failures)
	assert.Equal(t, []float64{5, 7}, got.History[0].ResponseTimesMS)
	assert.Equal(t, 2, got.History[1].Timestamp)
}

func TestMergeResults_AnyFailedShardFailsTheRun(t *testing.T) {
	got := MergeResults([]domexec.Result{
		{Status: domanalytics.RunStatusCompleted},
		{Status: domanalytics.RunStatusFailed},
		{Status: domanalytics.RunStatusCompleted},
	})

	assert.Equal(t, domanalytics.RunStatusFailed, got.Status)
}

func TestMergeResults_OrderIndependent(t *testing.T) {
	// Shard results arrive in network order; the stored run must not depend on it.
	a := domexec.Result{Routes: []domexec.RouteResult{{Method: "GET", Path: "/b", Requests: 1, ResponseTimesMS: []float64{1}}}}
	b := domexec.Result{Routes: []domexec.RouteResult{{Method: "GET", Path: "/a", Requests: 2, ResponseTimesMS: []float64{2}}}}

	forward := MergeResults([]domexec.Result{a, b})
	reverse := MergeResults([]domexec.Result{b, a})

	require.Len(t, forward.Routes, 2)
	assert.Equal(t, "/a", forward.Routes[0].Path, "sorted by path")
	assert.Equal(t, forward.Routes[0].Requests, reverse.Routes[0].Requests)
	assert.Equal(t, forward.Routes[1].Requests, reverse.Routes[1].Requests)
}

func TestMergeResults_DoesNotMutateInputs(t *testing.T) {
	// The merged result must not alias — and grow — the first shard's arrays.
	shardA := domexec.Result{Routes: []domexec.RouteResult{{
		Method: "GET", Path: "/x", Requests: 1, ResponseTimesMS: []float64{1},
	}}}
	shardB := domexec.Result{Routes: []domexec.RouteResult{{
		Method: "GET", Path: "/x", Requests: 1, ResponseTimesMS: []float64{2},
	}}}

	_ = MergeResults([]domexec.Result{shardA, shardB})

	assert.Equal(t, []float64{1}, shardA.Routes[0].ResponseTimesMS)
	assert.Equal(t, 1, shardA.Routes[0].Requests)
}

func TestMergeResults_ErrorEventsSortedAndCapped(t *testing.T) {
	makeEvents := func(base float64, n int) []domexec.ErrorEvent {
		out := make([]domexec.ErrorEvent, n)
		for i := range out {
			out[i] = domexec.ErrorEvent{Timestamp: base + float64(i)}
		}
		return out
	}
	got := MergeResults([]domexec.Result{
		{ErrorEvents: makeEvents(0, 800)},
		{ErrorEvents: makeEvents(2000, 800)},
	})

	assert.Len(t, got.ErrorEvents, maxMergedErrorEvents)
	// Truncation keeps the most recent, so the last event survives.
	assert.Equal(t, 2799.0, got.ErrorEvents[len(got.ErrorEvents)-1].Timestamp)
	for i := 1; i < len(got.ErrorEvents); i++ {
		assert.LessOrEqual(t, got.ErrorEvents[i-1].Timestamp, got.ErrorEvents[i].Timestamp)
	}
}

func TestMergeSnapshots_SumsCountsAndTakesWorstPercentile(t *testing.T) {
	got := MergeSnapshots([]domexec.RunSnapshot{
		{
			ElapsedSec: 10, DurationSec: 600, TotalRequests: 100, TotalFailures: 1,
			Routes: []domexec.RouteSnapshotStat{{Method: "GET", Path: "/x", Requests: 100, P99: 50}},
			History: []domexec.HistorySnapshotPoint{
				{Timestamp: 1, UserCount: 10, ReqPerSec: 5, P99: 50},
			},
		},
		{
			ElapsedSec: 9, DurationSec: 600, TotalRequests: 40, TotalFailures: 2,
			Routes: []domexec.RouteSnapshotStat{{Method: "GET", Path: "/x", Requests: 40, P99: 900}},
			History: []domexec.HistorySnapshotPoint{
				{Timestamp: 1, UserCount: 4, ReqPerSec: 2, P99: 900},
			},
		},
	})

	assert.Equal(t, 10, got.ElapsedSec, "furthest-along shard sets the clock")
	assert.Equal(t, 140, got.TotalRequests)
	assert.Equal(t, 3, got.TotalFailures)
	require.Len(t, got.Routes, 1)
	assert.Equal(t, 140, got.Routes[0].Requests)
	assert.Equal(t, 900.0, got.Routes[0].P99, "worst pod is the one worth surfacing")
	require.Len(t, got.History, 1)
	assert.Equal(t, 14, got.History[0].UserCount)
	assert.InDelta(t, 7.0, got.History[0].ReqPerSec, 1e-9)
	assert.Equal(t, 900.0, got.History[0].P99)
}

func TestMergeSnapshots_MergesSubRunSnapshotsByName(t *testing.T) {
	got := MergeSnapshots([]domexec.RunSnapshot{
		{
			SubRunSnapshots: []domexec.SubRunSnapshot{{
				Name: "history", TotalRequests: 100, TotalFailures: 2, ElapsedSec: 10,
				Routes:  []domexec.RouteSnapshotStat{{Method: "GET", Path: "/h", Requests: 100, P99: 50}},
				History: []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 10, ReqPerSec: 5, P99: 50}},
			}},
		},
		{
			SubRunSnapshots: []domexec.SubRunSnapshot{{
				Name: "history", TotalRequests: 40, TotalFailures: 1, ElapsedSec: 9,
				Routes:  []domexec.RouteSnapshotStat{{Method: "GET", Path: "/h", Requests: 40, P99: 900}},
				History: []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 4, ReqPerSec: 2, P99: 900}},
			}},
		},
	})

	require.Len(t, got.SubRunSnapshots, 1)
	sub := got.SubRunSnapshots[0]
	assert.Equal(t, "history", sub.Name)
	assert.Equal(t, 140, sub.TotalRequests)
	assert.Equal(t, 3, sub.TotalFailures)
	assert.Equal(t, 10, sub.ElapsedSec, "furthest-along shard sets the clock")
	require.Len(t, sub.Routes, 1)
	assert.Equal(t, 140, sub.Routes[0].Requests)
	assert.Equal(t, 900.0, sub.Routes[0].P99, "worst pod is the one worth surfacing")
	require.Len(t, sub.History, 1)
	assert.Equal(t, 14, sub.History[0].UserCount)
	assert.InDelta(t, 7.0, sub.History[0].ReqPerSec, 1e-9)
	assert.Equal(t, 900.0, sub.History[0].P99)
}

func TestMergeSnapshots_EmptyAndSingle(t *testing.T) {
	assert.Equal(t, domexec.RunSnapshot{}, MergeSnapshots(nil))

	only := domexec.RunSnapshot{TotalRequests: 5}
	assert.Equal(t, only, MergeSnapshots([]domexec.RunSnapshot{only}))
}

func TestMergeSnapshots_RecentErrorsCapped(t *testing.T) {
	events := make([]domexec.ErrorEvent, 80)
	got := MergeSnapshots([]domexec.RunSnapshot{
		{RecentErrors: events}, {RecentErrors: events},
	})

	assert.Len(t, got.RecentErrors, 100)
}

func TestMergeSnapshots_HistorySortedByTimestamp(t *testing.T) {
	got := MergeSnapshots([]domexec.RunSnapshot{
		{History: []domexec.HistorySnapshotPoint{{Timestamp: 5}, {Timestamp: 1}}},
		{History: []domexec.HistorySnapshotPoint{{Timestamp: 3}}},
	})

	require.Len(t, got.History, 3)
	assert.Equal(t, 1, got.History[0].Timestamp)
	assert.Equal(t, 3, got.History[1].Timestamp)
	assert.Equal(t, 5, got.History[2].Timestamp)
}

// A merged run must report the same totals as the equivalent single-process run.
// This is the property the whole feature rests on: distributing the load must
// not change what the numbers mean.
func TestMergeResults_TotalsMatchEquivalentSingleProcessRun(t *testing.T) {
	const shards = 4
	var (
		parts     []domexec.Result
		allTimes  []float64
		wantReqs  int
		wantFails int
	)
	for i := 0; i < shards; i++ {
		times := []float64{float64(i + 1), float64(10 * (i + 1))}
		allTimes = append(allTimes, times...)
		wantReqs += 25
		wantFails += i
		parts = append(parts, domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{
				Method: "GET", Path: "/x",
				Requests: 25, Failures: i, ResponseTimesMS: times,
			}},
		})
	}

	got := MergeResults(parts)

	require.Len(t, got.Routes, 1)
	assert.Equal(t, wantReqs, got.Routes[0].Requests)
	assert.Equal(t, wantFails, got.Routes[0].Failures)
	assert.Len(t, got.Routes[0].ResponseTimesMS, len(allTimes))

	sum := func(xs []float64) float64 {
		var s float64
		for _, x := range xs {
			s += x
		}
		return s
	}
	assert.True(t, math.Abs(sum(got.Routes[0].ResponseTimesMS)-sum(allTimes)) < 1e-9)
}

func TestMergeWeightedSamples_KeepsProportions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		dst, src  []float64
		weightDst int
		weightSrc int
		want      []float64
	}{
		{
			name: "equal rates keep every sample",
			dst:  []float64{1, 2}, src: []float64{3},
			weightDst: 20, weightSrc: 10,
			want: []float64{1, 2, 3},
		},
		{
			name: "lighter destination is thinned to its share",
			dst:  []float64{10}, src: []float64{1, 2, 3, 4},
			weightDst: 10, weightSrc: 100,
			want: []float64{10, 1, 2, 3, 4},
		},
		{
			name: "lighter source is thinned to its share",
			dst:  []float64{1, 2, 3, 4}, src: []float64{10, 20},
			weightDst: 100, weightSrc: 10,
			want: []float64{1, 2, 3, 4, 10},
		},
		{
			name: "zero weights fall back to the plain union",
			dst:  []float64{1}, src: []float64{2, 3},
			weightDst: 0, weightSrc: 5,
			want: []float64{1, 2, 3},
		},
		{
			name: "empty sides pass through",
			dst:  nil, src: []float64{1},
			want: []float64{1},
		},
		{
			name: "empty source leaves the destination alone",
			dst:  []float64{1}, src: nil,
			weightDst: 1, weightSrc: 1,
			want: []float64{1},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, mergeWeightedSamples(tc.dst, tc.src, tc.weightDst, tc.weightSrc))
		})
	}
}

func TestMergeResults_QuietShardDoesNotDominateThePercentiles(t *testing.T) {
	t.Parallel()

	// The bias this pins: reservoirs cap at a fixed size, so a shard with a
	// tenth of the traffic still offers a full 10 000 samples. Concatenating
	// them would drag the run's median halfway to the slow shard's latency even
	// though only 10% of requests ever saw it.
	busy := make([]float64, 10_000)
	for i := range busy {
		busy[i] = 50
	}
	quiet := make([]float64, 10_000)
	for i := range quiet {
		quiet[i] = 1000
	}

	got := MergeResults([]domexec.Result{
		{Routes: []domexec.RouteResult{{
			Method: "GET", Path: "/x", Requests: 900_000, ResponseTimesMS: busy,
		}}},
		{Routes: []domexec.RouteResult{{
			Method: "GET", Path: "/x", Requests: 100_000, ResponseTimesMS: quiet,
		}}},
	})

	require.Len(t, got.Routes, 1)
	merged := got.Routes[0].ResponseTimesMS
	assert.Len(t, merged, 11_112,
		"the quiet shard keeps samples proportional to its traffic, not to the reservoir cap")
	assert.Equal(t, 50.0, infraexec.Percentile(merged, 50), "median follows the traffic")
	assert.Equal(t, 50.0, infraexec.Percentile(merged, 75))
	assert.Equal(t, 1000.0, infraexec.Percentile(merged, 99.9), "the slow shard still shows in the tail")
}

func TestMergeResults_HistoryBucketsAreWeightedToo(t *testing.T) {
	t.Parallel()

	got := MergeResults([]domexec.Result{
		{History: []domexec.HistoryPoint{
			{Timestamp: 1, Requests: 900, ResponseTimesMS: []float64{10, 10}},
		}},
		{History: []domexec.HistoryPoint{
			{Timestamp: 1, Requests: 90, ResponseTimesMS: []float64{5000, 5000}},
		}},
	})

	require.Len(t, got.History, 1)
	assert.Len(t, got.History[0].ResponseTimesMS, 3, "the quiet bucket is thinned to its share")
	assert.Contains(t, got.History[0].ResponseTimesMS, 5000.0)
}
