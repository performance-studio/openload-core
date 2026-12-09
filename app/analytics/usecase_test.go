package analytics

import (
	"context"
	"errors"
	"strings"
	"testing"

	infraexec "openload-backend/adapters/execution"
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateRunDraft(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil, domanalytics.NoopArchiver{})

	request := CreateRunRequest{
		Name:        "Checkout smoke",
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "smoke",
		LoadMode:    "workers",
		LoadShape: LoadShapeRequest{
			LoadValue:       1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []RouteDefinitionRequest{
			{
				Method:      "GET",
				Path:        "/v1/health",
				Headers:     map[string]any{"x-test": "true"},
				QueryParams: map[string]any{"region": "ru"},
				BodyPayload: map[string]any{},
				Weight:      100,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       199,
				},
			},
		},
	}

	run, err := usecase.CreateRunDraft(request, nil)
	require.NoError(t, err, "CreateRunDraft returned error")
	require.NotNil(t, repo.createdRun, "expected run to be persisted")
	assert.Equal(t, domanalytics.RunStatusQueued, run.Status)
	assert.Equal(t, request.TargetURL, repo.createdRun.TargetURL)
	assert.Contains(t, repo.createdRun.ConfigJSON, "v1/health")
	assert.NotEmpty(t, run.RunID, "expected generated run ID")
}

func TestCreateRunDraftRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil, domanalytics.NoopArchiver{})

	request := CreateRunRequest{
		Kind:      "http",
		TargetURL: "api.example.com",
		LoadMode:  "workers",
		LoadShape: LoadShapeRequest{
			LoadValue:       1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       199,
				},
			},
		},
	}

	_, err := usecase.CreateRunDraft(request, nil)
	require.Error(t, err, "expected validation error")
	assert.Equal(t, "target_url must be an absolute URL", err.Error())
}

func TestCreateRunDraft_CompositeStoresTotalDuration(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil, domanalytics.NoopArchiver{})

	request := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{Name: "ws", Kind: domexec.KindWebSocket, TargetURL: "ws://example.com", LoadMode: domexec.LoadModeWorkers, LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 30}, Routes: []RouteDefinitionRequest{{Method: "GET", Path: "/ws", Weight: 1}}},
			{Name: "http", Kind: domexec.KindHTTP, TargetURL: "http://example.com", LoadMode: domexec.LoadModeWorkers, StartAfterSeconds: 15, LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 40}, Routes: []RouteDefinitionRequest{{Method: "GET", Path: "/health", Weight: 1, SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 100}}}},
		},
	}

	run, err := usecase.CreateRunDraft(request, nil)
	require.NoError(t, err)
	require.NotNil(t, run)
	require.NotNil(t, repo.createdRun)
	assert.Equal(t, 55, repo.createdRun.DurationSeconds)
}

func TestCreateRunDraft_PersistsDescription(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil, domanalytics.NoopArchiver{})

	request := CreateRunRequest{
		Name:        "Checkout smoke",
		Description: "  Smoke test for checkout flow  ",
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "smoke",
		LoadMode:    "workers",
		LoadShape: LoadShapeRequest{
			LoadValue:       1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       199,
				},
			},
		},
	}

	run, err := usecase.CreateRunDraft(request, nil)
	require.NoError(t, err)
	require.NotNil(t, repo.createdRun, "expected run to be persisted")
	assert.Equal(t, "Smoke test for checkout flow", run.Description, "description should be trimmed")
	assert.Equal(t, "Smoke test for checkout flow", repo.createdRun.Description)
	assert.Contains(t, repo.createdRun.ConfigJSON, "Smoke test for checkout flow")
}

func TestCreateRunDraft_DescriptionWithinLimit_Accepted(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil, domanalytics.NoopArchiver{})

	request := CreateRunRequest{
		Name:        "Checkout smoke",
		Description: strings.Repeat("a", domanalytics.MaxDescriptionLength),
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "smoke",
		LoadMode:    "workers",
		LoadShape: LoadShapeRequest{
			LoadValue:       1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       199,
				},
			},
		},
	}

	_, err := usecase.CreateRunDraft(request, nil)
	require.NoError(t, err, "description at exactly the limit should be accepted")
}

func TestValidateCreateRunRequest_DescriptionTooLong_Rejected(t *testing.T) {
	t.Parallel()

	request := CreateRunRequest{
		Name:        "Checkout smoke",
		Description: strings.Repeat("a", domanalytics.MaxDescriptionLength+1),
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "smoke",
		LoadMode:    "workers",
		LoadShape: LoadShapeRequest{
			LoadValue:       1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       199,
				},
			},
		},
	}

	err := validateCreateRunRequest(request)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "description must be at most")
}

func TestNormalizeRunStatus_CaseInsensitive(t *testing.T) {
	t.Parallel()

	cases := []struct {
		input string
		want  string
	}{
		{"running", "running"},
		{"RUNNING", "RUNNING"},
		{"completed", "completed"},
		{"", domanalytics.RunStatusQueued},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			run := &domanalytics.Run{Status: tc.input}
			normalizeRunStatus(run)
			assert.Equal(t, tc.want, run.Status)
		})
	}
}

func TestGetRunProgress_LowercaseRunningStatus(t *testing.T) {
	t.Parallel()

	repo := &runningStatusRepoStub{status: domanalytics.RunStatusRunning}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil, domanalytics.NoopArchiver{})

	progress, err := usecase.GetRunProgress("test-run-id")
	require.NoError(t, err, "GetRunProgress returned error")
	assert.Equal(t, domanalytics.RunStatusRunning, progress.Status)
}

// ── calcTotalDuration ────────────────────────────────────────────────────────

func TestCalcTotalDuration_NonComposite_UsesLoadShape(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: "http",
		LoadShape: LoadShapeRequest{
			DurationSeconds:   60,
			WarmupDurationSec: 10,
		},
	}
	assert.Equal(t, 70, calcTotalDuration(req))
}

func TestCalcTotalDuration_GRPCIncludesRampUp(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindGRPC,
		LoadShape: LoadShapeRequest{
			DurationSeconds: 30,
			RampUpSeconds:   20,
		},
	}
	assert.Equal(t, 50, calcTotalDuration(req))
}

func TestCalcTotalDuration_Composite_MaxEndTime(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{StartAfterSeconds: 0, LoadShape: LoadShapeRequest{DurationSeconds: 180}},
			{StartAfterSeconds: 25, LoadShape: LoadShapeRequest{DurationSeconds: 155}},
		},
	}
	// sub-run 1: 0+180=180; sub-run 2: 25+155=180 → max=180
	assert.Equal(t, 180, calcTotalDuration(req))
}

func TestCalcTotalDuration_Composite_StaggeredLongest(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{StartAfterSeconds: 0, LoadShape: LoadShapeRequest{DurationSeconds: 60}},
			{StartAfterSeconds: 30, LoadShape: LoadShapeRequest{DurationSeconds: 120}}, // ends at 150
		},
	}
	assert.Equal(t, 150, calcTotalDuration(req))
}

func TestCalcTotalDuration_Composite_GRPCIncludesRampUp(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{Kind: domexec.KindHTTP, LoadShape: LoadShapeRequest{DurationSeconds: 180}},
			{Kind: domexec.KindGRPC, StartAfterSeconds: 25, LoadShape: LoadShapeRequest{DurationSeconds: 130, RampUpSeconds: 30}},
		},
	}
	assert.Equal(t, 185, calcTotalDuration(req))
}

func TestCalcTotalDuration_Composite_EmptySubRuns_Fallback(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind:    domexec.KindComposite,
		SubRuns: nil,
	}
	assert.Equal(t, 60, calcTotalDuration(req))
}

func TestGRPCRouteTimeoutSec(t *testing.T) {
	t.Parallel()
	plan := domexec.Plan{Routes: []domexec.RouteDefinition{{TimeoutMS: 1500}}}
	assert.Equal(t, 2, grpcRouteTimeoutSec(CreateRunRequest{Kind: domexec.KindGRPC}, plan))
	assert.Zero(t, grpcRouteTimeoutSec(CreateRunRequest{Kind: domexec.KindHTTP}, plan))
}

func TestGRPCRouteTimeoutSec_CompositeUsesLongestGRPCRoute(t *testing.T) {
	t.Parallel()
	request := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{Kind: domexec.KindHTTP},
			{Kind: domexec.KindGRPC},
			{Kind: domexec.KindGRPC},
		},
	}
	plan := domexec.Plan{SubRuns: []domexec.SubRun{
		{Routes: []domexec.RouteDefinition{{TimeoutMS: 1000}}},
		{Routes: []domexec.RouteDefinition{{TimeoutMS: 2500}}},
		{Routes: []domexec.RouteDefinition{{TimeoutMS: 5000}}},
	}}
	assert.Equal(t, 5, grpcRouteTimeoutSec(request, plan))
}

// ── buildGlobalHook ──────────────────────────────────────────────────────────

func TestBuildGlobalHook_ValidHook(t *testing.T) {
	t.Parallel()
	req := GlobalHookRequest{
		TargetURL:      "http://seed.example.com",
		TimeoutSeconds: 300,
		RetryCount:     1,
		AbortOnFailure: true,
		Routes: []RouteDefinitionRequest{
			{
				Method: "POST",
				Path:   "/api/seed",
				Weight: 1,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       5000,
				},
				Extractors: []ExtractorRequest{
					{Source: "body", Rule: "$.chat_ids", VarName: "chat_ids"},
				},
			},
		},
	}

	hook, err := buildGlobalHook(req)
	require.NoError(t, err)
	assert.Equal(t, "http://seed.example.com", hook.TargetURL)
	assert.Equal(t, 300, hook.TimeoutSeconds)
	assert.Equal(t, 1, hook.RetryCount)
	assert.True(t, hook.AbortOnFailure)
	require.Len(t, hook.Routes, 1)
	assert.Equal(t, "POST", hook.Routes[0].Method)
	assert.Equal(t, "/api/seed", hook.Routes[0].Path)
}

func TestBuildGlobalHook_EmptyRoutes(t *testing.T) {
	t.Parallel()
	req := GlobalHookRequest{
		TargetURL: "http://example.com",
		Routes:    nil,
	}
	hook, err := buildGlobalHook(req)
	require.NoError(t, err)
	assert.Empty(t, hook.Routes)
}

func TestBuildExecutionPlan_RejectsNegativeTimingAndConcurrency(t *testing.T) {
	t.Parallel()
	uc := &Usecase{}

	// A negative ceiling would be silently clamped to 0 by the shard splitter
	// and a negative start offset would schedule a sub-run in the past; both
	// are caller bugs that must fail loudly instead.
	_, err := uc.buildExecutionPlan(CreateRunRequest{
		LoadShape: LoadShapeRequest{MaxConcurrency: -1},
	})
	require.ErrorContains(t, err, "max_concurrency")

	_, err = uc.buildExecutionPlan(CreateRunRequest{
		SubRuns: []SubRunRequest{{Name: "history", StartAfterSeconds: -5}},
	})
	require.ErrorContains(t, err, "start_after_seconds")

	_, err = uc.buildExecutionPlan(CreateRunRequest{
		SubRuns: []SubRunRequest{{Name: "history", LoadShape: LoadShapeRequest{MaxConcurrency: -3}}},
	})
	require.ErrorContains(t, err, "max_concurrency")
}

// stubRunnerFunc adapts a function to the Runner interface for the executeRun
// tests below.
type stubRunnerFunc func(ctx context.Context, plan domexec.Plan) (domexec.Result, error)

func (f stubRunnerFunc) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	return f(ctx, plan)
}

func TestExecuteRun_InvalidPlanMarksTheRunFailed(t *testing.T) {
	t.Parallel()

	usecase := New(&analyticsRepoStub{}, &timeSeriesRepoStub{}, infraexec.NewRegistry(),
		infraexec.NewRunContextManager(), infraexec.NewProgressRegistry(), nil, domanalytics.NoopArchiver{})

	run := &domanalytics.Run{RunID: "run-bad-plan", Status: domanalytics.RunStatusQueued}
	usecase.executeRun(run, CreateRunRequest{
		Kind:      "http",
		LoadShape: LoadShapeRequest{MaxConcurrency: -1, DurationSeconds: 30},
	})

	assert.Equal(t, domanalytics.RunStatusFailed, run.Status,
		"a plan that cannot be built must not leave the run RUNNING forever")
	assert.NotNil(t, run.EndedAt)
}

func TestExecuteRun_UserStopBeatsRunnerError(t *testing.T) {
	t.Parallel()

	runners := infraexec.NewRegistry()
	usecase := New(&analyticsRepoStub{}, &timeSeriesRepoStub{}, runners,
		infraexec.NewRunContextManager(), infraexec.NewProgressRegistry(), nil, domanalytics.NoopArchiver{})

	// The runner reports an error — as the distributed path does when a run is
	// stopped before its first shard reports — while the run context says the
	// user cancelled it. STOPPED must win: FAILED would blame the generator
	// for a decision the user made.
	runners.Register("http", stubRunnerFunc(func(_ context.Context, plan domexec.Plan) (domexec.Result, error) {
		usecase.contextManager.Cancel(plan.RunID)
		return domexec.Result{}, errors.New("no shard reported a result")
	}))

	run := &domanalytics.Run{RunID: "run-stopped", Status: domanalytics.RunStatusQueued}
	usecase.executeRun(run, CreateRunRequest{
		Kind:      "http",
		LoadShape: LoadShapeRequest{LoadValue: 10, DurationSeconds: 30},
		Routes:    []RouteDefinitionRequest{{Method: "GET", Path: "/x"}},
	})

	assert.Equal(t, domanalytics.RunStatusStopped, run.Status)
}

func TestBuildExecutionPlan_CompositeSubRunCarriesWarmupAndWSFields(t *testing.T) {
	t.Parallel()
	uc := &Usecase{}
	plan, err := uc.buildExecutionPlan(CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{{
			Name:      "ws-run",
			Kind:      domexec.KindWebSocket,
			TargetURL: "ws://example.com",
			LoadMode:  domexec.LoadModeWorkers,
			LoadShape: LoadShapeRequest{
				LoadValue:         10,
				RampUpSeconds:     5,
				DurationSeconds:   60,
				WarmupDurationSec: 15,
				WarmupWorkers:     2,
			},
			WebSocketFailurePercentage: 9,
			Routes: []RouteDefinitionRequest{{
				Method: "WS", Path: "/ws", Weight: 1,
				SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 5000},
			}},
		}},
	})
	require.NoError(t, err)
	require.Len(t, plan.SubRuns, 1)
	assert.Equal(t, 15, plan.SubRuns[0].WarmupDurationSec)
	assert.Equal(t, 2, plan.SubRuns[0].WarmupWorkers)
	assert.Equal(t, 9, plan.SubRuns[0].WebSocketFailurePercentage)
}

// ── validateCreateRunRequest — composite ─────────────────────────────────────

func TestValidateCreateRunRequest_CompositeKind_Accepted(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{
				Name:      "ws-run",
				Kind:      "websocket",
				TargetURL: "ws://example.com",
				LoadMode:  domexec.LoadModeWorkers,
				LoadShape: LoadShapeRequest{LoadValue: 10, DurationSeconds: 60},
				Routes:    []RouteDefinitionRequest{{Method: "WS", Path: "/ws", Weight: 1}},
			},
		},
	}
	err := validateCreateRunRequest(req)
	assert.NoError(t, err)
}

func TestValidateCreateRunRequest_Composite_NoSubRuns_Error(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind:    domexec.KindComposite,
		SubRuns: nil,
	}
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub_runs is required")
}

func TestValidateCreateRunRequest_Composite_InvalidSubRunKind(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{Name: "bad", Kind: "ftp", TargetURL: "ftp://x", LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 1}, Routes: []RouteDefinitionRequest{{Method: "GET", Path: "/", Weight: 1}}},
		},
	}
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub_runs[0].kind")
}

func TestValidateCreateRunRequest_Composite_SubRunMissingTargetURL(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{
			{Name: "no-url", Kind: "http", TargetURL: "", LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 1}, Routes: []RouteDefinitionRequest{{Method: "GET", Path: "/", Weight: 1}}},
		},
	}
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "target_url is required")
}

// ── validateCreateRunRequest — global hooks ──────────────────────────────────

func TestValidateCreateRunRequest_GlobalPreHook_MissingTargetURL(t *testing.T) {
	t.Parallel()
	req := buildValidRequest()
	req.GlobalPreHook = &GlobalHookRequest{
		TargetURL: "",
		Routes:    []RouteDefinitionRequest{{Method: "GET", Path: "/", Weight: 1, SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 100}}},
	}
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global_pre_hook.target_url is required")
}

func TestValidateCreateRunRequest_GlobalPreHook_NoRoutes(t *testing.T) {
	t.Parallel()
	req := buildValidRequest()
	req.GlobalPreHook = &GlobalHookRequest{
		TargetURL: "http://seed.example.com",
		Routes:    nil,
	}
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global_pre_hook.routes: at least one route is required")
}

func TestValidateCreateRunRequest_GlobalPostHook_NoRoutes(t *testing.T) {
	t.Parallel()
	req := buildValidRequest()
	req.GlobalPostHook = &GlobalHookRequest{
		TargetURL: "http://cleanup.example.com",
		Routes:    nil,
	}
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global_post_hook.routes: at least one route is required")
}

func TestValidateCreateRunRequest_ValidGlobalHooks(t *testing.T) {
	t.Parallel()
	req := buildValidRequest()
	req.GlobalPreHook = &GlobalHookRequest{
		TargetURL: "http://seed.example.com",
		Routes:    []RouteDefinitionRequest{{Method: "POST", Path: "/api/seed", Weight: 1, SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 5000}}},
	}
	req.GlobalPostHook = &GlobalHookRequest{
		TargetURL: "http://cleanup.example.com",
		Routes:    []RouteDefinitionRequest{{Method: "DELETE", Path: "/api/cleanup", Weight: 1, SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 204, P99LatencyMS: 5000}}},
	}
	err := validateCreateRunRequest(req)
	assert.NoError(t, err)
}

func TestValidateCreateRunRequest_InvalidKind_Rejected(t *testing.T) {
	t.Parallel()
	req := buildValidRequest()
	req.Kind = "graphql"
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kind must be one of")
}
