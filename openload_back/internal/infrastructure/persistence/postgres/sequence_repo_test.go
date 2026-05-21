package postgres

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domseq "openload-backend/internal/domain/sequence"
)

var ctxSeq = context.Background()

// ── Create ────────────────────────────────────────────────────────────────────

func TestSequenceCreate_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewSequenceRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "sequences"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := repo.Create(ctxSeq, &domseq.Sequence{SequenceID: "seq_1", Name: "Test"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSequenceCreate_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewSequenceRepository(db)

	dbErr := errors.New("insert error")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "sequences"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Create(ctxSeq, &domseq.Sequence{SequenceID: "seq_1", Name: "Test"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Update ────────────────────────────────────────────────────────────────────

func TestSequenceUpdate_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewSequenceRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "sequences"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Update(ctxSeq, &domseq.Sequence{ID: 1, SequenceID: "seq_1", Name: "Updated"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSequenceUpdate_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewSequenceRepository(db)

	dbErr := errors.New("update error")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "sequences"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Update(ctxSeq, &domseq.Sequence{ID: 1, SequenceID: "seq_1"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Delete ────────────────────────────────────────────────────────────────────

func TestSequenceDelete_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewSequenceRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "sequences"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Delete(ctxSeq, 1)
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSequenceDelete_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewSequenceRepository(db)

	dbErr := errors.New("delete error")
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "sequences"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Delete(ctxSeq, 99)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}
