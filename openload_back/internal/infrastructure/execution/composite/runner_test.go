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

func TestExecute_GRPCSubRun_Success(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("grpc", &stubRunner{
		result: domexec.Result{
			Status:    domanalytics.RunStatusCompleted,
			SLAPassed: 1,
			Routes: []domexec.RouteResult{
				{Method: "GRPC", Path: "/svc/Method", Requests: 30, Failures: 0},
			},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "grpc-arm", Kind: "grpc", TargetURL: "grpc://example.com:50051", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GRPC", Path: "/svc/Method"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	require.Len(t, result.Routes, 1)
	assert.Equal(t, "grpc-arm::/svc/Method", result.Routes[0].Path)
	assert.Equal(t, 30, result.Routes[0].Requests)
}

func TestExecute_GRPCSubRun_Failure_MarksCompositeFailed(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("grpc", &stubRunner{
		result: domexec.Result{
			Status: domanalytics.RunStatusFailed,
			Routes: []domexec.RouteResult{
				{Method: "GRPC", Path: "/svc/Method", Requests: 10, Failures: 5},
			},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "grpc-arm", Kind: "grpc", TargetURL: "grpc://example.com:50051", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GRPC", Path: "/svc/Method"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusFailed, result.Status)
	assert.Equal(t, 5, result.Routes[0].Failures)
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

// ── mergeHistory edge cases ──────────────────────────────────────────────────

func TestMergeHistory_ExistingNonEmpty_IncomingEmpty(t *testing.T) {
	t.Parallel()
	existing := []domexec.HistoryPoint{{Timestamp: 1, Requests: 10}}
	result := mergeHistory(existing, nil)
	require.Len(t, result, 1)
	assert.Equal(t, 1, result[0].Timestamp)
	assert.Equal(t, 10, result[0].Requests)
}

func TestMergeHistory_BothEmpty(t *testing.T) {
	t.Parallel()
	result := mergeHistory(nil, nil)
	assert.Empty(t, result)
}

// ── compositeDurationSec edge cases ──────────────────────────────────────────

func TestCompositeDurationSec_AllZero_ReturnsOne(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{SubRuns: []domexec.SubRun{{DurationSeconds: 0, StartAfterSeconds: 0}}}
	assert.Equal(t, 1, compositeDurationSec(plan))
}

func TestCompositeDurationSec_IncludesWarmup(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{SubRuns: []domexec.SubRun{{DurationSeconds: 10, WarmupDurationSec: 3}}}
	assert.Equal(t, 13, compositeDurationSec(plan))
}

func TestCompositeDurationSec_StaggeredMax(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{SubRuns: []domexec.SubRun{
		{DurationSeconds: 20, StartAfterSeconds: 0},
		{DurationSeconds: 10, StartAfterSeconds: 25}, // ends at 35
	}}
	assert.Equal(t, 35, compositeDurationSec(plan))
}

// ── prefixSubRunPath edge cases ──────────────────────────────────────────────

func TestPrefixSubRunPath_EmptyName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "/api", prefixSubRunPath("", "/api"))
}

// ── prefixErrorEvents edge cases ─────────────────────────────────────────────

func TestPrefixErrorEvents_EmptyName_ReturnsCopy(t *testing.T) {
	t.Parallel()
	events := []domexec.ErrorEvent{{Method: "GET", Path: "/err"}}
	result := prefixErrorEvents("", events)
	require.Len(t, result, 1)
	assert.Equal(t, "/err", result[0].Path)
	// Should be a copy, not the same slice.
	events[0].Path = "/modified"
	assert.Equal(t, "/err", result[0].Path)
}

func TestPrefixErrorEvents_EmptyEvents_ReturnsNil(t *testing.T) {
	t.Parallel()
	result := prefixErrorEvents("run-a", nil)
	assert.Empty(t, result)
}

// ── maxFloat64 ───────────────────────────────────────────────────────────────

func TestMaxFloat64_LeftGreater(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 5.0, maxFloat64(5.0, 3.0))
}

func TestMaxFloat64_Equal(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 4.0, maxFloat64(4.0, 4.0))
}

// ── mergeProgressSnapshots edge cases ────────────────────────────────────────

func TestMergeProgressSnapshots_EmptySnapshots(t *testing.T) {
	t.Parallel()
	result := mergeProgressSnapshots(5, 10, nil)
	assert.Equal(t, 5, result.ElapsedSec)
	assert.Equal(t, 10, result.DurationSec)
	assert.Equal(t, 0, result.TotalRequests)
	assert.Empty(t, result.Routes)
}

func TestMergeProgressSnapshots_TruncatesErrorsAbove100(t *testing.T) {
	t.Parallel()
	// Create 105 error events in one snapshot.
	errors := make([]domexec.ErrorEvent, 105)
	for i := range errors {
		errors[i] = domexec.ErrorEvent{Method: "GET", Path: "/err", StatusCode: 500}
	}
	snapshot := domexec.RunSnapshot{
		ElapsedSec:  3,
		DurationSec: 10,
		RecentErrors: errors,
	}
	result := mergeProgressSnapshots(3, 10, []namedSnapshot{
		{name: "r1", snapshot: snapshot},
	})
	assert.LessOrEqual(t, len(result.RecentErrors), 100)
}

// ── snapshotFromResult edge cases ────────────────────────────────────────────

func TestSnapshotFromResult_DurationSecZero_NoHistory_FallbackToOne(t *testing.T) {
	t.Parallel()
	result := domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		Routes: []domexec.RouteResult{
			{Method: "GET", Path: "/ok", Requests: 1},
		},
	}
	snapshot := snapshotFromResult(0, result)
	// durationSec 0 with no history falls back to 1 in snapshotFromResult,
	// and BuildSnapshot uses durationSec for both ElapsedSec and DurationSec.
	assert.Equal(t, 1, snapshot.ElapsedSec)
	assert.Equal(t, 1, snapshot.DurationSec)
}

func TestSnapshotFromResult_DurationSecProvided(t *testing.T) {
	t.Parallel()
	result := domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		History: []domexec.HistoryPoint{
			{Timestamp: 1, Requests: 5, UserCount: 2},
		},
	}
	snapshot := snapshotFromResult(30, result)
	assert.Equal(t, 30, snapshot.ElapsedSec)
	assert.Equal(t, 30, snapshot.DurationSec)
}

func TestSnapshotFromResult_TruncatesErrorsAbove100(t *testing.T) {
	t.Parallel()
	errors := make([]domexec.ErrorEvent, 150)
	for i := range errors {
		errors[i] = domexec.ErrorEvent{Method: "GET", Path: "/err", StatusCode: 500}
	}
	result := domexec.Result{
		Status:      domanalytics.RunStatusCompleted,
		ErrorEvents: errors,
	}
	snapshot := snapshotFromResult(10, result)
	assert.LessOrEqual(t, len(snapshot.RecentErrors), 100)
}

// ── compositeProgressState ───────────────────────────────────────────────────

func TestCompositeProgressState_StoreThenGet(t *testing.T) {
	t.Parallel()
	state := newCompositeProgressState()
	snap := domexec.RunSnapshot{ElapsedSec: 5, TotalRequests: 10}
	state.store("run-1", snap)
	got, ok := state.get("run-1")
	assert.True(t, ok)
	assert.Equal(t, 5, got.ElapsedSec)
}

func TestCompositeProgressState_Get_Missing(t *testing.T) {
	t.Parallel()
	state := newCompositeProgressState()
	_, ok := state.get("nonexistent")
	assert.False(t, ok)
}

// ── compositeProgressProvider.Snapshot() state fallback ──────────────────────

func TestCompositeProgressProvider_SnapshotFallsBackToState(t *testing.T) {
	t.Parallel()
	progressRegistry := infraexec.NewProgressRegistry()
	state := newCompositeProgressState()
	// Store a completed snapshot in state (simulating a sub-run that finished).
	state.store("child-done", domexec.RunSnapshot{
		ElapsedSec:    7,
		DurationSec:   10,
		TotalRequests: 42,
		Routes:        []domexec.RouteSnapshotStat{{Method: "GET", Path: "/done", Requests: 42}},
		History:       []domexec.HistorySnapshotPoint{{Timestamp: 3, UserCount: 1, ReqPerSec: 14}},
	})

	provider := &compositeProgressProvider{
		progressRegistry: progressRegistry,
		startedAt:        time.Now().Add(-5 * time.Second),
		durationSec:      15,
		subRuns: []progressSubRun{
			{name: "done-run", runID: "child-done"},
		},
		state: state,
	}

	// child-done is NOT in progressRegistry → falls back to state.get().
	snapshot := provider.Snapshot()
	assert.Equal(t, 42, snapshot.TotalRequests)
}

func TestCompositeProgressProvider_Snapshot_StateNil(t *testing.T) {
	t.Parallel()
	progressRegistry := infraexec.NewProgressRegistry()
	provider := &compositeProgressProvider{
		progressRegistry: progressRegistry,
		startedAt:        time.Now(),
		durationSec:      10,
		subRuns:          []progressSubRun{{name: "r1", runID: "missing"}},
		state:            nil,
	}
	// Sub-run not in registry, state is nil — should not panic and return empty.
	snapshot := provider.Snapshot()
	assert.Equal(t, 0, snapshot.TotalRequests)
}

// ── Execute with global hooks ────────────────────────────────────────────────

func TestExecute_GlobalPreHookSuccess(t *testing.T) {
	t.Parallel()
	// Create a server that responds to the pre-hook request.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"seeded": true}`))
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status:    domanalytics.RunStatusCompleted,
			SLAPassed: 1,
			Routes:    []domexec.RouteResult{{Method: "POST", Path: "/main", Requests: 1}},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			RetryCount:     1,
			AbortOnFailure: true,
			Routes: []domexec.RouteDefinition{{
				Method: "POST",
				Path:   "/seed",
				BodyPayload: map[string]any{"action": "seed"},
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "main-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "POST", Path: "/main"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestExecute_GlobalPreHookFails_AbortOnFailure(t *testing.T) {
	t.Parallel()
	// Server that always returns an error.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			RetryCount:     0,
			AbortOnFailure: true,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/fail",
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "never-runs", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1},
		},
	}
	_, err := runner.Execute(context.Background(), plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global pre-hook failed")
}

func TestExecute_GlobalPreHookFails_NoAbort(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{Method: "GET", Path: "/main", Requests: 1}},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			RetryCount:     0,
			AbortOnFailure: false,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/fail",
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "still-runs", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/main"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

func TestExecute_GlobalPostHook_RunsAfterSubRuns(t *testing.T) {
	t.Parallel()
	postHookCalled := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cleanup" {
			postHookCalled <- struct{}{}
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{Method: "GET", Path: "/main", Requests: 1}},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPostHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/cleanup",
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "main-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/main"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)

	select {
	case <-postHookCalled:
		// post-hook was called
	case <-time.After(2 * time.Second):
		t.Fatal("global post-hook was not called")
	}
}

func TestExecute_GlobalPostHook_Failure_NonFatal(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status: domanalytics.RunStatusCompleted,
			Routes: []domexec.RouteResult{{Method: "GET", Path: "/main", Requests: 1}},
		},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPostHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/fail",
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
			}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "main-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/main"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	// Post-hook failure should NOT fail the composite run.
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

// ── Snapshot with sub-run not in progressRegistry and not in state ───────────

func TestCompositeProgressProvider_Snapshot_SubRunDeregistered_StateMiss(t *testing.T) {
	t.Parallel()
	progressRegistry := infraexec.NewProgressRegistry()
	// Sub-run "gone" is neither in progressRegistry nor in state.
	provider := &compositeProgressProvider{
		progressRegistry: progressRegistry,
		startedAt:        time.Now(),
		durationSec:      10,
		subRuns:          []progressSubRun{{name: "gone", runID: "gone-id"}},
		state:            newCompositeProgressState(),
	}
	snapshot := provider.Snapshot()
	assert.Equal(t, 0, snapshot.TotalRequests)
}

// ── mergeProgressSnapshots: route merge (same sub-run name → same prefixed path) ─

func TestMergeProgressSnapshots_MergesSameRoute(t *testing.T) {
	t.Parallel()
	// Two snapshots from the same sub-run name → routes get the same prefix,
	// so route merge branch (merged.Requests += route.Requests) is exercised.
	snapshot := mergeProgressSnapshots(5, 10, []namedSnapshot{
		{name: "r", snapshot: domexec.RunSnapshot{
			ElapsedSec: 2, DurationSec: 10, TotalRequests: 3,
			Routes:  []domexec.RouteSnapshotStat{{Method: "GET", Path: "/shared", Requests: 3, Failures: 1, HandshakeCount: 2, MessageCount: 4, P99: 50, HandshakeP99: 40, MessageP99: 30}},
			History: []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 1, ReqPerSec: 3, FailuresPerSec: 0, P99: 50}},
		}},
		{name: "r", snapshot: domexec.RunSnapshot{
			ElapsedSec: 3, DurationSec: 10, TotalRequests: 5,
			Routes:  []domexec.RouteSnapshotStat{{Method: "GET", Path: "/shared", Requests: 5, Failures: 0, HandshakeCount: 0, MessageCount: 0, P99: 30, HandshakeP99: 0, MessageP99: 0}},
			History: []domexec.HistorySnapshotPoint{{Timestamp: 1, UserCount: 2, ReqPerSec: 5, FailuresPerSec: 1, P99: 30}},
		}},
	})
	assert.Equal(t, 8, snapshot.TotalRequests)
	require.Len(t, snapshot.Routes, 1)
	assert.Equal(t, 8, snapshot.Routes[0].Requests)
	assert.Equal(t, 1, snapshot.Routes[0].Failures)
	assert.Equal(t, 2, snapshot.Routes[0].HandshakeCount)
	assert.Equal(t, 4, snapshot.Routes[0].MessageCount)
	assert.Equal(t, float64(50), snapshot.Routes[0].P99)   // max(50, 30)
	assert.Equal(t, float64(40), snapshot.Routes[0].HandshakeP99) // max(40, 0)
	assert.Equal(t, float64(30), snapshot.Routes[0].MessageP99)   // max(30, 0)
}

// ── New without progressRegistry ─────────────────────────────────────────────

func TestNew_WithoutProgressRegistry(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	r := New(registry)
	assert.NotNil(t, r)
	assert.NotNil(t, r.registry)
	assert.Nil(t, r.progressRegistry)
}

// ── maxFloat64: right > left ─────────────────────────────────────────────────

func TestMaxFloat64_RightGreater(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 7.0, maxFloat64(3.0, 7.0))
}

// ── Execute: pre-hook with TimeoutSeconds=0 (defaults to 30s) ────────────────

func TestExecute_GlobalPreHook_ZeroTimeout_DefaultsTo30s(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{Status: domanalytics.RunStatusCompleted, Routes: []domexec.RouteResult{{Method: "GET", Path: "/main", Requests: 1}}},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 0, // zero → defaults to 30s
			Routes:         []domexec.RouteDefinition{{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "main-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/main"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

// ── Execute: post-hook with TimeoutSeconds=0 (defaults to 30s) ───────────────

func TestExecute_GlobalPostHook_ZeroTimeout_DefaultsTo30s(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{Status: domanalytics.RunStatusCompleted, Routes: []domexec.RouteResult{{Method: "GET", Path: "/main", Requests: 1}}},
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPostHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 0, // zero → defaults to 30s
			Routes:         []domexec.RouteDefinition{{Method: "GET", Path: "/", SLA: domexec.RouteSLA{ExpectedStatusCode: 200}}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "main-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/main"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}

// ── Execute: pre-hook with extractor → preHookVars > 0 → path param resolved ─

func TestExecute_GlobalPreHook_Extractor_ResolvesPathParams(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"user_id": "extracted-123"}`))
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	var receivedPlan domexec.Plan
	registry.Register("http", &stubRunner{
		result:    domexec.Result{Status: domanalytics.RunStatusCompleted},
		onExecute: func(plan domexec.Plan) { receivedPlan = plan },
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/extract",
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
				Extractors: []domexec.Extractor{
					{Source: domexec.ExtractorSourceBody, Rule: "$.user_id", VarName: "uid"},
				},
			}},
		},
		SubRuns: []domexec.SubRun{
			{Name: "main-run", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/users/{uid}", PathParams: map[string]any{"{uid}": map[string]any{"from": "pre_hook", "var_name": "uid"}}}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	// Verify PreHookVars was propagated to the sub-run plan.
	assert.NotNil(t, receivedPlan.PreHookVars)
	assert.Contains(t, receivedPlan.PreHookVars, "uid")
}

// ── Execute: compositeSubRunRunID with empty parentRunID ─────────────────────

// ── Execute: pre-hook extracts vars → resolves in sub-run scenario routes ────

func TestExecute_GlobalPreHook_Extractor_ResolvesScenarioRoutes(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		w.Write([]byte(`{"token": "abc-123"}`))
	}))
	defer srv.Close()

	registry := infraexec.NewRegistry()
	var receivedPlan domexec.Plan
	registry.Register("http", &stubRunner{
		result:    domexec.Result{Status: domanalytics.RunStatusCompleted},
		onExecute: func(plan domexec.Plan) { receivedPlan = plan },
	})
	runner := New(registry)

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		GlobalPreHook: &domexec.GlobalHook{
			TargetURL:      srv.URL,
			TimeoutSeconds: 5,
			Routes: []domexec.RouteDefinition{{
				Method: "GET",
				Path:   "/auth",
				SLA:    domexec.RouteSLA{ExpectedStatusCode: 200},
				Extractors: []domexec.Extractor{
					{Source: domexec.ExtractorSourceBody, Rule: "$.token", VarName: "auth_token"},
				},
			}},
		},
		SubRuns: []domexec.SubRun{
			{
				Name: "s1", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1,
				Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/main"}},
				Scenarios: []domexec.Scenario{{
					Role:  domexec.RolePre,
					Label: "setup",
					Routes: []domexec.RouteDefinition{{
						Method:     "POST",
						Path:       "/init/{token}",
						PathParams: map[string]any{"{token}": map[string]any{"from": "pre_hook", "var_name": "auth_token"}},
					}},
				}},
			},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
	assert.NotNil(t, receivedPlan.PreHookVars)
	// The scenario route path params should have been resolved from pre-hook vars.
	// receivedPlan is the subPlan passed to the stub runner (leaf plan, not composite),
	// so scenarios are at the top level.
	require.Len(t, receivedPlan.Scenarios, 1)
	scenarioRoute := receivedPlan.Scenarios[0].Routes[0]
	resolvedParam, ok := scenarioRoute.PathParams["{token}"].(map[string]any)
	require.True(t, ok, "expected resolved path param")
	assert.Equal(t, "round-robin", resolvedParam["strategy"])
	assert.NotEmpty(t, resolvedParam["values"])
}

func TestCompositeSubRunRunID_EmptyParent(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "composite-subrun-0", compositeSubRunRunID("", 0))
}

// ── Execute without progressRegistry (no panic) ──────────────────────────────

func TestExecute_NoProgressRegistry_NoPanic(t *testing.T) {
	t.Parallel()
	registry := infraexec.NewRegistry()
	registry.Register("http", &stubRunner{
		result: domexec.Result{
			Status:    domanalytics.RunStatusCompleted,
			SLAPassed: 1,
			Routes:    []domexec.RouteResult{{Method: "GET", Path: "/ok", Requests: 1}},
		},
	})
	runner := New(registry) // no progressRegistry

	plan := domexec.Plan{
		Kind: domexec.KindComposite,
		SubRuns: []domexec.SubRun{
			{Name: "s1", Kind: "http", TargetURL: "http://example.com", LoadValue: 1, DurationSeconds: 1, Routes: []domexec.RouteDefinition{{Method: "GET", Path: "/ok"}}},
		},
	}
	result, err := runner.Execute(context.Background(), plan)
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, result.Status)
}
