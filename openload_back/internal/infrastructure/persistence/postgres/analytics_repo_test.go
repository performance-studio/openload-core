package postgres

import (
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
)

// ── CreateRun ─────────────────────────────────────────────────────────────────

func TestCreateRun_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "runs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := repo.CreateRun(&domanalytics.Run{RunID: "run_1", Name: "Test", Status: "QUEUED"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateRun_RollsBackOnInsertError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("unique constraint")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "runs"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.CreateRun(&domanalytics.Run{RunID: "run_1", Name: "Test"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── UpdateRun ─────────────────────────────────────────────────────────────────

func TestUpdateRun_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "runs"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.UpdateRun(&domanalytics.Run{ID: 1, RunID: "run_1", Status: "COMPLETED"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpdateRun_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("lock timeout")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "runs"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.UpdateRun(&domanalytics.Run{ID: 1, RunID: "run_1"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── CreateRequestStats ────────────────────────────────────────────────────────

func TestCreateRequestStats_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "request_stats"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))
	mock.ExpectCommit()

	err := repo.CreateRequestStats([]domanalytics.RequestStat{{RunID: 1, Type: "GET", Name: "/api"}})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateRequestStats_NoOp_WhenEmpty(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	// No DB calls expected — early return before any transaction.
	err := repo.CreateRequestStats(nil)
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateRequestStats_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("insert failed")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "request_stats"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.CreateRequestStats([]domanalytics.RequestStat{{RunID: 1}})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── DeleteRun ─────────────────────────────────────────────────────────────────

func TestDeleteRun_DeletesBothTablesInOneTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectBegin()
	// First: delete request_stats
	mock.ExpectExec(`DELETE FROM "request_stats"`).
		WillReturnResult(sqlmock.NewResult(0, 3))
	// Second: delete run
	mock.ExpectExec(`DELETE FROM "runs"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.DeleteRun("run_abc")
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteRun_RollsBack_WhenStatsDeleteFails(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("fk constraint")
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "request_stats"`).WillReturnError(dbErr)
	// Run table must NOT be touched — rollback happens here.
	mock.ExpectRollback()

	err := repo.DeleteRun("run_abc")
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteRun_RollsBack_WhenRunDeleteFails(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("deadlock")
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "request_stats"`).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`DELETE FROM "runs"`).WillReturnError(dbErr)
	// Stats delete must be rolled back — they were deleted in the same transaction.
	mock.ExpectRollback()

	err := repo.DeleteRun("run_abc")
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── DeleteRunsByScheduledRunID ────────────────────────────────────────────────

func TestDeleteRunsByScheduledRunID_AllStepsInOneTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectBegin()
	// Pluck run_ids
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("run_1").AddRow("run_2"))
	// Bulk delete request_stats
	mock.ExpectExec(`DELETE FROM "request_stats"`).
		WillReturnResult(sqlmock.NewResult(0, 4))
	// Bulk delete runs
	mock.ExpectExec(`DELETE FROM "runs"`).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	ids, err := repo.DeleteRunsByScheduledRunID("sched_x")
	assert.NoError(t, err)
	assert.ElementsMatch(t, []string{"run_1", "run_2"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteRunsByScheduledRunID_ReturnsNil_WhenNoRuns(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"})) // empty
	mock.ExpectCommit()

	ids, err := repo.DeleteRunsByScheduledRunID("sched_empty")
	assert.NoError(t, err)
	assert.Empty(t, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteRunsByScheduledRunID_RollsBack_WhenStatsDeleteFails(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("stats delete error")
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("run_1"))
	mock.ExpectExec(`DELETE FROM "request_stats"`).WillReturnError(dbErr)
	// Runs table must NOT be deleted — rolled back.
	mock.ExpectRollback()

	ids, err := repo.DeleteRunsByScheduledRunID("sched_x")
	assert.Nil(t, ids)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteRunsByScheduledRunID_RollsBack_WhenRunDeleteFails(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("run delete error")
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("run_1"))
	mock.ExpectExec(`DELETE FROM "request_stats"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`DELETE FROM "runs"`).WillReturnError(dbErr)
	// Stats delete must be rolled back.
	mock.ExpectRollback()

	ids, err := repo.DeleteRunsByScheduledRunID("sched_x")
	assert.Nil(t, ids)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── GetRunsByScheduledRunIDPaginated ──────────────────────────────────────────

func TestGetRunsByScheduledRunIDPaginated_ReturnsPage(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT count\(\*\) FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	// page=1 → offset=0; GORM omits OFFSET clause when offset=0, so only 2 args (id, limit)
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_1", 2).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("run_3").AddRow("run_2"))

	ids, total, err := repo.GetRunsByScheduledRunIDPaginated("sched_1", 1, 2)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	assert.Equal(t, []string{"run_3", "run_2"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetRunsByScheduledRunIDPaginated_SecondPage(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT count\(\*\) FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(6))
	// page=2, pageSize=2 → offset=2; GORM includes OFFSET: 3 args (id, limit, offset)
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_1", 2, 2).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}).AddRow("run_4").AddRow("run_3"))

	ids, total, err := repo.GetRunsByScheduledRunIDPaginated("sched_1", 2, 2)
	require.NoError(t, err)
	assert.Equal(t, 6, total)
	assert.Equal(t, []string{"run_4", "run_3"}, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetRunsByScheduledRunIDPaginated_EmptyResult(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	mock.ExpectQuery(`SELECT count\(\*\) FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_empty").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	// page=1 → offset=0; GORM omits OFFSET
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_empty", 10).
		WillReturnRows(sqlmock.NewRows([]string{"run_id"}))

	ids, total, err := repo.GetRunsByScheduledRunIDPaginated("sched_empty", 1, 10)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, ids)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetRunsByScheduledRunIDPaginated_CountError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("count failed")
	mock.ExpectQuery(`SELECT count\(\*\) FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_x").
		WillReturnError(dbErr)

	ids, total, err := repo.GetRunsByScheduledRunIDPaginated("sched_x", 1, 10)
	assert.ErrorIs(t, err, dbErr)
	assert.Nil(t, ids)
	assert.Equal(t, 0, total)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestGetRunsByScheduledRunIDPaginated_PluckError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewAnalyticsRepository(db)

	dbErr := errors.New("pluck failed")
	mock.ExpectQuery(`SELECT count\(\*\) FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_x").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	// page=1 → offset=0; GORM omits OFFSET
	mock.ExpectQuery(`SELECT .* FROM "runs" WHERE scheduled_run_id`).
		WithArgs("sched_x", 10).
		WillReturnError(dbErr)

	ids, total, err := repo.GetRunsByScheduledRunIDPaginated("sched_x", 1, 10)
	assert.ErrorIs(t, err, dbErr)
	assert.Nil(t, ids)
	assert.Equal(t, 0, total)
	require.NoError(t, mock.ExpectationsWereMet())
}
