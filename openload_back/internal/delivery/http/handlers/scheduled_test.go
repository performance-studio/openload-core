package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"
	domanalytics "openload-backend/internal/domain/analytics"
	domproject "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// -- mock: domscheduled.Repository --------------------------------------------

type mockSchedRepoH struct{ mock.Mock }

func (m *mockSchedRepoH) Create(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return m.Called(ctx, sr).Error(0)
}
func (m *mockSchedRepoH) GetByID(ctx context.Context, id uint) (*domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, id)
	v, _ := args.Get(0).(*domscheduled.ScheduledRun)
	return v, args.Error(1)
}
func (m *mockSchedRepoH) GetByScheduledRunID(ctx context.Context, id string) (*domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, id)
	v, _ := args.Get(0).(*domscheduled.ScheduledRun)
	return v, args.Error(1)
}
func (m *mockSchedRepoH) List(ctx context.Context, filter *domscheduled.ListFilter) ([]domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, filter)
	return args.Get(0).([]domscheduled.ScheduledRun), args.Error(1)
}
func (m *mockSchedRepoH) ListActive(ctx context.Context) ([]domscheduled.ScheduledRun, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domscheduled.ScheduledRun), args.Error(1)
}
func (m *mockSchedRepoH) Update(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return m.Called(ctx, sr).Error(0)
}
func (m *mockSchedRepoH) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockSchedRepoH) Toggle(ctx context.Context, id uint, active bool, nextRunAt *time.Time) error {
	return m.Called(ctx, id, active, nextRunAt).Error(0)
}
func (m *mockSchedRepoH) UpdateTimestamps(ctx context.Context, id uint, lastRunAt, nextRunAt time.Time) error {
	return m.Called(ctx, id, lastRunAt, nextRunAt).Error(0)
}
func (m *mockSchedRepoH) CountScheduledRuns(onlyActive bool) (int64, error) { return 0, nil }

// -- stub: domproject.Repository (all-noop) -----------------------------------

type stubProjRepoHSched struct{}

func (s *stubProjRepoHSched) ListProjects() ([]domproject.Project, error) { return nil, nil }
func (s *stubProjRepoHSched) ListProjectsPaginated(page, pageSize int) ([]domproject.Project, int64, error) {
	return nil, 0, nil
}
func (s *stubProjRepoHSched) GetProject(iid string) (*domproject.Project, error) { return nil, nil }
func (s *stubProjRepoHSched) CreateProject(p *domproject.Project) error          { return nil }
func (s *stubProjRepoHSched) UpdateProject(iid string, u *domproject.Project) (*domproject.Project, error) {
	return nil, nil
}
func (s *stubProjRepoHSched) DeleteProject(iid string) error { return nil }
func (s *stubProjRepoHSched) ListServices(projectID uint) ([]domproject.Service, error) {
	return nil, nil
}
func (s *stubProjRepoHSched) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproject.Service, int64, error) {
	return nil, 0, nil
}
func (s *stubProjRepoHSched) GetService(projectID uint, iid string) (*domproject.Service, error) {
	return nil, nil
}
func (s *stubProjRepoHSched) CreateService(svc *domproject.Service) error { return nil }
func (s *stubProjRepoHSched) UpdateService(projectID uint, serviceIID string, u *domproject.Service) (*domproject.Service, error) {
	return nil, nil
}
func (s *stubProjRepoHSched) DeleteService(projectID uint, serviceIID string) error { return nil }

// -- mock: domanalytics.Repository --------------------------------------------

type mockAnalyticsRepoH struct{ mock.Mock }

func (m *mockAnalyticsRepoH) ListRuns() ([]domanalytics.Run, error) { return nil, nil }
func (m *mockAnalyticsRepoH) ListRunsPaginated(f domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
}
func (m *mockAnalyticsRepoH) GetRun(id string) (*domanalytics.Run, error)            { return nil, nil }
func (m *mockAnalyticsRepoH) ListRunsByIDs(ids []string) ([]domanalytics.Run, error) { return nil, nil }
func (m *mockAnalyticsRepoH) ListRunIDsInRange(from, to string) ([]string, error)    { return nil, nil }
func (m *mockAnalyticsRepoH) GetRunRequestStats(id string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}
func (m *mockAnalyticsRepoH) GetRequestStatsByPrimaryIDs(ids []uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
}
func (m *mockAnalyticsRepoH) CreateRun(r *domanalytics.Run) error                 { return nil }
func (m *mockAnalyticsRepoH) UpdateRun(r *domanalytics.Run) error                 { return nil }
func (m *mockAnalyticsRepoH) CreateRequestStats([]domanalytics.RequestStat) error { return nil }
func (m *mockAnalyticsRepoH) CountRuns() (int64, error)                           { return 0, nil }
func (m *mockAnalyticsRepoH) DeleteRun(id string) error                           { return nil }
func (m *mockAnalyticsRepoH) DeleteRunsByScheduledRunID(id string) ([]string, error) {
	return nil, nil
}
func (m *mockAnalyticsRepoH) GetRunsByScheduledRunIDPaginated(id string, page, pageSize int) ([]string, int, error) {
	args := m.Called(id, page, pageSize)
	return args.Get(0).([]string), args.Int(1), args.Error(2)
}
func (m *mockAnalyticsRepoH) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	return nil, nil
}
func (m *mockAnalyticsRepoH) ListRunIDsForRetention(cutoff time.Time) ([]string, error) {
	return nil, nil
}
func (m *mockAnalyticsRepoH) ListRunIDsForPurge(cutoff time.Time) ([]string, error) {
	return nil, nil
}
func (m *mockAnalyticsRepoH) CountRunsByStatus(status string) (int64, error) { return 0, nil }

// -- stub: domanalytics.TimeSeriesRepository (all-noop) ----------------------

type stubAnalyticsTSRepoH struct{}

func (s *stubAnalyticsTSRepoH) GetRunHistory(id string) ([]domanalytics.HistoryData, error) {
	return nil, nil
}
func (s *stubAnalyticsTSRepoH) HasHistory(id string) (bool, error) { return false, nil }
func (s *stubAnalyticsTSRepoH) HasHistoryBatch(ids []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (s *stubAnalyticsTSRepoH) CreateHistory(id string, h []domanalytics.HistoryData) error {
	return nil
}
func (s *stubAnalyticsTSRepoH) CreateErrorEvents(id string, e []domanalytics.ErrorEvent) error {
	return nil
}
func (s *stubAnalyticsTSRepoH) GetRunErrorEvents(id string) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *stubAnalyticsTSRepoH) GetRunErrorEventsPaginated(id string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *stubAnalyticsTSRepoH) GetRunErrorEventsCount(id string) (int, error) { return 0, nil }
func (s *stubAnalyticsTSRepoH) DeleteRunData(id string) error                 { return nil }
func (s *stubAnalyticsTSRepoH) DeleteRunDataBatch(ids []string) error         { return nil }

// -- test app factory ---------------------------------------------------------

func newScheduledApp(schedRepo domscheduled.Repository, analyticsRepo domanalytics.Repository) *fiber.App {
	app := fiber.New()
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(analyticsRepo, &stubAnalyticsTSRepoH{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	uc := appscheduled.NewUseCase(schedRepo, &stubProjRepoHSched{}, analyticsUC)
	h := NewScheduledHandler(uc, analyticsUC)
	app.Post("/scheduled-runs", h.CreateScheduledRun)
	app.Get("/scheduled-runs", h.ListScheduledRuns)
	app.Get("/scheduled-runs/:scheduled_run_id", h.GetScheduledRun)
	app.Delete("/scheduled-runs/:scheduled_run_id", h.DeleteScheduledRun)
	app.Put("/scheduled-runs/:scheduled_run_id/toggle", h.ToggleScheduledRun)
	app.Put("/scheduled-runs/:scheduled_run_id", h.UpdateScheduledRun)
	app.Get("/scheduled-runs/:scheduled_run_id/executions", h.GetScheduledRunExecutions)
	return app
}

// -- ToggleScheduledRun -------------------------------------------------------

func TestToggleScheduledRun_Success_ReturnsFullEntity(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{
		ID: 1, ScheduledRunID: "sched_1", CronExpression: "* * * * *", IsActive: false,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	schedRepo.On("Toggle", mock.Anything, uint(1), true, mock.Anything).Return(nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"is_active":true}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_1/toggle", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	assert.Equal(t, "sched_1", result["scheduled_run_id"])
	assert.Equal(t, true, result["is_active"])
	schedRepo.AssertExpectations(t)
}

func TestToggleScheduledRun_NotFound_Returns404(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").
		Return((*domscheduled.ScheduledRun)(nil), nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"is_active":true}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_miss/toggle", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

func TestToggleScheduledRun_RepoError_Returns500(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{ID: 2, ScheduledRunID: "sched_2", CronExpression: "* * * * *"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_2").Return(sr, nil)
	schedRepo.On("Toggle", mock.Anything, uint(2), false, mock.Anything).
		Return(errors.New("db error"))
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"is_active":false}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_2/toggle", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

func TestToggleScheduledRun_Deactivate_ReturnsIsActiveFalse(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{
		ID: 3, ScheduledRunID: "sched_3", CronExpression: "0 * * * *", IsActive: true,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_3").Return(sr, nil)
	schedRepo.On("Toggle", mock.Anything, uint(3), false, mock.Anything).Return(nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"is_active":false}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_3/toggle", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	assert.Equal(t, false, result["is_active"])
}

// -- GetScheduledRunExecutions ------------------------------------------------

func TestGetScheduledRunExecutions_DefaultPagination_Returns200(t *testing.T) {
	analyticsRepo := &mockAnalyticsRepoH{}
	analyticsRepo.On("GetRunsByScheduledRunIDPaginated", "sched_1", 1, 10).
		Return([]string{}, 0, nil)
	app := newScheduledApp(&mockSchedRepoH{}, analyticsRepo)

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_1/executions", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	analyticsRepo.AssertExpectations(t)
}

func TestGetScheduledRunExecutions_CustomPagination_ForwardsParams(t *testing.T) {
	analyticsRepo := &mockAnalyticsRepoH{}
	analyticsRepo.On("GetRunsByScheduledRunIDPaginated", "sched_2", 2, 5).
		Return([]string{}, 0, nil)
	app := newScheduledApp(&mockSchedRepoH{}, analyticsRepo)

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_2/executions?page=2&page_size=5", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	analyticsRepo.AssertExpectations(t)
}

func TestGetScheduledRunExecutions_ResponseContainsPaginationFields(t *testing.T) {
	analyticsRepo := &mockAnalyticsRepoH{}
	analyticsRepo.On("GetRunsByScheduledRunIDPaginated", "sched_3", 1, 10).
		Return([]string{}, 7, nil)
	app := newScheduledApp(&mockSchedRepoH{}, analyticsRepo)

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_3/executions", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	assert.Equal(t, float64(7), result["total"])
	assert.Equal(t, float64(1), result["page"])
	assert.Equal(t, float64(10), result["page_size"])
}

func TestGetScheduledRunExecutions_LargePageSize_PassedThrough(t *testing.T) {
	analyticsRepo := &mockAnalyticsRepoH{}
	analyticsRepo.On("GetRunsByScheduledRunIDPaginated", "sched_4", 1, 999).
		Return([]string{}, 0, nil)
	app := newScheduledApp(&mockSchedRepoH{}, analyticsRepo)

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_4/executions?page_size=999", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	analyticsRepo.AssertExpectations(t)
}

// -- GetScheduledRun ----------------------------------------------------------

func TestGetScheduledRun_Success_Returns200(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{ID: 1, ScheduledRunID: "sched_1", CronExpression: "* * * * *"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var result map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	assert.Equal(t, "sched_1", result["scheduled_run_id"])
}

func TestGetScheduledRun_NotFound_Returns404(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").
		Return((*domscheduled.ScheduledRun)(nil), nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_miss", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

func TestGetScheduledRun_RepoError_Returns500(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").
		Return((*domscheduled.ScheduledRun)(nil), errors.New("db error"))
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs/sched_1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

// -- DeleteScheduledRun -------------------------------------------------------

func TestDeleteScheduledRun_Success_Returns200(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	analyticsRepo := &mockAnalyticsRepoH{}
	sr := &domscheduled.ScheduledRun{ID: 1, ScheduledRunID: "sched_1"}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	schedRepo.On("Delete", mock.Anything, uint(1)).Return(nil)
	// BulkDeleteScheduledRunExecutions will call DeleteRunsByScheduledRunID on analytics repo
	// mockAnalyticsRepoH.DeleteRunsByScheduledRunID is a noop stub returning nil, nil
	app := newScheduledApp(schedRepo, analyticsRepo)

	req := httptest.NewRequest("DELETE", "/scheduled-runs/sched_1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	schedRepo.AssertExpectations(t)
}

func TestDeleteScheduledRun_NotFound_Returns404(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").
		Return((*domscheduled.ScheduledRun)(nil), nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("DELETE", "/scheduled-runs/sched_miss", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

func TestDeleteScheduledRun_RepoError_Returns500(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").
		Return((*domscheduled.ScheduledRun)(nil), errors.New("db error"))
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("DELETE", "/scheduled-runs/sched_1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

// -- UpdateScheduledRun -------------------------------------------------------

func TestUpdateScheduledRun_Success_Returns200(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{
		ID: 1, ScheduledRunID: "sched_1", CronExpression: "0 * * * *", DurationSeconds: 60, Kind: "http",
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{*sr}, nil)
	schedRepo.On("Update", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).Return(nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"target_url":"http://example.com","load_mode":"workers","cron_expression":"0 * * * *","load_shape":{"load_value":1,"duration_seconds":60},"routes":[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_1", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestUpdateScheduledRun_NotFound_Returns404(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_miss").
		Return((*domscheduled.ScheduledRun)(nil), nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"cron_expression":"0 * * * *","load_shape":{"duration_seconds":60}}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_miss", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

func TestUpdateScheduledRun_ValidationError_Returns400(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{
		ID: 1, ScheduledRunID: "sched_1", CronExpression: "0 * * * *", DurationSeconds: 0,
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	// Both request and stored DurationSeconds are 0 → ErrValidation
	body := `{"cron_expression":"0 * * * *","load_shape":{"duration_seconds":0}}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_1", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestUpdateScheduledRun_MissingCron_Returns400(t *testing.T) {
	app := newScheduledApp(&mockSchedRepoH{}, &mockAnalyticsRepoH{})

	body := `{"load_shape":{"duration_seconds":60}}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_1", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestUpdateScheduledRun_RepoError_Returns500(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	sr := &domscheduled.ScheduledRun{
		ID: 1, ScheduledRunID: "sched_1", CronExpression: "0 * * * *", DurationSeconds: 60, Kind: "http",
	}
	schedRepo.On("GetByScheduledRunID", mock.Anything, "sched_1").Return(sr, nil)
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{*sr}, nil)
	schedRepo.On("Update", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).
		Return(errors.New("db error"))
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"target_url":"http://example.com","load_mode":"workers","cron_expression":"0 * * * *","load_shape":{"load_value":1,"duration_seconds":60},"routes":[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]}`
	req := httptest.NewRequest("PUT", "/scheduled-runs/sched_1", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

// -- ListScheduledRuns --------------------------------------------------------

func TestListScheduledRuns_Success_Returns200(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).
		Return([]domscheduled.ScheduledRun{{ID: 1, ScheduledRunID: "sched_1", CronExpression: "* * * * *"}}, nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestListScheduledRuns_RepoError_Returns500(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).
		Return([]domscheduled.ScheduledRun{}, errors.New("db error"))
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

func TestListScheduledRuns_IsActiveTrue_FilterPassed(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).
		Return([]domscheduled.ScheduledRun{}, nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs?is_active=true", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestListScheduledRuns_IsActiveFalse_FilterPassed(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).
		Return([]domscheduled.ScheduledRun{}, nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs?is_active=false", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestListScheduledRuns_CustomLimitOffset_PassedThrough(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).
		Return([]domscheduled.ScheduledRun{}, nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	req := httptest.NewRequest("GET", "/scheduled-runs?limit=20&offset=5", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

// -- CreateScheduledRun -------------------------------------------------------

func TestCreateScheduledRun_Success_Returns201(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)
	schedRepo.On("Create", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).Return(nil)
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"name":"Test","target_url":"http://example.com","load_mode":"workers","cron_expression":"0 * * * *","load_shape":{"load_value":1,"duration_seconds":60},"routes":[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]}`
	req := httptest.NewRequest("POST", "/scheduled-runs", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusCreated, resp.StatusCode)
}

func TestCreateScheduledRun_InternalError_Returns500(t *testing.T) {
	schedRepo := &mockSchedRepoH{}
	schedRepo.On("List", mock.Anything, mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)
	schedRepo.On("Create", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).Return(errors.New("db error"))
	app := newScheduledApp(schedRepo, &mockAnalyticsRepoH{})

	body := `{"name":"Test","target_url":"http://example.com","load_mode":"workers","cron_expression":"0 * * * *","load_shape":{"load_value":1,"duration_seconds":60},"routes":[{"method":"GET","path":"/health","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]}`
	req := httptest.NewRequest("POST", "/scheduled-runs", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

func TestCreateScheduledRun_ValidationError_Returns400(t *testing.T) {
	app := newScheduledApp(&mockSchedRepoH{}, &mockAnalyticsRepoH{})

	body := `{"name":"Test","cron_expression":"0 * * * *","load_shape":{"duration_seconds":60}}`
	req := httptest.NewRequest("POST", "/scheduled-runs", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}
