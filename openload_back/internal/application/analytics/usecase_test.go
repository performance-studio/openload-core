package analytics

import (
	"strings"
	"testing"

	domanalytics "openload-backend/internal/domain/analytics"
	infraexec "openload-backend/internal/infrastructure/execution"
)

type analyticsRepoStub struct {
	createdRun *domanalytics.Run
}

func (s *analyticsRepoStub) ListRuns() ([]domanalytics.Run, error) {
	return nil, nil
}

func (s *analyticsRepoStub) GetRun(runID string) (*domanalytics.Run, error) {
	return nil, nil
}

func (s *analyticsRepoStub) GetRunRequestStats(runID string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}

func (s *analyticsRepoStub) CreateRun(run *domanalytics.Run) error {
	s.createdRun = run
	return nil
}

func (s *analyticsRepoStub) UpdateRun(run *domanalytics.Run) error {
	s.createdRun = run
	return nil
}

func (s *analyticsRepoStub) CreateRequestStats(stats []domanalytics.RequestStat) error {
	return nil
}

func (s *analyticsRepoStub) CountRuns() (int64, error) {
	return 0, nil
}

type timeSeriesRepoStub struct {
}

func (s *timeSeriesRepoStub) GetRunHistory(runID string) ([]domanalytics.HistoryData, error) {
	return nil, nil
}

func (s *timeSeriesRepoStub) HasHistory(runID string) (bool, error) {
	return false, nil
}

func (s *timeSeriesRepoStub) CreateHistory(runID string, history []domanalytics.HistoryData) error {
	return nil
}

func TestCreateRunDraft(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	usecase := New(repo, tsRepo, runners)

	request := CreateRunRequest{
		Name:        "Checkout smoke",
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "smoke",
		LoadShape: LoadShapeRequest{
			Workers:         1,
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
					P95LatencyMS:       199,
				},
			},
		},
	}

	run, err := usecase.CreateRunDraft(request)
	if err != nil {
		t.Fatalf("CreateRunDraft returned error: %v", err)
	}

	if repo.createdRun == nil {
		t.Fatal("expected run to be persisted")
	}

	if run.Status != domanalytics.RunStatusQueued {
		t.Fatalf("run status = %q, want %q", run.Status, domanalytics.RunStatusQueued)
	}

	if repo.createdRun.TargetURL != request.TargetURL {
		t.Fatalf("target URL = %q, want %q", repo.createdRun.TargetURL, request.TargetURL)
	}

	if !strings.Contains(repo.createdRun.ConfigJSON, "v1/health") {
		t.Fatalf("config_json = %q, expected serialized route config", repo.createdRun.ConfigJSON)
	}

	if run.RunID == "" {
		t.Fatal("expected generated run ID")
	}
}

func TestCreateRunDraftRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	usecase := New(repo, tsRepo, runners)

	request := CreateRunRequest{
		Kind:      "http",
		TargetURL: "api.example.com",
		LoadShape: LoadShapeRequest{
			Workers:         1,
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
					P95LatencyMS:       199,
				},
			},
		},
	}

	_, err := usecase.CreateRunDraft(request)
	if err == nil {
		t.Fatal("expected validation error")
	}

	errMsg := err.Error()
	if errMsg != "target_url must be an absolute URL" {
		t.Fatalf("validation error = %q", errMsg)
	}
}
