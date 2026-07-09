package composite
package composite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// stubRunner is a Runner that returns a pre-configured Result.
type stubRunner struct {
	result domexec.Result
	err    error
}

func (s *stubRunner) Execute(_ context.Context, _ domexec.Plan) (domexec.Result, error) {
	return s.result, s.err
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
	require.Len(t, merged.History, 3)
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
