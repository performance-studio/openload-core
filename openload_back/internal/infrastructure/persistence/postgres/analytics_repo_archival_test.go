package postgres

import (
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	domanalytics "openload-backend/internal/domain/analytics"
)

// ── ListRunIDsEligibleForArchival ─────────────────────────────────────────────

func TestListRunIDsEligibleForArchival_NoFilters(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs"`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("r1").AddRow("r2"))

	ids, err := repo.ListRunIDsEligibleForArchival("", "")
	require.NoError(t, err)
	assert.Equal(t, []string{"r1", "r2"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListRunIDsEligibleForArchival_WithProjectAndService(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs".*project_id.*service_id`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("r1"))

	ids, err := repo.ListRunIDsEligibleForArchival("proj_1", "svc_1")
	require.NoError(t, err)
	assert.Equal(t, []string{"r1"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListRunIDsEligibleForArchival_Error(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs"`).WillReturnError(errors.New("db error"))

	_, err := repo.ListRunIDsEligibleForArchival("", "")
	assert.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── ListRunIDsForRetention ────────────────────────────────────────────────────

func TestListRunIDsForRetention_Success(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs".*ended_at`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("r1").AddRow("r2"))

	ids, err := repo.ListRunIDsForRetention(time.Now())
	require.NoError(t, err)
	assert.Equal(t, []string{"r1", "r2"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListRunIDsForRetention_Error(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs"`).WillReturnError(errors.New("db error"))

	_, err := repo.ListRunIDsForRetention(time.Now())
	assert.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── ListRunIDsForPurge ────────────────────────────────────────────────────────

func TestListRunIDsForPurge_Success(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs".*archived_at`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("r9"))

	ids, err := repo.ListRunIDsForPurge(time.Now())
	require.NoError(t, err)
	assert.Equal(t, []string{"r9"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestListRunIDsForPurge_Error(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT.*FROM "runs"`).WillReturnError(errors.New("db error"))

	_, err := repo.ListRunIDsForPurge(time.Now())
	assert.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── findRunID ─────────────────────────────────────────────────────────────────

func TestFindRunID_Found(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT "id" FROM "runs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint(42)))

	id, err := repo.findRunID("run_x")
	require.NoError(t, err)
	assert.Equal(t, uint(42), id)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestFindRunID_NotFound_ReturnsErrRunNotFound(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT "id" FROM "runs"`).WillReturnError(gorm.ErrRecordNotFound)

	_, err := repo.findRunID("missing")
	assert.ErrorIs(t, err, domanalytics.ErrRunNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestFindRunID_OtherError_Propagates(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("connection reset")
	mock.ExpectQuery(`SELECT "id" FROM "runs"`).WillReturnError(dbErr)

	_, err := repo.findRunID("x")
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}
