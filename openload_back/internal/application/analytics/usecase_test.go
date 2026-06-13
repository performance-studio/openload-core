package analytics

import (
	"testing"

	domanalytics "openload-backend/internal/domain/analytics"
	infraexec "openload-backend/internal/infrastructure/execution"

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
