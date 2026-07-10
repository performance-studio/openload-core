package composite

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	websocketrunner "openload-backend/internal/infrastructure/execution/websocket"
)

// stubRunner is a Runner that returns a pre-configured Result.
type stubRunner struct {
	result domexec.Result
	err    error
	onExecute func(domexec.Plan)
}

func (s *stubRunner) Execute(_ context.Context, plan domexec.Plan) (domexec.Result, error) {
	if s.onExecute != nil {
		s.onExecute(plan)
	}
	return s.result, s.err
}

func newCompositeEchoWSServer(t *testing.T) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		require.NoError(t, err)
		defer conn.Close(websocket.StatusNormalClosure, "")

		msgType, data, err := conn.Read(r.Context())
		if err != nil {
			return
		}
		require.NoError(t, conn.Write(r.Context(), msgType, data))
	}))
}

type snapshotProviderStub struct {
	snapshot domexec.RunSnapshot
}

func (s snapshotProviderStub) Snapshot() domexec.RunSnapshot {
	return s.snapshot
}

type liveProgressRunner struct {
	progressRegistry *infraexec.ProgressRegistry
	snapshot         domexec.RunSnapshot
	result           domexec.Result
	started          chan string
	release          <-chan struct{}
}

func (r *liveProgressRunner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	r.progressRegistry.Register(plan.RunID, snapshotProviderStub{snapshot: r.snapshot})
	defer r.progressRegistry.Deregister(plan.RunID)
	r.started <- plan.RunID
	select {
	case <-r.release:
	case <-ctx.Done():
	}
	return r.result, nil
}

// ── mergeResults ─────────────────────────────────────────────────────────────

func TestMergeResults_Empty(t *testing.T) {
	t.Parallel()
	result := mergeResults(nil)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.Empty(t, result.Routes)
}

func TestMergeResults_SingleSuccess(t *testing.T) {
	t.Parallel()
	results := []subRunResult{
		{
			Name: "http-sender",
			Result: domexec.Result{
				Status:    domanalytics.RunStatusCompleted,
				SLAPassed: 1,
				Routes: []domexec.RouteResult{
					{Method: "POST", Path: "/api/msg", Requests: 100, Failures: 0},
				},
			},
		},
	}
	merged := mergeResults(results)
	assert.Equal(t, domanalytics.RunStatusCompleted, merged.Status)
	assert.Equal(t, 1, merged.SLAPassed)
	require.Len(t, merged.Routes, 1)
	assert.Equal(t, "http-sender::/api/msg", merged.Routes[0].Path)
}

func TestMergeResults_SingleFailed(t *testing.T) {
	t.Parallel()
	results := []subRunResult{
		{
			Name: "bad-run",
			Result: domexec.Result{
				Status:    domanalytics.RunStatusFailed,
				SLAFailed: 1,
				Routes:    []domexec.RouteResult{},
			},
		},
	}
	merged := mergeResults(results)
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
	assert.Equal(t, 1, merged.SLAFailed)
}

func TestMergeResults_MixedSuccessAndFailure(t *testing.T) {
	t.Parallel()
	results := []subRunResult{
		{
			Name: "ws-receivers",
			Result: domexec.Result{
				Status:    domanalytics.RunStatusCompleted,
				SLAPassed: 2,
				Routes: []domexec.RouteResult{
					{Method: "WS", Path: "/ws", Requests: 500, Failures: 0},
				},
			},
		},
		{
			Name: "http-sender",
			Result: domexec.Result{
				Status:    domanalytics.RunStatusFailed,
				SLAFailed: 1,
				Routes: []domexec.RouteResult{
					{Method: "POST", Path: "/api/msg", Requests: 200, Failures: 50},
				},
			},
		},
	}
	merged := mergeResults(results)
	// Overall status is failed when any sub-run fails.
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
	assert.Equal(t, 2, merged.SLAPassed)
	assert.Equal(t, 1, merged.SLAFailed)
	require.Len(t, merged.Routes, 2)
	// Route paths are prefixed with sub-run name.
	assert.Equal(t, "ws-receivers::/ws", merged.Routes[0].Path)
	assert.Equal(t, "http-sender::/api/msg", merged.Routes[1].Path)
}

func TestMergeResults_SubRunError_MarksFailed(t *testing.T) {
	t.Parallel()
	results := []subRunResult{
		{
			Name: "good-run",
			Result: domexec.Result{
				Status:    domanalytics.RunStatusCompleted,
				SLAPassed: 1,
			},
		},
		{
			Name: "bad-run",
			Err:  assert.AnError,
		},
	}
	merged := mergeResults(results)
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
	assert.Equal(t, 1, merged.SLAPassed)
}

func TestMergeResults_ErrorEventsAggregated(t *testing.T) {
	t.Parallel()
	results := []subRunResult{
		{
			Name: "run-a",
			Result: domexec.Result{
				Status: domanalytics.RunStatusCompleted,
				ErrorEvents: []domexec.ErrorEvent{
					{Method: "GET", Path: "/err1", StatusCode: 500},
				},
			},
		},
		{
			Name: "run-b",
			Result: domexec.Result{
				Status: domanalytics.RunStatusCompleted,
				ErrorEvents: []domexec.ErrorEvent{
					{Method: "POST", Path: "/err2", StatusCode: 502},
					{Method: "POST", Path: "/err3", StatusCode: 503},
				},
			},
		},
	}
	merged := mergeResults(results)
	require.Len(t, merged.ErrorEvents, 3)
}

func TestMergeResults_HistoryAggregated(t *testing.T) {
	t.Parallel()
	results := []subRunResult{
		{
			Name: "run-a",
			Result: domexec.Result{
				Status: domanalytics.RunStatusCompleted,
				History: []domexec.HistoryPoint{
					{Timestamp: 1, Requests: 10},
					{Timestamp: 2, Requests: 15},
				},
			},
		},
		{
			Name: "run-b",
			Result: domexec.Result{
				Status: domanalytics.RunStatusCompleted,
				History: []domexec.HistoryPoint{
					{Timestamp: 1, Requests: 5},
				},
			},
		},
	}
	merged := mergeResults(results)
	require.Len(t, merged.History, 2)
	assert.Equal(t, 1, merged.History[0].Timestamp)
	assert.Equal(t, 15, merged.History[0].Requests)
	assert.Equal(t, 2, merged.History[1].Timestamp)
	assert.Equal(t, 15, merged.History[1].Requests)
}

func TestMergeResults_HistoryAggregated_UserCountMax(t *testing.T) {
	t.Parallel()
	results := []subRunResult{{
		Name: "run-a",
		Result: domexec.Result{Status: domanalytics.RunStatusCompleted, History: []domexec.HistoryPoint{{Timestamp: 1, UserCount: 3, Requests: 1}}},
	}, {
		Name: "run-b",
		Result: domexec.Result{Status: domanalytics.RunStatusCompleted, History: []domexec.HistoryPoint{{Timestamp: 1, UserCount: 7, Requests: 2}}},
	}}
	merged := mergeResults(results)
	require.Len(t, merged.History, 1)
	assert.Equal(t, 10, merged.History[0].UserCount)
	assert.Equal(t, 3, merged.History[0].Requests)
}

func TestMergeResults_ErrorEventsPrefixed(t *testing.T) {
	t.Parallel()
	results := []subRunResult{{
		Name: "ws-receivers",
		Result: domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			ErrorEvents: []domexec.ErrorEvent{{Method: "WS", Path: "/ws", StatusCode: 502}},
		},
	}}

	merged := mergeResults(results)
	require.Len(t, merged.ErrorEvents, 1)
	assert.Equal(t, "ws-receivers::/ws", merged.ErrorEvents[0].Path)
}

func TestCompositeProgressProvider_MergesSubRunSnapshots(t *testing.T) {
	t.Parallel()
	progressRegistry := infraexec.NewProgressRegistry()
	progressRegistry.Register("child-a", snapshotProviderStub{snapshot: domexec.RunSnapshot{
		ElapsedSec:    3,
		DurationSec:   10,
		TotalRequests: 4,
		TotalFailures: 1,
		Routes: []domexec.RouteSnapshotStat{{Method: "WS", Path: "/ws", Requests: 4, Failures: 1, HandshakeCount: 2, MessageCount: 4}},
		History: []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 2, ReqPerSec: 4, FailuresPerSec: 1, P99: 50}},
		RecentErrors: []domexec.ErrorEvent{{Method: "WS", Path: "/ws", StatusCode: 502}},
	}})
	progressRegistry.Register("child-b", snapshotProviderStub{snapshot: domexec.RunSnapshot{
		ElapsedSec:    5,
		DurationSec:   10,
		TotalRequests: 6,
		TotalFailures: 0,
		Routes: []domexec.RouteSnapshotStat{{Method: "GET", Path: "/send", Requests: 6, Failures: 0}},
		History: []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 3, ReqPerSec: 6, FailuresPerSec: 0, P99: 20}},
	}})

	provider := &compositeProgressProvider{
		progressRegistry: progressRegistry,
		startedAt:        time.Now().Add(-5 * time.Second),
		durationSec:      15,
		subRuns: []progressSubRun{
			{name: "ws-receivers", runID: "child-a"},
			{name: "http-sender", runID: "child-b"},
		},
	}

	snapshot := provider.Snapshot()
	assert.Equal(t, 10, snapshot.TotalRequests)
	assert.Equal(t, 1, snapshot.TotalFailures)
	require.Len(t, snapshot.Routes, 2)
	assert.Equal(t, "http-sender::/send", snapshot.Routes[0].Path)
	assert.Equal(t, "ws-receivers::/ws", snapshot.Routes[1].Path)
	require.Len(t, snapshot.History, 1)
	assert.Equal(t, 5, snapshot.History[0].UserCount)
	assert.Equal(t, float64(10), snapshot.History[0].ReqPerSec)
	require.Len(t, snapshot.RecentErrors, 1)
	assert.Equal(t, "ws-receivers::/ws", snapshot.RecentErrors[0].Path)
}

func TestExecute_RegistersAggregateProgressAndUniqueSubRunIDs(t *testing.T) {
	t.Parallel()
	progressRegistry := infraexec.NewProgressRegistry()
	registry := infraexec.NewRegistry()
	release := make(chan struct{})
	started := make(chan string, 2)
	registry.Register("http", &liveProgressRunner{
		progressRegistry: progressRegistry,
		snapshot: domexec.RunSnapshot{
			ElapsedSec:    2,
			DurationSec:   10,
			TotalRequests: 3,
			Routes:        []domexec.RouteSnapshotStat{{Method: "GET", Path: "/send", Requests: 3}},
			History:       []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 1, ReqPerSec: 3}},
		},
		result:  domexec.Result{Status: domanalytics.RunStatusCompleted},
		started: started,
		release: release,
	})
	registry.Register("websocket", &liveProgressRunner{
		progressRegistry: progressRegistry,
		snapshot: domexec.RunSnapshot{
			ElapsedSec:    2,
			DurationSec:   10,
			TotalRequests: 5,
			Routes:        []domexec.RouteSnapshotStat{{Method: "WS", Path: "/ws", Requests: 5, HandshakeCount: 2, MessageCount: 5}},
			History:       []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 2, ReqPerSec: 5}},
		},
		result:  domexec.Result{Status: domanalytics.RunStatusCompleted},
		started: started,
		release: release,
	})
	runner := New(registry, progressRegistry)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = runner.Execute(context.Background(), domexec.Plan{
			RunID: "composite-run-id",
			Kind:  domexec.KindComposite,
			SubRuns: []domexec.SubRun{
				{Name: "ws-receivers", Kind: "websocket", TargetURL: "ws://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "WS", Path: "/ws"}}},
				{Name: "http-sender", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/send"}}},
			},
		})
	}()

	firstRunID := <-started
	secondRunID := <-started
	assert.NotEqual(t, "composite-run-id", firstRunID)
	assert.NotEqual(t, "composite-run-id", secondRunID)
	assert.NotEqual(t, firstRunID, secondRunID)

	snapshot, ok := progressRegistry.GetSnapshot("composite-run-id")
	require.True(t, ok)
	assert.Equal(t, 8, snapshot.TotalRequests)
	require.Len(t, snapshot.Routes, 2)
	require.Len(t, snapshot.History, 1)
	assert.Equal(t, 3, snapshot.History[0].UserCount)

	close(release)
	<-done
	_, ok = progressRegistry.GetSnapshot("composite-run-id")
	assert.False(t, ok)
}

// ── Execute with stub runners ─────────────────────────────────────────────────

func TestExecute_NoSubRuns_ReturnsError(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	runner := New(registry)

	plan := domexec.Plan{
		Kind:    domexec.KindComposite,
		SubRuns: nil,
	}
	_, err := runner.Execute(context.Background(), plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no sub-runs defined")
}

func TestExecute_WrongKind_ReturnsError(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindHTTP,
	}
	_, err := runner.Execute(context.Background(), plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported kind")
}

func TestExecute_WebSocketSubRun_GETMainRoute_ExecutesAsWebSocket(t *testing.T) {
	t.Parallel()
	srv := newCompositeEchoWSServer(t)
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register(domexec.KindWebSocket, websocketrunner.New(infraexec.NewProgressRegistry()))
	runner := New(registry)

	plan := domexec.Plan{
		RunID: "composite-ws-get-route",
		Kind:  domexec.KindComposite,
		SubRuns: []domexec.SubRun{{
			Name:                        "ws-receivers",
			Kind:                        domexec.KindWebSocket,
			TargetURL:                   srv.URL,
			LoadMode:                    domexec.LoadModeWorkers,
			LoadValue:                   1,
			DurationSeconds:             1,
			WebSocketFailurePercentage:  100,
			Routes: []domexec.RouteDefinition{{
				Method:            "GET",
				Path:              "/",
				ReadTimeoutMS:     500,
				MessageIntervalMS: 10,
				BodyPayload:       map[string]any{"text_body": "ping"},
			}},
		}},
	}

	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	require.Len(t, result.Routes, 1)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.Equal(t, "WS", result.Routes[0].Method)
	assert.Equal(t, "ws-receivers::/", result.Routes[0].Path)
	assert.Greater(t, result.Routes[0].Requests, 0)
	assert.Greater(t, result.Routes[0].HandshakeCount, 0)
	assert.Greater(t, result.Routes[0].MessageCount, 0)
}

func TestExecute_UnknownSubRunKind_ReturnsError(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "s1", Kind: "unknown-kind", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err) // Execute itself doesn't return the sub-run error; it's captured in the result.
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestExecute_SingleSubRun_Success(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status:    domanalytics.RunStatusCompleted,
			SLAPassed: 1,
			Routes: []domexec.RouteResult{
				{Method: "GET", Path: "/ok", Requests: 50, Failures: 0},
			},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "s1", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/ok"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Equal(t, "s1::/ok", result.Routes[0].Path)
	assert.Equal(t, 50, result.Routes[0].Requests)
}

func TestExecute_TwoSubRuns_BothSuccess(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status:    domanalytics.RunStatusCompleted,
			SLAPassed: 1,
			Routes:    []domexec.RouteResult{{Method: "GET", Path: "/ok", Requests: 10}},
		},
	})
	registry.Register("websocket", &stubRunner{
		result: domexec.Result{
			Status:    domanalytics.RunStatusCompleted,
			SLAPassed: 1,
			Routes:    []domexec.RouteResult{{Method: "WS", Path: "/ws", Requests: 100}},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "ws-receivers", Kind: "websocket", TargetURL: "ws://example.com", LoadValue: 1, DurationSeconds: 1, StartAfterSeconds: 0, Routes: []domexec.RouteDefinition{{Method: "WS", Path: "/ws"}}},
			{Name: "http-sender", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, StartAfterSeconds: 0, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/ok"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 2)
}

func TestExecute_SubRunWithStartDelay(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{Method: "GET", Path: "/delayed", Requests: 1}},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "delayed-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, StartAfterSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/delayed"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Equal(t, "delayed-run::/delayed", result.Routes[0].Path)
}

func TestExecute_SubRunWithStartDelay_ContextCanceled(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{Status: domanalytics.RunStatusCompleted},
	})
	runner := New(registry)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "delayed-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, StartAfterSeconds: 100, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/x"}}},
		},
	}
	result, err := runner.Execute(ctx, plan)
	require.NoError(t, err)
	// The sub-run was cancelled before it started; mergeResults sees an error → failed.
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
}

func TestExecute_SubRunPlanCarriesWarmupDatasetAndWSFields(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	var received domexec.Plan
	registry.Register("websocket", &stubRunner{
		result: domexec.Result{Status: domanalytics.RunStatusCompleted},
		onExecute: func(plan domexec.Plan) { received = plan },
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		DatasetRows: []map[string]string{{"user_id": "1"}},
		SubRuns: []domexec.SubRun{{
			Name:                       "ws-run",
			Kind:                       domexec.KindWebSocket,
			TargetURL:                  "ws://example.com",
			LoadMode:                   domexec.LoadModeWorkers,
			LoadValue:                  3,
			RampUpSeconds:              4,
			DurationSeconds:            20,
			WarmupDurationSec:          5,
			WarmupWorkers:              1,
			WebSocketFailurePercentage: 8,
			Routes:                     []domexec.RouteDefinition{{Method: "WS", Path: "/ws"}},
		}},
	}

	_, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, 5, received.WarmupDurationSec)
	assert.Equal(t, 1, received.WarmupWorkers)
	assert.Equal(t, 8, received.WebSocketFailurePercentage)
	require.Len(t, received.DatasetRows, 1)
	assert.Equal(t, "1", received.DatasetRows[0]["user_id"])
}
