package postgres

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domdataset "openload-backend/internal/domain/dataset"
)

var ctxDataset = context.Background()

// ── Create ────────────────────────────────────────────────────────────────────

func TestDatasetCreate_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewDatasetRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "datasets"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := repo.Create(ctxDataset, &domdataset.Dataset{DatasetID: "ds_1", Name: "Test"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDatasetCreate_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewDatasetRepository(db)

	dbErr := errors.New("unique violation")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "datasets"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Create(ctxDataset, &domdataset.Dataset{DatasetID: "ds_1", Name: "Test"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Update ────────────────────────────────────────────────────────────────────

func TestDatasetUpdate_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewDatasetRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "datasets"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Update(ctxDataset, &domdataset.Dataset{ID: 1, DatasetID: "ds_1", Name: "Updated"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDatasetUpdate_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewDatasetRepository(db)

	dbErr := errors.New("update failed")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "datasets"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Update(ctxDataset, &domdataset.Dataset{ID: 1, DatasetID: "ds_1"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Delete ────────────────────────────────────────────────────────────────────

func TestDatasetDelete_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewDatasetRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "datasets"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.Delete(ctxDataset, 1)
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDatasetDelete_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewDatasetRepository(db)

	dbErr := errors.New("delete failed")
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "datasets"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.Delete(ctxDataset, 99)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}
