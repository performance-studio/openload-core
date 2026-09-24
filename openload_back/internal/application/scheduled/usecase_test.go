package scheduled

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	domproject "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type scheduledRepoStub struct {
	created       *domscheduled.ScheduledRun
	updated       *domscheduled.ScheduledRun
	byScheduledID map[string]*domscheduled.ScheduledRun
	listResult    []domscheduled.ScheduledRun
	createErr     error
	updateErr     error
}

func (s *scheduledRepoStub) Create(_ context.Context, sr *domscheduled.ScheduledRun) error {
	copyRun := *sr
	s.created = &copyRun
	return s.createErr
}

func (s *scheduledRepoStub) GetByID(_ context.Context, _ uint) (*domscheduled.ScheduledRun, error) {
	return nil, nil
}

func (s *scheduledRepoStub) GetByScheduledRunID(_ context.Context, scheduledRunID string) (*domscheduled.ScheduledRun, error) {
	if s.byScheduledID == nil {
		return nil, nil
	}
	return s.byScheduledID[scheduledRunID], nil
}

func (s *scheduledRepoStub) List(_ context.Context, _ *domscheduled.ListFilter) ([]domscheduled.ScheduledRun, error) {
	return append([]domscheduled.ScheduledRun(nil), s.listResult...), nil
}

func (s *scheduledRepoStub) ListActive(_ context.Context) ([]domscheduled.ScheduledRun, error) {
	return nil, nil
}

func (s *scheduledRepoStub) Update(_ context.Context, sr *domscheduled.ScheduledRun) error {
	copyRun := *sr
	s.updated = &copyRun
	return s.updateErr
}

func (s *scheduledRepoStub) Delete(_ context.Context, _ uint) error { return nil }

func (s *scheduledRepoStub) Toggle(_ context.Context, _ uint, _ bool, _ *time.Time) error { return nil }

func (s *scheduledRepoStub) UpdateTimestamps(_ context.Context, _ uint, _, _ time.Time) error { return nil }

func (s *scheduledRepoStub) CountScheduledRuns(_ bool) (int64, error) { return 0, nil }

type projectRepoStub struct{}

func (projectRepoStub) ListProjects() ([]domproject.Project, error) { return nil, nil }

func (projectRepoStub) ListProjectsPaginated(_ int, _ int) ([]domproject.Project, int64, error) {
	return nil, 0, nil
}

func (projectRepoStub) GetProject(_ string) (*domproject.Project, error) { return nil, nil }

func (projectRepoStub) CreateProject(_ *domproject.Project) error { return nil }

func (projectRepoStub) UpdateProject(_ string, _ *domproject.Project) (*domproject.Project, error) {
	return nil, nil
}

func (projectRepoStub) DeleteProject(_ string) error { return nil }

func (projectRepoStub) ListServices(_ uint) ([]domproject.Service, error) { return nil, nil }

func (projectRepoStub) ListServicesPaginated(_ uint, _ int, _ int) ([]domproject.Service, int64, error) {
	return nil, 0, nil
}

func (projectRepoStub) GetService(_ uint, _ string) (*domproject.Service, error) { return nil, nil }

func (projectRepoStub) CreateService(_ *domproject.Service) error { return nil }

func (projectRepoStub) UpdateService(_ uint, _ string, _ *domproject.Service) (*domproject.Service, error) {
	return nil, nil
}

func (projectRepoStub) DeleteService(_ uint, _ string) error { return nil }

func newScheduledUseCaseForTest(repo domscheduled.Repository) *UseCase {
	return NewUseCase(repo, projectRepoStub{}, nil)
}

func TestBuildConfigJSON_ValidRoutes(t *testing.T) {
	t.Parallel()

	routes := json.RawMessage(`[{"method":"GET","path":"/health"}]`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, routes, nil, nil, nil, nil, "", "")
	require.NoError(t, err, "expected no error for valid routes")
}

func TestBuildConfigJSON_InvalidRoutes_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidRoutes := json.RawMessage(`not valid json`)
	_, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, invalidRoutes, nil, nil, nil, nil, "", "")
	require.Error(t, err, "expected error for invalid routes JSON")
}

func TestBuildConfigJSON_InvalidScenarios_ReturnsError(t *testing.T) {
	t.Parallel()

	invalidScenarios := json.RawMessage(`{bad json}`)
	_, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, invalidScenarios, nil, nil, nil, "", "")
	require.Error(t, err, "expected error for invalid scenarios JSON")
}

func TestBuildConfigJSON_NoRoutesOrScenarios(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("http", "test", "http://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 0, nil, nil, nil, nil, nil, "", "")
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	assert.NotContains(t, m, "routes", "routes key should be absent when routes is nil")
}

func TestBuildConfigJSON_WSFailurePercentage_Included(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON("websocket", "test", "ws://example.com", "smoke", "workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10}, "proj", "svc", 20, nil, nil, nil, nil, nil, "", "")
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	require.Contains(t, m, "ws_failure_percentage", "ws_failure_percentage key missing")
	assert.Equal(t, float64(20), m["ws_failure_percentage"])
}

func TestBuildConfigJSON_GlobalHooksAndSubRuns_Included(t *testing.T) {
	t.Parallel()

	globalPreHook := json.RawMessage(`{"target_url":"http://seed.example.com","routes":[{"method":"POST","path":"/seed","weight":1}]}`)
	globalPostHook := json.RawMessage(`{"target_url":"http://cleanup.example.com","routes":[{"method":"DELETE","path":"/cleanup","weight":1}]}`)
	subRuns := json.RawMessage(`[{"name":"ws","kind":"websocket","target_url":"ws://example.com","load_shape":{"load_value":1,"duration_seconds":10},"routes":[{"method":"WS","path":"/ws","weight":1}]}]`)

	data, err := buildConfigJSON(
		"composite",
		"test",
		"http://example.com",
		"smoke",
		"workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		"proj",
		"svc",
		0,
		nil,
		nil,
		globalPreHook,
		globalPostHook,
		subRuns,
		"",
		"",
	)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	require.Contains(t, m, "global_pre_hook")
	require.Contains(t, m, "global_post_hook")
	require.Contains(t, m, "sub_runs")
}

func TestEntityToResponse_PreservesGlobalHooksAndSubRuns(t *testing.T) {
	t.Parallel()

	sr := &domscheduled.ScheduledRun{
		ScheduledRunID: "sched_1",
		Name:           "scheduled composite",
		Kind:           "composite",
		ConfigJSON:     `{"global_pre_hook":{"target_url":"http://seed.example.com","routes":[{"method":"POST","path":"/seed","weight":1}]},"global_post_hook":{"target_url":"http://cleanup.example.com","routes":[{"method":"DELETE","path":"/cleanup","weight":1}]},"sub_runs":[{"name":"ws","kind":"websocket","routes":[{"method":"WS","path":"/ws","weight":1}]}],"ws_failure_percentage":9}`,
	}

	resp := entityToResponse(sr)
	require.NotNil(t, resp)
	require.NotEmpty(t, resp.GlobalPreHook)
	require.NotEmpty(t, resp.GlobalPostHook)
	require.Len(t, resp.SubRuns, 1)
	assert.Equal(t, 9, resp.WebSocketFailurePercentage)
	assert.Equal(t, "http://seed.example.com", resp.GlobalPreHook["target_url"])
	assert.Equal(t, "ws", resp.SubRuns[0]["name"])
}

func TestBuildConfigJSON_DatasetID_Included(t *testing.T) {
	t.Parallel()

	data, err := buildConfigJSON(
		"http",
		"test",
		"http://example.com",
		"smoke",
		"workers",
		LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		"proj",
		"svc",
		0,
		nil,
		nil,
		nil,
		nil,
		nil,
		"dataset-1",
		"",
	)
	require.NoError(t, err)

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m), "output is not valid JSON")
	assert.Equal(t, "dataset-1", m["dataset_id"])
}

func TestEntityToResponse_PreservesDatasetID(t *testing.T) {
	t.Parallel()

	sr := &domscheduled.ScheduledRun{
		ScheduledRunID: "sched_3",
		Name:           "scheduled dataset",
		Kind:           "http",
		ConfigJSON:     `{"dataset_id":"dataset-1"}`,
	}

	resp := entityToResponse(sr)
	require.NotNil(t, resp)
	assert.Equal(t, "dataset-1", resp.DatasetID)
}

func TestEntityToResponse_PreservesLoadShape(t *testing.T) {
	t.Parallel()

	sr := &domscheduled.ScheduledRun{
		ScheduledRunID: "sched_2",
		Name:           "scheduled warmup",
		Kind:           "http",
		ConfigJSON:     `{"load_shape":{"load_value":10,"ramp_up_seconds":5,"duration_seconds":60,"warmup_duration_seconds":15,"warmup_workers":2}}`,
	}

	resp := entityToResponse(sr)
	require.NotNil(t, resp)
	assert.Equal(t, float64(15), resp.LoadShape["warmup_duration_seconds"])
	assert.Equal(t, float64(2), resp.LoadShape["warmup_workers"])
}

func TestCreateScheduledRun_InvalidLoadMode_Rejected(t *testing.T) {
	t.Parallel()

	repo := &scheduledRepoStub{}
	uc := newScheduledUseCaseForTest(repo)

	_, err := uc.CreateScheduledRun(context.Background(), &CreateScheduledRunRequest{
		Name:           "bad",
		Kind:           "http",
		TargetURL:      "http://example.com",
		LoadProfile:    "smoke",
		LoadMode:       "burst",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
		CronExpression: "0 * * * *",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load_mode")
	assert.Nil(t, repo.created)
}

func TestCreateScheduledRun_CompositeWithoutSubRuns_Rejected(t *testing.T) {
	t.Parallel()

	repo := &scheduledRepoStub{}
	uc := newScheduledUseCaseForTest(repo)

	_, err := uc.CreateScheduledRun(context.Background(), &CreateScheduledRunRequest{
		Name:           "bad composite",
		Kind:           "composite",
		TargetURL:      "http://example.com",
		LoadProfile:    "smoke",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		CronExpression: "0 * * * *",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub_runs")
	assert.Nil(t, repo.created)
}

func TestCreateScheduledRun_DuplicateCronRejected(t *testing.T) {
	t.Parallel()

	repo := &scheduledRepoStub{listResult: []domscheduled.ScheduledRun{{ID: 1, CronExpression: "0 * * * *"}}}
	uc := newScheduledUseCaseForTest(repo)

	_, err := uc.CreateScheduledRun(context.Background(), &CreateScheduledRunRequest{
		Name:           "duplicate",
		Kind:           "http",
		TargetURL:      "http://example.com",
		LoadProfile:    "smoke",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
		CronExpression: "0 * * * *",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
	assert.Nil(t, repo.created)
}

func TestUpdateScheduledRun_DuplicateCronRejected(t *testing.T) {
	t.Parallel()

	repo := &scheduledRepoStub{
		byScheduledID: map[string]*domscheduled.ScheduledRun{
			"sched_current": {ID: 1, ScheduledRunID: "sched_current", Kind: "http", DurationSeconds: 60, CronExpression: "5 * * * *"},
		},
		listResult: []domscheduled.ScheduledRun{
			{ID: 1, ScheduledRunID: "sched_current", CronExpression: "5 * * * *"},
			{ID: 2, ScheduledRunID: "sched_other", CronExpression: "0 * * * *"},
		},
	}
	uc := newScheduledUseCaseForTest(repo)

	_, err := uc.UpdateScheduledRun(context.Background(), "sched_current", &UpdateScheduledRunRequest{
		Name:           "updated",
		TargetURL:      "http://example.com",
		LoadProfile:    "smoke",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
		CronExpression: "0 * * * *",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
	assert.Nil(t, repo.updated)
}

func TestUpdateScheduledRun_CompositeWithoutSubRunsRejected(t *testing.T) {
	t.Parallel()

	repo := &scheduledRepoStub{
		byScheduledID: map[string]*domscheduled.ScheduledRun{
			"sched_composite": {ID: 1, ScheduledRunID: "sched_composite", Kind: "composite", DurationSeconds: 60, CronExpression: "0 * * * *"},
		},
	}
	uc := newScheduledUseCaseForTest(repo)

	_, err := uc.UpdateScheduledRun(context.Background(), "sched_composite", &UpdateScheduledRunRequest{
		Name:           "updated",
		TargetURL:      "http://example.com",
		LoadProfile:    "smoke",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		CronExpression: "0 * * * *",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub_runs")
	assert.Nil(t, repo.updated)
}
