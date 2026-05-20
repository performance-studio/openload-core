package postgres

import (
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domproj "openload-backend/internal/domain/project"
)

// ── CreateProject ─────────────────────────────────────────────────────────────

func TestCreateProject_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "projects"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err := repo.CreateProject(&domproj.Project{IID: "p1", Name: "Test"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateProject_RollsBackOnInsertError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	dbErr := errors.New("duplicate key")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "projects"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.CreateProject(&domproj.Project{IID: "p1", Name: "Test"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── UpdateProject ─────────────────────────────────────────────────────────────

func TestUpdateProject_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	projectCols := []string{"id", "iid", "name", "description", "meta_json", "created_at", "updated_at"}

	mock.ExpectBegin()
	// First SELECT — find by iid
	mock.ExpectQuery(`SELECT .* FROM "projects" WHERE iid`).
		WillReturnRows(sqlmock.NewRows(projectCols).AddRow(42, "p1", "Old", "", "", nil, nil))
	// UPDATE
	mock.ExpectExec(`UPDATE "projects"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	// Reload SELECT — find by id
	mock.ExpectQuery(`SELECT .* FROM "projects" WHERE id`).
		WillReturnRows(sqlmock.NewRows(projectCols).AddRow(42, "p1", "New", "", "", nil, nil))
	mock.ExpectCommit()

	result, err := repo.UpdateProject("p1", &domproj.Project{Name: "New"})
	assert.NoError(t, err)
	assert.Equal(t, "New", result.Name)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpdateProject_RollsBackWhenUpdateFails(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	projectCols := []string{"id", "iid", "name", "description", "meta_json", "created_at", "updated_at"}
	dbErr := errors.New("constraint violation")

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "projects" WHERE iid`).
		WillReturnRows(sqlmock.NewRows(projectCols).AddRow(42, "p1", "Old", "", "", nil, nil))
	mock.ExpectExec(`UPDATE "projects"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	result, err := repo.UpdateProject("p1", &domproj.Project{Name: "New"})
	assert.Nil(t, result)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpdateProject_ReturnsNotFoundWhenMissing(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "projects" WHERE iid`).
		WillReturnError(errors.New("record not found"))
	mock.ExpectRollback()

	_, err := repo.UpdateProject("nope", &domproj.Project{Name: "X"})
	assert.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── DeleteProject ─────────────────────────────────────────────────────────────

func TestDeleteProject_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "projects"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.DeleteProject("p1")
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteProject_RollsBackOnDeleteError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	dbErr := errors.New("fk violation")
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "projects"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.DeleteProject("p1")
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteProject_ReturnsNotFoundWhenZeroRows(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "projects"`).
		WillReturnResult(sqlmock.NewResult(0, 0)) // 0 rows affected
	mock.ExpectRollback()

	err := repo.DeleteProject("missing")
	assert.ErrorIs(t, err, domproj.ErrNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── CreateService ─────────────────────────────────────────────────────────────

func TestCreateService_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "services"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(10))
	mock.ExpectCommit()

	err := repo.CreateService(&domproj.Service{ProjectID: 1, IID: "svc1", Name: "S"})
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCreateService_RollsBackOnError(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	dbErr := errors.New("db error")
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "services"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	err := repo.CreateService(&domproj.Service{ProjectID: 1, IID: "svc1", Name: "S"})
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── UpdateService ─────────────────────────────────────────────────────────────

func TestUpdateService_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	svcCols := []string{"id", "project_id", "iid", "name", "description", "protocol", "http_base_url",
		"grpc_base_url", "http_urls_json", "grpc_methods_json", "created_at", "updated_at"}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "services" WHERE project_id`).
		WillReturnRows(sqlmock.NewRows(svcCols).AddRow(7, 1, "svc1", "Old", "", "http", "", "", "", "", nil, nil))
	mock.ExpectExec(`UPDATE "services"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT .* FROM "services" WHERE id`).
		WillReturnRows(sqlmock.NewRows(svcCols).AddRow(7, 1, "svc1", "New", "", "http", "", "", "", "", nil, nil))
	mock.ExpectCommit()

	result, err := repo.UpdateService(1, "svc1", &domproj.Service{Name: "New"})
	assert.NoError(t, err)
	assert.Equal(t, "New", result.Name)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUpdateService_RollsBackWhenUpdateFails(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	svcCols := []string{"id", "project_id", "iid", "name", "description", "protocol",
		"http_base_url", "grpc_base_url", "http_urls_json", "grpc_methods_json", "created_at", "updated_at"}
	dbErr := errors.New("fk error")

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "services" WHERE project_id`).
		WillReturnRows(sqlmock.NewRows(svcCols).AddRow(7, 1, "svc1", "Old", "", "http", "", "", "", "", nil, nil))
	mock.ExpectExec(`UPDATE "services"`).WillReturnError(dbErr)
	mock.ExpectRollback()

	result, err := repo.UpdateService(1, "svc1", &domproj.Service{Name: "New"})
	assert.Nil(t, result)
	assert.ErrorIs(t, err, dbErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

// ── DeleteService ─────────────────────────────────────────────────────────────

func TestDeleteService_CommitsTransaction(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "services"`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	err := repo.DeleteService(1, "svc1")
	assert.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteService_ReturnsNotFoundWhenZeroRows(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)
	repo := NewProjectRepository(db)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "services"`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	err := repo.DeleteService(1, "missing")
	assert.ErrorIs(t, err, domproj.ErrServiceNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}
