package handlers

import (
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
	domanalytics "openload-backend/internal/domain/analytics"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// -- mock: domanalytics.Repository (archive-flow methods configurable) --------

type archMockRepo struct{ mock.Mock }

func (m *archMockRepo) GetRun(id string) (*domanalytics.Run, error) {
	args := m.Called(id)
	v, _ := args.Get(0).(*domanalytics.Run)
	return v, args.Error(1)
}
func (m *archMockRepo) UpdateRun(r *domanalytics.Run) error { return m.Called(r).Error(0) }
func (m *archMockRepo) DeleteRun(id string) error           { return m.Called(id).Error(0) }
func (m *archMockRepo) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	args := m.Called(projectIID, serviceIID)
	v, _ := args.Get(0).([]string)
	return v, args.Error(1)
}

// remaining Repository methods — unused by these tests
func (m *archMockRepo) ListRuns() ([]domanalytics.Run, error) { return nil, nil }
func (m *archMockRepo) ListRunsPaginated(domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
}
func (m *archMockRepo) ListRunsByIDs([]string) ([]domanalytics.Run, error) { return nil, nil }
func (m *archMockRepo) ListRunIDsInRange(string, string) ([]string, error) { return nil, nil }
func (m *archMockRepo) GetRunRequestStats(string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}
func (m *archMockRepo) GetRequestStatsByPrimaryIDs([]uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
}
func (m *archMockRepo) CreateRun(*domanalytics.Run) error                   { return nil }
func (m *archMockRepo) CreateRequestStats([]domanalytics.RequestStat) error { return nil }
func (m *archMockRepo) CountRuns() (int64, error)                           { return 0, nil }
func (m *archMockRepo) DeleteRunsByScheduledRunID(string) ([]string, error) { return nil, nil }
func (m *archMockRepo) GetRunsByScheduledRunIDPaginated(string, int, int) ([]string, int, error) {
	return nil, 0, nil
}
func (m *archMockRepo) ListRunIDsForRetention(time.Time) ([]string, error)   { return nil, nil }
func (m *archMockRepo) ListRunIDsForPurge(time.Time) ([]string, error)       { return nil, nil }
func (m *archMockRepo) CountRunsByStatus(string) (int64, error)              { return 0, nil }

// -- mock: domanalytics.TimeSeriesRepository ----------------------------------

type archMockTSRepo struct{ mock.Mock }

func (m *archMockTSRepo) GetRunHistory(id string) ([]domanalytics.HistoryData, error) {
	args := m.Called(id)
	v, _ := args.Get(0).([]domanalytics.HistoryData)
	return v, args.Error(1)
}
func (m *archMockTSRepo) GetRunErrorEvents(id string) ([]domanalytics.ErrorEvent, error) {
	args := m.Called(id)
	v, _ := args.Get(0).([]domanalytics.ErrorEvent)
	return v, args.Error(1)
}
func (m *archMockTSRepo) DeleteRunData(id string) error { return m.Called(id).Error(0) }
func (m *archMockTSRepo) HasHistory(id string) (bool, error) {
	args := m.Called(id)
	return args.Bool(0), args.Error(1)
}
func (m *archMockTSRepo) CreateHistory(id string, h []domanalytics.HistoryData) error {
	return m.Called(id, h).Error(0)
}
func (m *archMockTSRepo) CreateErrorEvents(id string, e []domanalytics.ErrorEvent) error {
	return m.Called(id, e).Error(0)
}

// remaining TimeSeriesRepository methods — unused by these tests
func (m *archMockTSRepo) HasHistoryBatch([]string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (m *archMockTSRepo) GetRunErrorEventsPaginated(string, int, int) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (m *archMockTSRepo) GetRunErrorEventsCount(string) (int, error) { return 0, nil }
func (m *archMockTSRepo) DeleteRunDataBatch([]string) error          { return nil }

// -- mock: domanalytics.RunArchiver -------------------------------------------

type archMockArchiver struct{ mock.Mock }

func (m *archMockArchiver) Archive(ctx context.Context, id string, h []domanalytics.HistoryData, e []domanalytics.ErrorEvent) error {
	return m.Called(ctx, id, h, e).Error(0)
}
func (m *archMockArchiver) Restore(ctx context.Context, id string) ([]domanalytics.HistoryData, []domanalytics.ErrorEvent, error) {
	args := m.Called(ctx, id)
	h, _ := args.Get(0).([]domanalytics.HistoryData)
	e, _ := args.Get(1).([]domanalytics.ErrorEvent)
	return h, e, args.Error(2)
}
func (m *archMockArchiver) Exists(ctx context.Context, id string) (bool, error) {
	args := m.Called(ctx, id)
	return args.Bool(0), args.Error(1)
}
func (m *archMockArchiver) Delete(ctx context.Context, id string) error {
	return m.Called(ctx, id).Error(0)
}

// -- test app factory ---------------------------------------------------------

func newArchiveApp(repo domanalytics.Repository, tsRepo domanalytics.TimeSeriesRepository, archiver domanalytics.RunArchiver) *fiber.App {
	app := fiber.New()
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	uc := appanalytics.New(repo, tsRepo, runners, cm, pr, nil, archiver)
	h := NewAnalyticsHandler(uc, nil, cm)
	app.Post("/runs/:run_id/archive", h.ArchiveRun)
	app.Post("/runs/:run_id/restore", h.RestoreRun)
	app.Post("/projects/:project_iid/services/:service_iid/runs/archive", h.ArchiveServiceRuns)
	return app
}

// -- ArchiveRun ----------------------------------------------------------------

func TestHandlerArchiveRun_Success(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	repo.On("GetRun", "run_1").Return(&domanalytics.Run{RunID: "run_1", Status: domanalytics.RunStatusCompleted}, nil)
	tsRepo.On("GetRunHistory", "run_1").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "run_1").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "run_1", mock.Anything, mock.Anything).Return(nil)
	tsRepo.On("DeleteRunData", "run_1").Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(nil)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/run_1/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "run archived", body["message"])
}

func TestHandlerArchiveRun_NotFound_Returns404(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	repo.On("GetRun", "missing").Return((*domanalytics.Run)(nil), domanalytics.ErrRunNotFound)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/missing/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

// -- RestoreRun ----------------------------------------------------------------

func TestHandlerRestoreRun_Success(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	now := time.Now()
	repo.On("GetRun", "run_2").Return(&domanalytics.Run{RunID: "run_2", Status: domanalytics.RunStatusCompleted, ArchivedAt: &now}, nil)
	archiver.On("Exists", mock.Anything, "run_2").Return(true, nil)
	archiver.On("Restore", mock.Anything, "run_2").Return([]domanalytics.HistoryData{{UserCount: 1}}, []domanalytics.ErrorEvent{}, nil)
	tsRepo.On("HasHistory", "run_2").Return(false, nil)
	tsRepo.On("CreateHistory", "run_2", mock.Anything).Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(nil)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/run_2/restore", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "run restored", body["message"])
}

func TestHandlerRestoreRun_NotArchived_Returns409(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	// ArchivedAt nil → ErrRunNotArchived → 409 Conflict.
	repo.On("GetRun", "run_3").Return(&domanalytics.Run{RunID: "run_3", Status: domanalytics.RunStatusCompleted}, nil)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/run_3/restore", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusConflict, resp.StatusCode)
}

// -- ArchiveServiceRuns --------------------------------------------------------

func TestHandlerArchiveServiceRuns_Success(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	repo.On("ListRunIDsEligibleForArchival", "proj_1", "svc_1").Return([]string{}, nil)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/projects/proj_1/services/svc_1/runs/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, float64(0), body["archived"])
	assert.Equal(t, float64(0), body["failed"])
}

func TestHandlerArchiveServiceRuns_Error_Returns500(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	repo.On("ListRunIDsEligibleForArchival", "p", "s").Return([]string(nil), errors.New("db error"))
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/projects/p/services/s/runs/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

func TestHandlerArchiveRun_AlreadyArchived_Returns409(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	now := time.Now()
	repo.On("GetRun", "run_arch").Return(&domanalytics.Run{RunID: "run_arch", Status: domanalytics.RunStatusCompleted, ArchivedAt: &now}, nil)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/run_arch/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusConflict, resp.StatusCode)
}

func TestHandlerArchiveRun_NotTerminal_Returns409(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	repo.On("GetRun", "run_run").Return(&domanalytics.Run{RunID: "run_run", Status: domanalytics.RunStatusRunning}, nil)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/run_run/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusConflict, resp.StatusCode)
}

func TestHandlerArchiveRun_ArchiverNotConfigured_Returns503(t *testing.T) {
	repo := &archMockRepo{}
	tsRepo := &archMockTSRepo{}
	archiver := &archMockArchiver{}
	repo.On("GetRun", "run_noop").Return(&domanalytics.Run{RunID: "run_noop", Status: domanalytics.RunStatusCompleted}, nil)
	tsRepo.On("GetRunHistory", "run_noop").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "run_noop").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "run_noop", mock.Anything, mock.Anything).Return(domanalytics.ErrArchiverNotConfigured)
	app := newArchiveApp(repo, tsRepo, archiver)

	req := httptest.NewRequest("POST", "/runs/run_noop/archive", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusServiceUnavailable, resp.StatusCode)
}
