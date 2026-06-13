package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"openload-backend/config"
	domanalytics "openload-backend/internal/domain/analytics"
	domscheduled "openload-backend/internal/domain/scheduled"
	infraapimetrics "openload-backend/internal/infrastructure/apimetrics"
	infrascheduler "openload-backend/internal/infrastructure/scheduler"
)

// ── test helpers ─────────────────────────────────────────────────────────────

func newAppInfoTestGormDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	gormDB, err := gorm.Open(
		pgdriver.New(pgdriver.Config{Conn: sqlDB, PreferSimpleProtocol: true}),
		&gorm.Config{Logger: logger.Discard},
	)
	require.NoError(t, err)
	return gormDB, mock
}

// ── stub: domanalytics.Repository ────────────────────────────────────────────

type stubAnalyticsRepoInfo struct {
	total   int64
	running int64
	queued  int64
}

func (s *stubAnalyticsRepoInfo) CountRuns() (int64, error) { return s.total, nil }
func (s *stubAnalyticsRepoInfo) CountRunsByStatus(status string) (int64, error) {
	switch status {
	case domanalytics.RunStatusRunning:
		return s.running, nil
	case domanalytics.RunStatusQueued:
		return s.queued, nil
	}
	return 0, nil
}
func (s *stubAnalyticsRepoInfo) ListRuns() ([]domanalytics.Run, error) { return nil, nil }
func (s *stubAnalyticsRepoInfo) ListRunsPaginated(domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
}
func (s *stubAnalyticsRepoInfo) GetRun(string) (*domanalytics.Run, error) { return nil, nil }
func (s *stubAnalyticsRepoInfo) ListRunsByIDs([]string) ([]domanalytics.Run, error) {
	return nil, nil
}
func (s *stubAnalyticsRepoInfo) ListRunIDsInRange(string, string) ([]string, error) {
	return nil, nil
}
func (s *stubAnalyticsRepoInfo) GetRunRequestStats(string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}
func (s *stubAnalyticsRepoInfo) GetRequestStatsByPrimaryIDs([]uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
}
func (s *stubAnalyticsRepoInfo) CreateRun(*domanalytics.Run) error                   { return nil }
func (s *stubAnalyticsRepoInfo) UpdateRun(*domanalytics.Run) error                   { return nil }
func (s *stubAnalyticsRepoInfo) CreateRequestStats([]domanalytics.RequestStat) error { return nil }
func (s *stubAnalyticsRepoInfo) DeleteRun(string) error                              { return nil }
func (s *stubAnalyticsRepoInfo) DeleteRunsByScheduledRunID(string) ([]string, error) {
	return nil, nil
}
func (s *stubAnalyticsRepoInfo) GetRunsByScheduledRunIDPaginated(string, int, int) ([]string, int, error) {
	return nil, 0, nil
}
func (s *stubAnalyticsRepoInfo) ListRunIDsEligibleForArchival(string, string) ([]string, error) {
	return nil, nil
}
func (s *stubAnalyticsRepoInfo) ListRunIDsForRetention(time.Time) ([]string, error) {
	return nil, nil
}
func (s *stubAnalyticsRepoInfo) ListRunIDsForPurge(time.Time) ([]string, error) {
	return nil, nil
}

// ── stub: domscheduled.Repository ────────────────────────────────────────────

type stubScheduledRepoInfo struct {
	active int64
	total  int64
}

func (s *stubScheduledRepoInfo) CountScheduledRuns(onlyActive bool) (int64, error) {
	if onlyActive {
		return s.active, nil
	}
	return s.total, nil
}
func (s *stubScheduledRepoInfo) Create(context.Context, *domscheduled.ScheduledRun) error {
	return nil
}
func (s *stubScheduledRepoInfo) GetByID(context.Context, uint) (*domscheduled.ScheduledRun, error) {
	return nil, nil
}
func (s *stubScheduledRepoInfo) GetByScheduledRunID(context.Context, string) (*domscheduled.ScheduledRun, error) {
	return nil, nil
}
func (s *stubScheduledRepoInfo) List(context.Context, *domscheduled.ListFilter) ([]domscheduled.ScheduledRun, error) {
	return nil, nil
}
func (s *stubScheduledRepoInfo) ListActive(context.Context) ([]domscheduled.ScheduledRun, error) {
	return nil, nil
}
func (s *stubScheduledRepoInfo) Update(context.Context, *domscheduled.ScheduledRun) error {
	return nil
}
func (s *stubScheduledRepoInfo) Delete(context.Context, uint) error { return nil }
func (s *stubScheduledRepoInfo) Toggle(context.Context, uint, bool, *time.Time) error {
	return nil
}
func (s *stubScheduledRepoInfo) UpdateTimestamps(context.Context, uint, time.Time, time.Time) error {
	return nil
}

// ── stub: domanalytics.RunArchiver ────────────────────────────────────────────

type stubArchiverDisabled struct{}

func (stubArchiverDisabled) Archive(context.Context, string, []domanalytics.HistoryData, []domanalytics.ErrorEvent) error {
	return nil
}
func (stubArchiverDisabled) Restore(context.Context, string) ([]domanalytics.HistoryData, []domanalytics.ErrorEvent, error) {
	return nil, nil, nil
}
func (stubArchiverDisabled) Exists(context.Context, string) (bool, error) {
	return false, domanalytics.ErrArchiverNotConfigured
}
func (stubArchiverDisabled) Delete(context.Context, string) error { return nil }

// stubArchiverDegraded simulates a configured-but-unreachable archiver (connection error).
type stubArchiverDegraded struct{}

func (stubArchiverDegraded) Archive(context.Context, string, []domanalytics.HistoryData, []domanalytics.ErrorEvent) error {
	return nil
}
func (stubArchiverDegraded) Restore(context.Context, string) ([]domanalytics.HistoryData, []domanalytics.ErrorEvent, error) {
	return nil, nil, nil
}
func (stubArchiverDegraded) Exists(context.Context, string) (bool, error) {
	return false, errors.New("connection timeout")
}
func (stubArchiverDegraded) Delete(context.Context, string) error { return nil }

// ── test factory ──────────────────────────────────────────────────────────────

func newTestAppInfoHandler(t *testing.T, pgDB, chDB *gorm.DB, archiver domanalytics.RunArchiver) *AppInfoHandler {
	t.Helper()
	arRepo := &stubAnalyticsRepoInfo{total: 10, running: 2, queued: 1}
	scRepo := &stubScheduledRepoInfo{active: 3, total: 5}
	sched := infrascheduler.NewScheduler(scRepo, nil, nil, 0, 0)

	// Give the Collector its own isolated mock DB so purgeOld's immediate DELETE
	// and any flush calls don't race with or pollute the handler's pgDB expectations.
	collectorDB, _ := newAppInfoTestGormDB(t)
	collector := infraapimetrics.NewCollector(collectorDB)
	collector.Stop()

	cfg := config.Config{Host: "localhost", Port: "8080"}
	return NewAppInfoHandler(AppInfoDeps{
		PGDB:          pgDB,
		CHDB:          chDB,
		AnalyticsRepo: arRepo,
		ScheduledRepo: scRepo,
		Archiver:      archiver,
		Scheduler:     sched,
		Cfg:           cfg,
		Collector:     collector,
	})
}

// ── tests ─────────────────────────────────────────────────────────────────────

// TestGetAppInfo_ServicesShape verifies the response contains the expected
// top-level keys and a services array with at least one entry.
func TestGetAppInfo_ServicesShape(t *testing.T) {
	t.Parallel()

	pgDB, pgMock := newAppInfoTestGormDB(t)
	chDB, chMock := newAppInfoTestGormDB(t)

	// Health check: SELECT 1
	pgMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	chMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	// Project / service counts
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(7))
	// Last7DaysStats queries go to the collector's own isolated DB, not pgDB.

	h := newTestAppInfoHandler(t, pgDB, chDB, stubArchiverDisabled{})

	app := fiber.New()
	app.Get("/api/v1/app-info", h.GetAppInfo)

	req := httptest.NewRequest("GET", "/api/v1/app-info", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	assert.Contains(t, body, "services")
	assert.Contains(t, body, "run_stats")
	assert.Contains(t, body, "scheduler")
	assert.Contains(t, body, "process")
	assert.Contains(t, body, "api_history")
	assert.Contains(t, body, "api_error_codes")

	services, ok := body["services"].([]any)
	require.True(t, ok, "services must be a JSON array")
	assert.Len(t, services, 3, "expect PostgreSQL, ClickHouse, S3")
}

// TestGetAppInfo_S3Disabled verifies the S3 service entry shows "disabled"
// when the archiver returns ErrArchiverNotConfigured.
func TestGetAppInfo_S3Disabled(t *testing.T) {
	t.Parallel()

	pgDB, pgMock := newAppInfoTestGormDB(t)
	chDB, chMock := newAppInfoTestGormDB(t)

	pgMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	chMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	h := newTestAppInfoHandler(t, pgDB, chDB, stubArchiverDisabled{})

	app := fiber.New()
	app.Get("/api/v1/app-info", h.GetAppInfo)

	req := httptest.NewRequest("GET", "/api/v1/app-info", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	services := body["services"].([]any)
	var s3Status string
	for _, svc := range services {
		m := svc.(map[string]any)
		if m["name"] == "S3 Storage" {
			s3Status = m["status"].(string)
		}
	}
	assert.Equal(t, "disabled", s3Status)
}

// TestGetAppInfo_PostgreSQLDegraded verifies that a DB error surfaces as
// "degraded" in the service list without crashing the handler.
func TestGetAppInfo_PostgreSQLDegraded(t *testing.T) {
	t.Parallel()

	pgDB, pgMock := newAppInfoTestGormDB(t)
	chDB, chMock := newAppInfoTestGormDB(t)

	pgMock.ExpectExec(`SELECT 1`).WillReturnError(assert.AnError)
	chMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	// Project / service counts still execute against pgDB even when health check fails.
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	h := newTestAppInfoHandler(t, pgDB, chDB, stubArchiverDisabled{})

	app := fiber.New()
	app.Get("/api/v1/app-info", h.GetAppInfo)

	req := httptest.NewRequest("GET", "/api/v1/app-info", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	services := body["services"].([]any)
	var pgStatus string
	for _, svc := range services {
		m := svc.(map[string]any)
		if m["name"] == "PostgreSQL" {
			pgStatus = m["status"].(string)
		}
	}
	assert.Equal(t, "degraded", pgStatus)
}

// TestGetAppInfo_ClickHouseDegraded verifies that a ClickHouse health-check failure
// surfaces as "degraded" in the service list without crashing the handler.
func TestGetAppInfo_ClickHouseDegraded(t *testing.T) {
	t.Parallel()

	pgDB, pgMock := newAppInfoTestGormDB(t)
	chDB, chMock := newAppInfoTestGormDB(t)

	pgMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	chMock.ExpectExec(`SELECT 1`).WillReturnError(assert.AnError)
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	h := newTestAppInfoHandler(t, pgDB, chDB, stubArchiverDisabled{})

	app := fiber.New()
	app.Get("/api/v1/app-info", h.GetAppInfo)

	req := httptest.NewRequest("GET", "/api/v1/app-info", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	services := body["services"].([]any)
	var chStatus string
	for _, svc := range services {
		m := svc.(map[string]any)
		if m["name"] == "ClickHouse" {
			chStatus = m["status"].(string)
		}
	}
	assert.Equal(t, "degraded", chStatus)
}

// TestGetAppInfo_ArchiverDegraded verifies that a configured-but-failing archiver
// shows "degraded" (not "disabled") in the S3 service entry.
func TestGetAppInfo_ArchiverDegraded(t *testing.T) {
	t.Parallel()

	pgDB, pgMock := newAppInfoTestGormDB(t)
	chDB, chMock := newAppInfoTestGormDB(t)

	pgMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	chMock.ExpectExec(`SELECT 1`).WillReturnResult(sqlmock.NewResult(0, 0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	h := newTestAppInfoHandler(t, pgDB, chDB, stubArchiverDegraded{})

	app := fiber.New()
	app.Get("/api/v1/app-info", h.GetAppInfo)

	req := httptest.NewRequest("GET", "/api/v1/app-info", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	services := body["services"].([]any)
	var s3Status string
	for _, svc := range services {
		m := svc.(map[string]any)
		if m["name"] == "S3 Storage" {
			s3Status = m["status"].(string)
		}
	}
	assert.Equal(t, "degraded", s3Status)
}

// TestGetAppInfo_BothDBsDegraded verifies the handler returns 200 and marks both
// database services "degraded" when both health checks fail simultaneously.
func TestGetAppInfo_BothDBsDegraded(t *testing.T) {
	t.Parallel()

	pgDB, pgMock := newAppInfoTestGormDB(t)
	chDB, chMock := newAppInfoTestGormDB(t)

	pgMock.ExpectExec(`SELECT 1`).WillReturnError(assert.AnError)
	chMock.ExpectExec(`SELECT 1`).WillReturnError(assert.AnError)
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	pgMock.ExpectQuery(`SELECT count\(\*\) FROM "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	h := newTestAppInfoHandler(t, pgDB, chDB, stubArchiverDisabled{})

	app := fiber.New()
	app.Get("/api/v1/app-info", h.GetAppInfo)

	req := httptest.NewRequest("GET", "/api/v1/app-info", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	statusByName := map[string]string{}
	for _, svc := range body["services"].([]any) {
		m := svc.(map[string]any)
		statusByName[m["name"].(string)] = m["status"].(string)
	}
	assert.Equal(t, "degraded", statusByName["PostgreSQL"])
	assert.Equal(t, "degraded", statusByName["ClickHouse"])
}
