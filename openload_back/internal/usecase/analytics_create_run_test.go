package usecase

import (
	"strings"
	"testing"

	"openload-backend/internal/entity"
)

type analyticsRepoStub struct {
	createdRun *entity.Run
}

func (s *analyticsRepoStub) ListRuns() ([]entity.Run, error) {
	return nil, nil
}

func (s *analyticsRepoStub) GetRun(runID string) (*entity.Run, error) {
	return nil, nil
}

func (s *analyticsRepoStub) GetRunRequestStats(
	runID string,
) ([]entity.RequestStat, error) {
	return nil, nil
}

func (s *analyticsRepoStub) CreateRun(run *entity.Run) error {
	s.createdRun = run
	return nil
}

func (s *analyticsRepoStub) UpdateRun(run *entity.Run) error {
	s.createdRun = run
	return nil
}

func (s *analyticsRepoStub) CreateRequestStats(stats []entity.RequestStat) error {
	return nil
}

func (s *analyticsRepoStub) CountRuns() (int64, error) {
	return 0, nil
}

type timeSeriesRepoStub struct {
}

func (s *timeSeriesRepoStub) GetRunHistory(
	runID string,
) ([]entity.HistoryData, error) {
	return nil, nil
}

func (s *timeSeriesRepoStub) HasHistory(runID string) (bool, error) {
	return false, nil
}

func (s *timeSeriesRepoStub) CreateHistory(runID string, history []entity.HistoryData) error {
	return nil
}

func TestCreateRunDraft(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	usecase := NewAnalytics(repo, tsRepo)

	request := entity.CreateRunRequest{
		Name:        "Checkout smoke",
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "smoke",
		LoadShape: entity.LoadShapeRequest{
			Workers:         1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []entity.RouteDefinitionRequest{
			{
				Method:      "GET",
				Path:        "/v1/health",
				Headers:     map[string]any{"x-test": "true"},
				QueryParams: map[string]any{"region": "ru"},
				BodyPayload: map[string]any{},
				Weight:      100,
				SuccessCriteria: entity.RouteSuccessCriteriaRequest{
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

	if run.Status != entity.RunStatusQueued {
		t.Fatalf("run status = %q, want %q", run.Status, entity.RunStatusQueued)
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
	usecase := NewAnalytics(repo, tsRepo)

	request := entity.CreateRunRequest{
		Kind:      "http",
		TargetURL: "api.example.com",
		LoadShape: entity.LoadShapeRequest{
			Workers:         1,
			RampUpSeconds:   10,
			DurationSeconds: 60,
		},
		Routes: []entity.RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/v1/health",
				Weight: 100,
				SuccessCriteria: entity.RouteSuccessCriteriaRequest{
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

	validationErr, ok := err.(entity.ValidationError)
	if !ok {
		t.Fatalf("expected ValidationError, got %T", err)
	}

	if validationErr.Detail != "target_url must be an absolute URL" {
		t.Fatalf("validation detail = %q", validationErr.Detail)
	}
}
