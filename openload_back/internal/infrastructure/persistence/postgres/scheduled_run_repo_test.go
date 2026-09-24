package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domscheduled "openload-backend/internal/domain/scheduled"
)

var ctxScheduled = context.Background()

// ── Create ────────────────────────────────────────────────────────────────────

func TestScheduledRunCreate_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "scheduled_runs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := repo.Create(ctxScheduled, &domscheduled.ScheduledRun{
		Name:           "Daily",
		CronExpression: "0 9 * * *",
	})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunCreate_AssignsIDWhenEmpty(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "scheduled_runs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	mock.ExpectCommit()

	sr := &domscheduled.ScheduledRun{Name: "X", CronExpression: "* * * * *"}
	err := repo.Create(ctxScheduled, sr)
	assert.NoError(t, err)
	assert.NotEmpty(t, sr.ScheduledRunID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunCreate_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	dbErr := errors.New("duplicate key")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "scheduled_runs"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Create(ctxScheduled, &domscheduled.ScheduledRun{ScheduledRunID: "sr_1"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Update ────────────────────────────────────────────────────────────────────

func TestScheduledRunUpdate_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Update(ctxScheduled, &domscheduled.ScheduledRun{ID: 1, Name: "Updated"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunUpdate_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	dbErr := errors.New("lock error")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Update(ctxScheduled, &domscheduled.ScheduledRun{ID: 1})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunUpdate_PersistsNilForeignKeys(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs"`).
		WithArgs(
			"{}",
			"0 * * * *",
			60,
			true,
			"http",
			"workers",
			"smoke",
			"Updated",
			nil,
			nil,
			5,
			nil,
			"http://example.com",
			10,
			sqlmock.AnyArg(),
			1,
		).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Update(ctxScheduled, &domscheduled.ScheduledRun{
		ID:              1,
		Name:            "Updated",
		Kind:            "http",
		TargetURL:       "http://example.com",
		LoadProfile:     "smoke",
		LoadMode:        "workers",
		LoadValue:       10,
		RampUpSeconds:   5,
		DurationSeconds: 60,
		ConfigJSON:      "{}",
		CronExpression:  "0 * * * *",
		IsActive:        true,
		ProjectID:       nil,
		ServiceID:       nil,
		NextRunAt:       nil,
	})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Delete ────────────────────────────────────────────────────────────────────

func TestScheduledRunDelete_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "scheduled_runs"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Delete(ctxScheduled, 1)
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunDelete_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	dbErr := errors.New("delete error")
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "scheduled_runs"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Delete(ctxScheduled, 99)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Toggle ────────────────────────────────────────────────────────────────────

func TestScheduledRunToggle_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs" SET "is_active"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Toggle(ctxScheduled, 1, true, nil)
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunToggle_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	dbErr := errors.New("toggle error")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs" SET "is_active"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Toggle(ctxScheduled, 5, false, nil)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunToggle_WithNonNilNextRunAt_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs" SET "is_active"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	nextRun := time.Now().Add(time.Hour)
	err := repo.Toggle(ctxScheduled, 2, true, &nextRun)
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── UpdateTimestamps ──────────────────────────────────────────────────────────

func TestScheduledRunUpdateTimestamps_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	now := time.Now()
	err := repo.UpdateTimestamps(ctxScheduled, 1, now, now.Add(time.Hour))
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestScheduledRunUpdateTimestamps_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewScheduledRunRepository(db)

	dbErr := errors.New("timestamps error")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "scheduled_runs"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	now := time.Now()
	err := repo.UpdateTimestamps(ctxScheduled, 99, now, now.Add(time.Hour))
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}
