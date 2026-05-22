package handlers

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appproj "openload-backend/internal/application/project"
	domproj "openload-backend/internal/domain/project"
)

// mockProjectRepo for handler tests (same as in usecase tests)
type mockProjRepoHandler struct{ mock.Mock }

func (m *mockProjRepoHandler) ListProjects() ([]domproj.Project, error) {
	args := m.Called()
	return args.Get(0).([]domproj.Project), args.Error(1)
}
func (m *mockProjRepoHandler) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]domproj.Project), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjRepoHandler) GetProject(iid string) (*domproj.Project, error) {
	args := m.Called(iid)
	v, _ := args.Get(0).(*domproj.Project)
	return v, args.Error(1)
}
func (m *mockProjRepoHandler) CreateProject(p *domproj.Project) error {
	return m.Called(p).Error(0)
}
func (m *mockProjRepoHandler) UpdateProject(iid string, updates *domproj.Project) (*domproj.Project, error) {
	args := m.Called(iid, updates)
	v, _ := args.Get(0).(*domproj.Project)
	return v, args.Error(1)
}
func (m *mockProjRepoHandler) DeleteProject(iid string) error {
	return m.Called(iid).Error(0)
}
func (m *mockProjRepoHandler) ListServices(projectID uint) ([]domproj.Service, error) {
	args := m.Called(projectID)
	return args.Get(0).([]domproj.Service), args.Error(1)
}
func (m *mockProjRepoHandler) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproj.Service, int64, error) {
	args := m.Called(projectID, page, pageSize)
	return args.Get(0).([]domproj.Service), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjRepoHandler) GetService(projectID uint, iid string) (*domproj.Service, error) {
	args := m.Called(projectID, iid)
	v, _ := args.Get(0).(*domproj.Service)
	return v, args.Error(1)
}
func (m *mockProjRepoHandler) CreateService(s *domproj.Service) error {
	return m.Called(s).Error(0)
}
func (m *mockProjRepoHandler) UpdateService(projectID uint, serviceIID string, updates *domproj.Service) (*domproj.Service, error) {
	args := m.Called(projectID, serviceIID, updates)
	v, _ := args.Get(0).(*domproj.Service)
	return v, args.Error(1)
}
func (m *mockProjRepoHandler) DeleteService(projectID uint, serviceIID string) error {
	return m.Called(projectID, serviceIID).Error(0)
}

func newProjectApp(repo *mockProjRepoHandler) *fiber.App {
	app := fiber.New()
	uc := appproj.New(repo)
	h := NewProjectHandler(uc)
	app.Get("/projects", h.ListProjects)
	app.Post("/projects", h.CreateProject)
	app.Get("/projects/:project_iid", h.GetProject)
	app.Put("/projects/:project_iid", h.UpdateProject)
	app.Delete("/projects/:project_iid", h.DeleteProject)
	app.Get("/projects/:project_iid/services", h.ListServices)
	app.Post("/projects/:project_iid/services", h.CreateService)
	app.Get("/projects/:project_iid/services/:service_iid", h.GetService)
	app.Put("/projects/:project_iid/services/:service_iid", h.UpdateService)
	app.Delete("/projects/:project_iid/services/:service_iid", h.DeleteService)
	return app
}

// -- ListProjects ---------------------------------------------------------------

func TestListProjects_NoParams_ReturnsList(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("ListProjects").Return([]domproj.Project{{IID: "p1", Name: "P1"}}, nil)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestListProjects_WithPagination_ReturnsPaginatedResponse(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("ListProjectsPaginated", 1, 10).Return(
		[]domproj.Project{{IID: "p1", Name: "P1"}}, int64(5), nil,
	)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects?page=1&page_size=10", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestListProjects_RepoError_Returns500(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("ListProjects").Return([]domproj.Project{}, errors.New("db error"))
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusInternalServerError, resp.StatusCode)
}

// -- GetProject -----------------------------------------------------------------

func TestGetProject_Found_ReturnsProject(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{IID: "p1", Name: "P1"}, nil)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects/p1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestGetProject_NotFound_Returns404(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "missing").Return((*domproj.Project)(nil), domproj.ErrNotFound)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects/missing", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

// -- CreateProject --------------------------------------------------------------

func TestCreateProject_ValidPayload_Returns201(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("CreateProject", mock.AnythingOfType("*project.Project")).Return(nil)
	app := newProjectApp(repo)

	body := `{"iid":"p1","name":"P1"}`
	req := httptest.NewRequest("POST", "/projects", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusCreated, resp.StatusCode)
}

func TestCreateProject_EmptyIID_Returns400(t *testing.T) {
	repo := &mockProjRepoHandler{}
	app := newProjectApp(repo)

	body := `{"iid":"","name":"P1"}`
	req := httptest.NewRequest("POST", "/projects", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

func TestCreateProject_DuplicateIID_Returns400(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("CreateProject", mock.Anything).Return(errors.New("duplicate key"))
	app := newProjectApp(repo)

	body := `{"iid":"p1","name":"P1"}`
	req := httptest.NewRequest("POST", "/projects", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

// -- UpdateProject --------------------------------------------------------------

func TestUpdateProject_ValidPayload_ReturnsUpdated(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("UpdateProject", "p1", mock.Anything).Return(
		&domproj.Project{IID: "p1", Name: "Updated"}, nil,
	)
	app := newProjectApp(repo)

	body := `{"name":"Updated"}`
	req := httptest.NewRequest("PUT", "/projects/p1", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

// -- DeleteProject --------------------------------------------------------------

func TestDeleteProject_Success_Returns204(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("DeleteProject", "p1").Return(nil)
	app := newProjectApp(repo)

	req := httptest.NewRequest("DELETE", "/projects/p1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNoContent, resp.StatusCode)
}

// -- ListServices ---------------------------------------------------------------

func TestListServices_Success_ReturnsList(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	repo.On("ListServices", uint(1)).Return([]domproj.Service{{IID: "s1"}}, nil)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects/p1/services", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestListServices_ProjectNotFound_Returns404(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "missing").Return((*domproj.Project)(nil), domproj.ErrNotFound)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects/missing/services", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

// -- GetService -----------------------------------------------------------------

func TestGetService_Found_ReturnsService(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	repo.On("GetService", uint(1), "s1").Return(&domproj.Service{IID: "s1"}, nil)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects/p1/services/s1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestGetService_ServiceNotFound_Returns404(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	repo.On("GetService", uint(1), "missing").Return((*domproj.Service)(nil), domproj.ErrServiceNotFound)
	app := newProjectApp(repo)

	req := httptest.NewRequest("GET", "/projects/p1/services/missing", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

// -- CreateService --------------------------------------------------------------

func TestCreateService_ValidPayload_Returns201(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	repo.On("CreateService", mock.AnythingOfType("*project.Service")).Return(nil)
	app := newProjectApp(repo)

	body := `{"iid":"s1","name":"S1","protocol":"http"}`
	req := httptest.NewRequest("POST", "/projects/p1/services", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusCreated, resp.StatusCode)
}

func TestCreateService_InvalidProtocol_Returns400(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	app := newProjectApp(repo)

	body := `{"iid":"s1","name":"S1","protocol":"invalid"}`
	req := httptest.NewRequest("POST", "/projects/p1/services", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
}

// -- UpdateService --------------------------------------------------------------

func TestUpdateService_ValidPayload_ReturnsUpdated(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	repo.On("UpdateService", uint(1), "s1", mock.Anything).Return(
		&domproj.Service{IID: "s1", Name: "Updated"}, nil,
	)
	app := newProjectApp(repo)

	body := `{"name":"Updated","protocol":"grpc"}`
	req := httptest.NewRequest("PUT", "/projects/p1/services/s1", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

// -- DeleteService --------------------------------------------------------------

func TestDeleteService_Success_Returns204(t *testing.T) {
	repo := &mockProjRepoHandler{}
	repo.On("GetProject", "p1").Return(&domproj.Project{ID: 1, IID: "p1"}, nil)
	repo.On("DeleteService", uint(1), "s1").Return(nil)
	app := newProjectApp(repo)

	req := httptest.NewRequest("DELETE", "/projects/p1/services/s1", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNoContent, resp.StatusCode)
}
