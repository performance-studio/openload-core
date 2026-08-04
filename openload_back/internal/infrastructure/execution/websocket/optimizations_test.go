package websocket

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	"openload-backend/internal/infrastructure/execution/helpers/injector"
)

// -- reconnect backoff --------------------------------------------------------

// TestBackoff_ExponentialGrowthCapAndReset verifies the reconnect backoff grows
// exponentially from the base, saturates at the cap, and resets to the base.
func TestBackoff_ExponentialGrowthCapAndReset(t *testing.T) {
	t.Parallel()
	var b backoff
	want := []time.Duration{
		200 * time.Millisecond,
		400 * time.Millisecond,
		800 * time.Millisecond,
		1600 * time.Millisecond,
		3200 * time.Millisecond,
		reconnectBackoffMax, // 6400ms capped to 5s
		reconnectBackoffMax,
		reconnectBackoffMax,
	}
	for i, w := range want {
		got := b.next()
		assert.Equalf(t, w, got, "attempt %d", i)
	}

	b.reset()
	assert.Equal(t, reconnectBackoffBase, b.next(), "after reset should start at base again")
}

// TestBackoff_NeverExceedsCap fuzzes many attempts to ensure no overflow ever
// produces a non-positive or over-cap delay.
func TestBackoff_NeverExceedsCap(t *testing.T) {
	t.Parallel()
	var b backoff
	for i := 0; i < 1000; i++ {
		d := b.next()
		require.Greater(t, d, time.Duration(0), "delay must stay positive (no shift overflow)")
		require.LessOrEqual(t, d, reconnectBackoffMax)
	}
}

// -- sharded accumulator ------------------------------------------------------

// TestAccumulator_MergesAcrossShards records the same route from many distinct
// vuIDs (which map to different shards) and verifies the merged result sums all
// shards and that traffic actually landed in more than one shard.
func TestAccumulator_MergesAcrossShards(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/x"}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, nil, 4, 0, 10)

	const n = 40
	for vu := 0; vu < n; vu++ {
		acc.recordMessage(vu, route, 5.0, true, 200, 0, 1, recordOpts{})
	}

	// Traffic must be spread over multiple shards, otherwise sharding is a no-op.
	populated := 0
	for i := range acc.shards {
		acc.shards[i].mu.Lock()
		if len(acc.shards[i].routes) > 0 {
			populated++
		}
		acc.shards[i].mu.Unlock()
	}
	assert.Greater(t, populated, 1, "records should be distributed across shards")

	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, n, result.Routes[0].Requests, "merged result must sum all shards")
	assert.Equal(t, 0, result.Routes[0].Failures)
	assert.Equal(t, n, result.Routes[0].MessageCount)
}

// TestAccumulator_ErrorsMergeAcrossShards verifies failed requests recorded into
// different shards are all surfaced in the merged result.
func TestAccumulator_ErrorsMergeAcrossShards(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/y"}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, nil, 4, 0, 10)

	const n = 10
	for vu := 0; vu < n; vu++ {
		acc.recordMessage(vu, route, 5.0, false, 500, 0, 1, recordOpts{ActualURL: "ws://host/y?a=1"})
	}

	result := acc.toResult()
	assert.Equal(t, domanalytics.RunStatusCompletedWithErrors, result.Status)
	assert.Len(t, result.ErrorEvents, n, "every shard's errors must be collected")
	require.Len(t, result.Routes, 1)
	assert.Equal(t, n, result.Routes[0].Failures)
}

// TestAccumulator_ConcurrentRecordIsRaceFree hammers the accumulator from many
// goroutines (run with -race) and verifies the merged totals are exact — proving
// the shard locks protect every counter and the merge sums correctly.
func TestAccumulator_ConcurrentRecordIsRaceFree(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/z"}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, nil, 200, 0, 30)

	const workers = 64
	const perWorker = 200
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(vuID int) {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				success := j%2 == 0
				acc.recordMessage(vuID, route, float64(j), success, 200, 1, 1, recordOpts{ActualURL: "ws://host/z"})
			}
		}(w)
	}
	wg.Wait()

	result := acc.toResult()
	require.Len(t, result.Routes, 1)
	assert.Equal(t, workers*perWorker, result.Routes[0].Requests)
	assert.Equal(t, workers*perWorker/2, result.Routes[0].Failures)
}

// TestAccumulator_SnapshotMergesShards verifies live Snapshot (used by the
// /progress endpoint) also aggregates across shards.
func TestAccumulator_SnapshotMergesShards(t *testing.T) {
	t.Parallel()
	route := domexec.RouteDefinition{Method: "WS", Path: "/s"}
	acc := newRunAccumulator([]domexec.RouteDefinition{route}, nil, 4, 0, 10)
	for vu := 0; vu < 32; vu++ {
		acc.recordMessage(vu, route, 5.0, true, 200, 0, 1, recordOpts{})
	}
	snap := acc.Snapshot()
	assert.Equal(t, 32, snap.TotalRequests, "snapshot total should sum all shards")
}

// -- per-VU transport reuse ---------------------------------------------------

// TestDialWebSocket_TransportReusedAcrossDials verifies a single transport can
// be reused for multiple sequential dials (the per-VU reuse optimization): the
// post-dial CloseIdleConnections must not break subsequent handshakes.
func TestDialWebSocket_TransportReusedAcrossDials(t *testing.T) {
	t.Parallel()
	srv := newEchoWSServer(t)
	wsURL := "ws" + srv.URL[len("http"):]

	transport := newWSTransport()
	for i := 0; i < 5; i++ {
		conn, _, _, _, _, err := dialWebSocket(context.Background(), wsURL, domexec.RouteDefinition{}, injector.NoRotateIdx, transport)
		require.NoErrorf(t, err, "dial %d on reused transport should succeed", i)
		require.NotNil(t, conn)
		conn.Close(websocket.StatusNormalClosure, "")
	}
}

// -- sharded reservoir sizing -------------------------------------------------

// TestShardReservoirSizes_MergedCapacityMeetsDocumentedFigure guards the split
// between the documented (merged) reservoir sizes and the per-shard capacities
// actually allocated. Metrics live in accumulatorShards independent shards that
// mergeRoutes/mergeHistory concatenate, so each shard holds 1/N of the samples;
// if that division ever rounds the merged total below the documented figure, the
// result would silently report fewer samples than it claims.
func TestShardReservoirSizes_MergedCapacityMeetsDocumentedFigure(t *testing.T) {
	t.Parallel()
	assert.GreaterOrEqual(t, shardHistoryReservoirSize*accumulatorShards, historyReservoirSize)
	assert.GreaterOrEqual(t, shardRouteReservoirSize*accumulatorShards, routeReservoirSize)
	assert.Positive(t, shardHistoryReservoirSize)
	assert.Positive(t, shardRouteReservoirSize)
}

// TestNewHistoryAccumulator_DoesNotPreallocate pins the lazy-growth property the
// per-bucket footprint depends on: a run allocates accumulatorShards × duration
// buckets, the vast majority of which stay near-empty, so reserving each
// reservoir's full capacity up front cost hundreds of MB of heap that the RPS
// autoscaler read back as generator memory pressure.
func TestNewHistoryAccumulator_DoesNotPreallocate(t *testing.T) {
	t.Parallel()
	b := newHistoryAccumulator(1)
	assert.Equal(t, 0, cap(b.ResponseTimes.Data()), "reservoir must grow on demand")
	assert.Equal(t, 0, cap(b.FailResponseTimes.Data()))
	assert.Empty(t, b.ResponseTimes.Data())
}
