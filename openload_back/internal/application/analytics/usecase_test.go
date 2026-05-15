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

func (s *analyticsRepoStub) ListRunsByIDs(runIDs []string) ([]domanalytics.Run, error) {
	return nil, nil
}

func (s *analyticsRepoStub) ListRunIDsInRange(fromID, toID string) ([]string, error) {
	return nil, nil
}

func (s *analyticsRepoStub) GetRequestStatsByPrimaryIDs(primaryIDs []uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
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

func (s *analyticsRepoStub) DeleteRun(runID string) error {
	return nil
}

func (s *analyticsRepoStub) GetRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	return nil, nil
}

func (s *analyticsRepoStub) ListRunsPaginated(filter domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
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

func (s *timeSeriesRepoStub) HasHistoryBatch(runIDs []string) (map[string]bool, error) {
	result := make(map[string]bool)
	for _, id := range runIDs {
		result[id] = false
	}
	return result, nil
}

func (s *timeSeriesRepoStub) CreateErrorEvents(runID string, events []domanalytics.ErrorEvent) error {
	return nil
}

func (s *timeSeriesRepoStub) GetRunErrorEvents(runID string) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}

func (s *timeSeriesRepoStub) GetRunErrorEventsPaginated(runID string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}

func (s *timeSeriesRepoStub) GetRunErrorEventsCount(runID string) (int, error) {
	return 0, nil
}

func (s *timeSeriesRepoStub) DeleteRunData(runID string) error {
	return nil
}

func TestCreateRunDraft(t *testing.T) {
	t.Parallel()

	repo := &analyticsRepoStub{}
	tsRepo := &timeSeriesRepoStub{}
	runners := infraexec.NewRegistry()
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil)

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
	contextManager := infraexec.NewRunContextManager()
	progressRegistry := infraexec.NewProgressRegistry()
	usecase := New(repo, tsRepo, runners, contextManager, progressRegistry, nil)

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
	if err == nil {
		t.Fatal("expected validation error")
	}

	errMsg := err.Error()
	if errMsg != "target_url must be an absolute URL" {
		t.Fatalf("validation error = %q", errMsg)
	}
}
