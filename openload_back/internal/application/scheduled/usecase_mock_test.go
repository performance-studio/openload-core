package scheduled

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appanalytics "openload-backend/internal/application/analytics"
	domanalytics "openload-backend/internal/domain/analytics"
	domproject "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// -- mocks -------------------------------------------------------------------

type mockScheduledRepo struct{ mock.Mock }

func (m *mockScheduledRepo) Create(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return m.Called(ctx, sr).Error(0)
}
func (m *mockScheduledRepo) GetByID(ctx context.Context, id uint) (*domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, id)
	v, _ := args.Get(0).(*domscheduled.ScheduledRun)
	return v, args.Error(1)
}
func (m *mockScheduledRepo) GetByScheduledRunID(ctx context.Context, scheduledRunID string) (*domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, scheduledRunID)
	v, _ := args.Get(0).(*domscheduled.ScheduledRun)
	return v, args.Error(1)
}
func (m *mockScheduledRepo) List(ctx context.Context, filter *domscheduled.ListFilter) ([]domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, filter)
	return args.Get(0).([]domscheduled.ScheduledRun), args.Error(1)
}
func (m *mockScheduledRepo) ListActive(ctx context.Context) ([]domscheduled.ScheduledRun, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domscheduled.ScheduledRun), args.Error(1)
}
func (m *mockScheduledRepo) Update(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return m.Called(ctx, sr).Error(0)
}
func (m *mockScheduledRepo) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockScheduledRepo) Toggle(ctx context.Context, id uint, active bool, nextRunAt *time.Time) error {
	return m.Called(ctx, id, active, nextRunAt).Error(0)
}
func (m *mockScheduledRepo) UpdateTimestamps(ctx context.Context, id uint, lastRunAt, nextRunAt time.Time) error {
	return m.Called(ctx, id, lastRunAt, nextRunAt).Error(0)
}
func (m *mockScheduledRepo) CountScheduledRuns(onlyActive bool) (int64, error) {
	args := m.Called(onlyActive)
	return args.Get(0).(int64), args.Error(1)
}

type mockProjectRepo struct{ mock.Mock }

func (m *mockProjectRepo) ListProjects() ([]domproject.Project, error) {
	args := m.Called()
	return args.Get(0).([]domproject.Project), args.Error(1)
}
func (m *mockProjectRepo) ListProjectsPaginated(page, pageSize int) ([]domproject.Project, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]domproject.Project), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjectRepo) GetProject(iid string) (*domproject.Project, error) {
	args := m.Called(iid)
	v, _ := args.Get(0).(*domproject.Project)
	return v, args.Error(1)
}
func (m *mockProjectRepo) CreateProject(project *domproject.Project) error {
	return m.Called(project).Error(0)
}
func (m *mockProjectRepo) UpdateProject(iid string, updates *domproject.Project) (*domproject.Project, error) {
	args := m.Called(iid, updates)
	v, _ := args.Get(0).(*domproject.Project)
	return v, args.Error(1)
}
func (m *mockProjectRepo) DeleteProject(iid string) error {
	return m.Called(iid).Error(0)
}
func (m *mockProjectRepo) ListServices(projectID uint) ([]domproject.Service, error) {
	args := m.Called(projectID)
	return args.Get(0).([]domproject.Service), args.Error(1)
}
func (m *mockProjectRepo) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproject.Service, int64, error) {
	args := m.Called(projectID, page, pageSize)
	return args.Get(0).([]domproject.Service), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjectRepo) GetService(projectID uint, iid string) (*domproject.Service, error) {
	args := m.Called(projectID, iid)
	v, _ := args.Get(0).(*domproject.Service)
	return v, args.Error(1)
}
func (m *mockProjectRepo) CreateService(service *domproject.Service) error {
	return m.Called(service).Error(0)
}
func (m *mockProjectRepo) UpdateService(projectID uint, serviceIID string, updates *domproject.Service) (*domproject.Service, error) {
	args := m.Called(projectID, serviceIID, updates)
	v, _ := args.Get(0).(*domproject.Service)
	return v, args.Error(1)
}
func (m *mockProjectRepo) DeleteService(projectID uint, serviceIID string) error {
	return m.Called(projectID, serviceIID).Error(0)
}

// -- analytics stub repos (satisfy interface, return empty/nil always) -------

type analyticsRepoStub struct{}

func (s *analyticsRepoStub) ListRuns() ([]domanalytics.Run, error)        { return nil, nil }
func (s *analyticsRepoStub) ListRunsPaginated(f domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
}
func (s *analyticsRepoStub) GetRun(id string) (*domanalytics.Run, error) { return nil, nil }
func (s *analyticsRepoStub) ListRunsByIDs(ids []string) ([]domanalytics.Run, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsInRange(from, to string) ([]string, error) { return nil, nil }
func (s *analyticsRepoStub) GetRunRequestStats(id string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRequestStatsByPrimaryIDs(ids []uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
}
func (s *analyticsRepoStub) CreateRun(r *domanalytics.Run) error          { return nil }
func (s *analyticsRepoStub) UpdateRun(r *domanalytics.Run) error          { return nil }
func (s *analyticsRepoStub) CreateRequestStats([]domanalytics.RequestStat) error { return nil }
func (s *analyticsRepoStub) CountRuns() (int64, error)                    { return 0, nil }
func (s *analyticsRepoStub) CountRunsByStatus(string) (int64, error)      { return 0, nil }
func (s *analyticsRepoStub) DeleteRun(id string) error                    { return nil }
func (s *analyticsRepoStub) DeleteRunsByScheduledRunID(id string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRunsByScheduledRunIDPaginated(id string, _, _ int) ([]string, int, error) {
	return nil, 0, nil
}
func (s *analyticsRepoStub) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsForRetention(cutoff time.Time) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsForPurge(cutoff time.Time) ([]string, error) {
	return nil, nil
}

type analyticsTSRepoStub struct{}

func (s *analyticsTSRepoStub) GetRunHistory(id string) ([]domanalytics.HistoryData, error) {
	return nil, nil
}
func (s *analyticsTSRepoStub) HasHistory(id string) (bool, error)      { return false, nil }
func (s *analyticsTSRepoStub) HasHistoryBatch(ids []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (s *analyticsTSRepoStub) CreateHistory(id string, h []domanalytics.HistoryData) error {
	return nil
}
func (s *analyticsTSRepoStub) CreateErrorEvents(id string, e []domanalytics.ErrorEvent) error {
	return nil
}
func (s *analyticsTSRepoStub) GetRunErrorEvents(id string) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *analyticsTSRepoStub) GetRunErrorEventsPaginated(id string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *analyticsTSRepoStub) GetRunErrorEventsCount(id string) (int, error) { return 0, nil }
func (s *analyticsTSRepoStub) DeleteRunData(id string) error                  { return nil }
func (s *analyticsTSRepoStub) DeleteRunDataBatch(ids []string) error          { return nil }

func newAnalyticsUC() *appanalytics.Usecase {
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	return appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
}

// -- helpers -----------------------------------------------------------------

func newUseCase(schedRepo *mockScheduledRepo, projRepo *mockProjectRepo) *UseCase {
	return NewUseCase(schedRepo, projRepo, newAnalyticsUC())
}

var ctx = context.Background()

// -- GetScheduledRun ---------------------------------------------------------

func TestGetScheduledRun_NotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").Return((*domscheduled.ScheduledRun)(nil), nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.GetScheduledRun(ctx, "sched_miss")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestGetScheduledRun_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return((*domscheduled.ScheduledRun)(nil), errors.New("db error"))
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.GetScheduledRun(ctx, "sched_1")
	assert.Error(t, err)
}

func TestGetScheduledRun_Found_ReturnsResponse(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{
		ScheduledRunID: "sched_1",
		Name:           "My Schedule",
		CronExpression: "0 * * * *",
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	resp, err := uc.GetScheduledRun(ctx, "sched_1")
	require.NoError(t, err)
	assert.Equal(t, "sched_1", resp.ScheduledRunID)
	assert.Equal(t, "My Schedule", resp.Name)
}

// -- DeleteScheduledRunByID -------------------------------------------------

func TestDeleteScheduledRunByID_NotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").Return((*domscheduled.ScheduledRun)(nil), nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	err := uc.DeleteScheduledRunByID(ctx, "sched_miss")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestDeleteScheduledRunByID_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return((*domscheduled.ScheduledRun)(nil), errors.New("db error"))
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	err := uc.DeleteScheduledRunByID(ctx, "sched_1")
	assert.Error(t, err)
}

func TestDeleteScheduledRunByID_DeleteError_Propagates(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{ID: 5, ScheduledRunID: "sched_1"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	schedRepo.On("Delete", mock.Anything, uint(5)).Return(errors.New("delete failed"))
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	err := uc.DeleteScheduledRunByID(ctx, "sched_1")
	assert.Error(t, err)
}

func TestDeleteScheduledRunByID_Success(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{ID: 10, ScheduledRunID: "sched_2"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_2").Return(sr, nil)
	schedRepo.On("Delete", mock.Anything, uint(10)).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	err := uc.DeleteScheduledRunByID(ctx, "sched_2")
	require.NoError(t, err)
	schedRepo.AssertExpectations(t)
}

// -- ToggleScheduledRunByID -------------------------------------------------

func TestToggleScheduledRunByID_NotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").Return((*domscheduled.ScheduledRun)(nil), nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.ToggleScheduledRunByID(ctx, "sched_miss", true)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestToggleScheduledRunByID_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return((*domscheduled.ScheduledRun)(nil), errors.New("db error"))
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.ToggleScheduledRunByID(ctx, "sched_1", false)
	assert.Error(t, err)
}

func TestToggleScheduledRunByID_InvalidCron_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{ID: 99, ScheduledRunID: "sched_badcron", CronExpression: "not-a-cron"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_badcron").Return(sr, nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.ToggleScheduledRunByID(ctx, "sched_badcron", true)
	assert.Error(t, err)
	schedRepo.AssertNumberOfCalls(t, "Toggle", 0)
}

func TestToggleScheduledRunByID_Success_Activate(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{ID: 7, ScheduledRunID: "sched_3", CronExpression: "0 * * * *", IsActive: true}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_3").Return(sr, nil).Once()
	schedRepo.On("Toggle", mock.Anything, uint(7), true, mock.Anything).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	resp, err := uc.ToggleScheduledRunByID(ctx, "sched_3", true)
	require.NoError(t, err)
	assert.True(t, resp.IsActive)
	schedRepo.AssertExpectations(t)
}

func TestToggleScheduledRunByID_Success_Deactivate(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{ID: 8, ScheduledRunID: "sched_4", IsActive: false}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_4").Return(sr, nil).Once()
	schedRepo.On("Toggle", mock.Anything, uint(8), false, mock.Anything).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	resp, err := uc.ToggleScheduledRunByID(ctx, "sched_4", false)
	require.NoError(t, err)
	assert.False(t, resp.IsActive)
}

func TestToggleScheduledRunByID_ToggleError_Propagates(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{ID: 9, ScheduledRunID: "sched_5", CronExpression: "0 * * * *"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_5").Return(sr, nil)
	schedRepo.On("Toggle", mock.Anything, uint(9), true, mock.Anything).Return(errors.New("toggle failed"))
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.ToggleScheduledRunByID(ctx, "sched_5", true)
	assert.Error(t, err)
}

// -- DeleteScheduledRun (by DB ID) ------------------------------------------

func TestDeleteScheduledRun_DelegatesToRepo(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("Delete", mock.Anything, uint(5)).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	require.NoError(t, uc.DeleteScheduledRun(ctx, 5))
	schedRepo.AssertExpectations(t)
}

// -- CreateScheduledRun -----------------------------------------------------

func TestCreateScheduledRun_MissingCron_ReturnsError(t *testing.T) {
	t.Parallel()
	uc := newUseCase(&mockScheduledRepo{}, &mockProjectRepo{})
	req := &CreateScheduledRunRequest{} // no cron expression
	_, err := uc.CreateScheduledRun(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cron_expression is required")
}

func TestCreateScheduledRun_InvalidCronExpression_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &CreateScheduledRunRequest{
		CronExpression: "not a cron",
		Name:           "Test",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	_, err := uc.CreateScheduledRun(ctx, req)
	assert.Error(t, err)
}

func TestCreateScheduledRun_DuplicateCronExpression_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	existing := []domscheduled.ScheduledRun{{CronExpression: "0 * * * *"}}
	schedRepo.On("List", mock.Anything, mock.Anything).Return(existing, nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &CreateScheduledRunRequest{
		CronExpression: "0 * * * *",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	_, err := uc.CreateScheduledRun(ctx, req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestCreateScheduledRun_Success(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)
	schedRepo.On("Create", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &CreateScheduledRunRequest{
		Name:           "My Schedule",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		CronExpression: "0 * * * *",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 60},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	resp, err := uc.CreateScheduledRun(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.NotEmpty(t, resp.ScheduledRunID)
	schedRepo.AssertExpectations(t)
}

// -- ListScheduledRuns -------------------------------------------------------

func TestListScheduledRuns_NoFilter_ListsAll(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	srs := []domscheduled.ScheduledRun{
		{ScheduledRunID: "sched_1"},
		{ScheduledRunID: "sched_2"},
	}
	schedRepo.On("List", mock.Anything, mock.Anything).Return(srs, nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &ListScheduledRunsRequest{Limit: 10}
	resp, err := uc.ListScheduledRuns(ctx, req)
	require.NoError(t, err)
	assert.Len(t, resp, 2)
}

func TestListScheduledRuns_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{}, errors.New("db error"))
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &ListScheduledRunsRequest{}
	_, err := uc.ListScheduledRuns(ctx, req)
	assert.Error(t, err)
}

func TestListScheduledRuns_WithProjectIID_FiltersToProject(t *testing.T) {
	t.Parallel()
	projRepo := &mockProjectRepo{}
	projID := uint(1)
	serviceID := uint(2)
	proj := &domproject.Project{ID: projID, IID: "proj_1", Services: []domproject.Service{{ID: serviceID, IID: "svc_1"}}}
	projRepo.On("GetProject", "proj_1").Return(proj, nil)

	schedRepo := &mockScheduledRepo{}
	schedRepo.On("List", mock.Anything, mock.MatchedBy(func(f *domscheduled.ListFilter) bool {
		return f.ProjectID != nil && *f.ProjectID == projID
	})).Return([]domscheduled.ScheduledRun{{ScheduledRunID: "sched_1"}}, nil)

	uc := newUseCase(schedRepo, projRepo)
	req := &ListScheduledRunsRequest{ProjectIID: "proj_1"}
	resp, err := uc.ListScheduledRuns(ctx, req)
	require.NoError(t, err)
	assert.Len(t, resp, 1)
}

func TestListScheduledRuns_ServiceIIDOutsideProject_ReturnsError(t *testing.T) {
	t.Parallel()
	projRepo := &mockProjectRepo{}
	projID := uint(1)
	proj := &domproject.Project{ID: projID, IID: "proj_1", Services: []domproject.Service{{ID: 2, IID: "svc_1"}}}
	projRepo.On("GetProject", "proj_1").Return(proj, nil)

	uc := newUseCase(&mockScheduledRepo{}, projRepo)
	req := &ListScheduledRunsRequest{ProjectIID: "proj_1", ServiceIID: "svc_missing"}
	_, err := uc.ListScheduledRuns(ctx, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "service not found in project")
}

func TestListScheduledRuns_WithInvalidProjectIID_ReturnsError(t *testing.T) {
	t.Parallel()
	projRepo := &mockProjectRepo{}
	projRepo.On("GetProject", "bad_proj").Return((*domproject.Project)(nil), errors.New("not found"))

	uc := newUseCase(&mockScheduledRepo{}, projRepo)
	req := &ListScheduledRunsRequest{ProjectIID: "bad_proj"}
	_, err := uc.ListScheduledRuns(ctx, req)
	assert.Error(t, err)
}

// -- UpdateScheduledRun -----------------------------------------------------

func TestUpdateScheduledRun_MissingCron_ReturnsError(t *testing.T) {
	t.Parallel()
	uc := newUseCase(&mockScheduledRepo{}, &mockProjectRepo{})
	req := &UpdateScheduledRunRequest{} // no cron
	_, err := uc.UpdateScheduledRun(ctx, "sched_1", req)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cron_expression is required")
}

func TestUpdateScheduledRun_NotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").Return((*domscheduled.ScheduledRun)(nil), nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &UpdateScheduledRunRequest{
		CronExpression: "0 * * * *",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	_, err := uc.UpdateScheduledRun(ctx, "sched_miss", req)
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestUpdateScheduledRun_Success_SameCron(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	existing := &domscheduled.ScheduledRun{
		ID:             3,
		ScheduledRunID: "sched_5",
		CronExpression: "0 * * * *",
		Kind:           "http",
		TargetURL:      "http://example.com",
		IsActive:       true,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_5").Return(existing, nil)
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{*existing}, nil)
	schedRepo.On("Update", mock.Anything, mock.MatchedBy(func(sr *domscheduled.ScheduledRun) bool {
		return sr.IsActive && sr.NextRunAt == nil
	})).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &UpdateScheduledRunRequest{
		Name:           "Updated",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		CronExpression: "0 * * * *", // same → no recalculation
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 60},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	resp, err := uc.UpdateScheduledRun(ctx, "sched_5", req)
	require.NoError(t, err)
	assert.Equal(t, "sched_5", resp.ScheduledRunID)
	schedRepo.AssertExpectations(t)
}

func TestUpdateScheduledRun_NewCron_RecalculatesNextRun(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	existing := &domscheduled.ScheduledRun{
		ID:             4,
		ScheduledRunID: "sched_6",
		CronExpression: "0 * * * *",
		Kind:           "http",
		TargetURL:      "http://example.com",
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_6").Return(existing, nil)
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{*existing}, nil)
	schedRepo.On("Update", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &UpdateScheduledRunRequest{
		Name:           "Updated",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		CronExpression: "30 * * * *", // different
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 60},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	resp, err := uc.UpdateScheduledRun(ctx, "sched_6", req)
	require.NoError(t, err)
	assert.Equal(t, "sched_6", resp.ScheduledRunID)
}

func TestUpdateScheduledRun_InactiveRun_KeepsNextRunNil(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	existing := &domscheduled.ScheduledRun{
		ID:             41,
		ScheduledRunID: "sched_inactive",
		CronExpression: "0 * * * *",
		Kind:           "http",
		TargetURL:      "http://example.com",
		IsActive:       false,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_inactive").Return(existing, nil)
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{*existing}, nil)
	schedRepo.On("Update", mock.Anything, mock.MatchedBy(func(sr *domscheduled.ScheduledRun) bool {
		return !sr.IsActive && sr.NextRunAt == nil
	})).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	_, err := uc.UpdateScheduledRun(ctx, "sched_inactive", &UpdateScheduledRunRequest{
		Name:           "Updated",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		CronExpression: "30 * * * *",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 60},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	})
	require.NoError(t, err)
	schedRepo.AssertExpectations(t)
}

func TestUpdateScheduledRun_InvalidNewCron_ReturnsError(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	existing := &domscheduled.ScheduledRun{
		ID:             5,
		ScheduledRunID: "sched_7",
		CronExpression: "5 * * * *",
		Kind:           "http",
		TargetURL:      "http://example.com",
		IsActive:       true,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_7").Return(existing, nil)
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{*existing}, nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	req := &UpdateScheduledRunRequest{
		Name:           "Updated",
		TargetURL:      "http://example.com",
		LoadMode:       "workers",
		CronExpression: "not valid cron",
		LoadShape:      LoadShapeRequest{LoadValue: 1, DurationSeconds: 60},
		Routes:         json.RawMessage(`[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]`),
	}
	_, err := uc.UpdateScheduledRun(ctx, "sched_7", req)
	assert.Error(t, err)
}

// -- ToggleScheduledRunByID: nextRunAt argument assertions -------------------

func TestToggleScheduledRunByID_Enable_PassesNonNilNextRunAt(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	sr := &domscheduled.ScheduledRun{
		ID:             20,
		ScheduledRunID: "sched_10",
		CronExpression: "* * * * *",
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_10").Return(sr, nil)
	schedRepo.On("Toggle", mock.Anything, uint(20), true,
		mock.MatchedBy(func(t *time.Time) bool { return t != nil }),
	).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	resp, err := uc.ToggleScheduledRunByID(ctx, "sched_10", true)
	require.NoError(t, err)
	assert.True(t, resp.IsActive)
	assert.NotNil(t, resp.NextRunAt)
	schedRepo.AssertExpectations(t)
}

func TestToggleScheduledRunByID_Disable_PassesNilNextRunAt(t *testing.T) {
	t.Parallel()
	schedRepo := &mockScheduledRepo{}
	next := time.Now().Add(time.Hour)
	sr := &domscheduled.ScheduledRun{
		ID:             21,
		ScheduledRunID: "sched_11",
		IsActive:       true,
		CronExpression: "* * * * *",
		NextRunAt:      &next,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_11").Return(sr, nil)
	schedRepo.On("Toggle", mock.Anything, uint(21), false,
		mock.MatchedBy(func(t *time.Time) bool { return t == nil }),
	).Return(nil)
	uc := newUseCase(schedRepo, &mockProjectRepo{})

	resp, err := uc.ToggleScheduledRunByID(ctx, "sched_11", false)
	require.NoError(t, err)
	assert.False(t, resp.IsActive)
	assert.Nil(t, resp.NextRunAt)
	schedRepo.AssertExpectations(t)
}
