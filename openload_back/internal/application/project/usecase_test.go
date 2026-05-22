package project

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	domproj "openload-backend/internal/domain/project"
)

// mockProjRepo implements domproj.Repository via testify/mock.
type mockProjRepo struct{ mock.Mock }

func (m *mockProjRepo) ListProjects() ([]domproj.Project, error) {
	args := m.Called()
	return args.Get(0).([]domproj.Project), args.Error(1)
}
func (m *mockProjRepo) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]domproj.Project), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjRepo) GetProject(iid string) (*domproj.Project, error) {
	args := m.Called(iid)
	v, _ := args.Get(0).(*domproj.Project)
	return v, args.Error(1)
}
func (m *mockProjRepo) CreateProject(p *domproj.Project) error {
	return m.Called(p).Error(0)
}
func (m *mockProjRepo) UpdateProject(iid string, updates *domproj.Project) (*domproj.Project, error) {
	args := m.Called(iid, updates)
	v, _ := args.Get(0).(*domproj.Project)
	return v, args.Error(1)
}
func (m *mockProjRepo) DeleteProject(iid string) error {
	return m.Called(iid).Error(0)
}
func (m *mockProjRepo) ListServices(projectID uint) ([]domproj.Service, error) {
	args := m.Called(projectID)
	return args.Get(0).([]domproj.Service), args.Error(1)
}
func (m *mockProjRepo) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproj.Service, int64, error) {
	args := m.Called(projectID, page, pageSize)
	return args.Get(0).([]domproj.Service), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjRepo) GetService(projectID uint, iid string) (*domproj.Service, error) {
	args := m.Called(projectID, iid)
	v, _ := args.Get(0).(*domproj.Service)
	return v, args.Error(1)
}
func (m *mockProjRepo) CreateService(s *domproj.Service) error {
	return m.Called(s).Error(0)
}
func (m *mockProjRepo) UpdateService(projectID uint, serviceIID string, updates *domproj.Service) (*domproj.Service, error) {
	args := m.Called(projectID, serviceIID, updates)
	v, _ := args.Get(0).(*domproj.Service)
	return v, args.Error(1)
}
func (m *mockProjRepo) DeleteService(projectID uint, serviceIID string) error {
	return m.Called(projectID, serviceIID).Error(0)
}

// -- ListProjects -------------------------------------------------------------

func TestListProjects_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("ListProjects").Return([]domproj.Project{{IID: "p1", Name: "P1"}}, nil)
	uc := New(repo)

	projects, err := uc.ListProjects()
	require.NoError(t, err)
	require.Len(t, projects, 1)
	assert.Equal(t, "p1", projects[0].IID)
}

func TestListProjects_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("ListProjects").Return([]domproj.Project{}, errors.New("db down"))
	uc := New(repo)

	_, err := uc.ListProjects()
	assert.EqualError(t, err, "db down")
}

func TestListProjectsPaginated_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("ListProjectsPaginated", 1, 10).Return(
		[]domproj.Project{{IID: "p1"}}, int64(1), nil,
	)
	uc := New(repo)

	projects, total, err := uc.ListProjectsPaginated(1, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Len(t, projects, 1)
}

// -- GetProject ---------------------------------------------------------------

func TestGetProject_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("GetProject", "p1").Return(&domproj.Project{IID: "p1", Name: "P1"}, nil)
	uc := New(repo)

	p, err := uc.GetProject("p1")
	require.NoError(t, err)
	assert.Equal(t, "p1", p.IID)
}

func TestGetProject_NotFound_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("GetProject", "missing").Return((*domproj.Project)(nil), domproj.ErrNotFound)
	uc := New(repo)

	_, err := uc.GetProject("missing")
	assert.ErrorIs(t, err, domproj.ErrNotFound)
}

func TestGetProject_ParsesMetaJSON(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("GetProject", "p1").Return(
		&domproj.Project{IID: "p1", MetaJSON: `{"env":"prod"}`}, nil,
	)
	uc := New(repo)

	p, err := uc.GetProject("p1")
	require.NoError(t, err)
	assert.NotNil(t, p.Meta)
}

// -- CreateProject ------------------------------------------------------------

func TestCreateProject_EmptyIID_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	uc := New(&mockProjRepo{})
	_, err := uc.CreateProject(CreateProjectRequest{IID: "", Name: "Test"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateProject_InvalidIID_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	uc := New(&mockProjRepo{})
	// IID with uppercase — invalid
	_, err := uc.CreateProject(CreateProjectRequest{IID: "Bad-IID", Name: "Test"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateProject_IIDWithLeadingHyphen_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	uc := New(&mockProjRepo{})
	_, err := uc.CreateProject(CreateProjectRequest{IID: "-bad", Name: "Test"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateProject_EmptyName_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	uc := New(&mockProjRepo{})
	_, err := uc.CreateProject(CreateProjectRequest{IID: "valid", Name: ""})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateProject_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("CreateProject", mock.AnythingOfType("*project.Project")).Return(nil)
	uc := New(repo)

	p, err := uc.CreateProject(CreateProjectRequest{IID: "my-proj", Name: "My Project"})
	require.NoError(t, err)
	assert.Equal(t, "my-proj", p.IID)
	assert.Equal(t, "My Project", p.Name)
}

func TestCreateProject_DuplicateIID_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("CreateProject", mock.Anything).Return(errors.New("duplicate key value"))
	uc := New(repo)

	_, err := uc.CreateProject(CreateProjectRequest{IID: "p1", Name: "Test"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateProject_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("CreateProject", mock.Anything).Return(errors.New("connection refused"))
	uc := New(repo)

	_, err := uc.CreateProject(CreateProjectRequest{IID: "p1", Name: "Test"})
	assert.EqualError(t, err, "connection refused")
}

func TestCreateProject_ValidIIDSingleChar(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("CreateProject", mock.Anything).Return(nil)
	uc := New(repo)

	_, err := uc.CreateProject(CreateProjectRequest{IID: "a", Name: "Test"})
	require.NoError(t, err)
}

// -- UpdateProject ------------------------------------------------------------

func TestUpdateProject_EmptyName_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	uc := New(&mockProjRepo{})
	_, err := uc.UpdateProject("p1", UpdateProjectRequest{Name: ""})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestUpdateProject_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	updated := &domproj.Project{IID: "p1", Name: "Updated"}
	repo.On("UpdateProject", "p1", mock.Anything).Return(updated, nil)
	uc := New(repo)

	p, err := uc.UpdateProject("p1", UpdateProjectRequest{Name: "Updated"})
	require.NoError(t, err)
	assert.Equal(t, "Updated", p.Name)
}

func TestUpdateProject_InvalidNewIID_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	uc := New(&mockProjRepo{})
	_, err := uc.UpdateProject("p1", UpdateProjectRequest{Name: "Test", IID: "Bad-IID"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestUpdateProject_SameIID_NoValidation(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("UpdateProject", "p1", mock.Anything).Return(&domproj.Project{IID: "p1", Name: "Test"}, nil)
	uc := New(repo)

	_, err := uc.UpdateProject("p1", UpdateProjectRequest{Name: "Test", IID: "p1"})
	require.NoError(t, err)
}

// -- DeleteProject ------------------------------------------------------------

func TestDeleteProject_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("DeleteProject", "p1").Return(nil)
	uc := New(repo)

	require.NoError(t, uc.DeleteProject("p1"))
	repo.AssertExpectations(t)
}

func TestDeleteProject_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("DeleteProject", "p1").Return(errors.New("delete failed"))
	uc := New(repo)

	assert.Error(t, uc.DeleteProject("p1"))
}

// -- ListServices -------------------------------------------------------------

func TestListServices_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	repo.On("ListServices", uint(1)).Return([]domproj.Service{{IID: "s1"}}, nil)
	uc := New(repo)

	svcs, err := uc.ListServices("p1")
	require.NoError(t, err)
	assert.Len(t, svcs, 1)
}

func TestListServices_ProjectNotFound_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("GetProject", "missing").Return((*domproj.Project)(nil), domproj.ErrNotFound)
	uc := New(repo)

	_, err := uc.ListServices("missing")
	assert.ErrorIs(t, err, domproj.ErrNotFound)
}

// -- CreateService ------------------------------------------------------------

func TestCreateService_InvalidProtocol_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	uc := New(repo)

	_, err := uc.CreateService("p1", CreateServiceRequest{IID: "s1", Name: "S1", Protocol: "graphql"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateService_EmptyName_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	uc := New(repo)

	_, err := uc.CreateService("p1", CreateServiceRequest{IID: "s1", Name: "", Protocol: "http"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestCreateService_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	repo.On("CreateService", mock.AnythingOfType("*project.Service")).Return(nil)
	uc := New(repo)

	svc, err := uc.CreateService("p1", CreateServiceRequest{
		IID: "svc1", Name: "My Service", Protocol: "http",
	})
	require.NoError(t, err)
	assert.Equal(t, "svc1", svc.IID)
}

func TestCreateService_DuplicateIID_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	repo.On("CreateService", mock.Anything).Return(errors.New("unique constraint violated"))
	uc := New(repo)

	_, err := uc.CreateService("p1", CreateServiceRequest{IID: "s1", Name: "S1", Protocol: "grpc"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

// -- UpdateService ------------------------------------------------------------

func TestUpdateService_EmptyName_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	uc := New(repo)

	_, err := uc.UpdateService("p1", "s1", UpdateServiceRequest{Name: "", Protocol: "http"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestUpdateService_InvalidProtocol_ReturnsValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	uc := New(repo)

	_, err := uc.UpdateService("p1", "s1", UpdateServiceRequest{Name: "S1", Protocol: "soap"})
	var ve domproj.ValidationError
	assert.ErrorAs(t, err, &ve)
}

func TestUpdateService_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	updated := &domproj.Service{IID: "s1", Name: "Updated"}
	repo.On("UpdateService", uint(1), "s1", mock.Anything).Return(updated, nil)
	uc := New(repo)

	svc, err := uc.UpdateService("p1", "s1", UpdateServiceRequest{Name: "Updated", Protocol: "both"})
	require.NoError(t, err)
	assert.Equal(t, "Updated", svc.Name)
}

// -- DeleteService ------------------------------------------------------------

func TestDeleteService_Success(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	proj := &domproj.Project{ID: 1, IID: "p1"}
	repo.On("GetProject", "p1").Return(proj, nil)
	repo.On("DeleteService", uint(1), "s1").Return(nil)
	uc := New(repo)

	require.NoError(t, uc.DeleteService("p1", "s1"))
	repo.AssertExpectations(t)
}

func TestDeleteService_ProjectNotFound_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockProjRepo{}
	repo.On("GetProject", "missing").Return((*domproj.Project)(nil), domproj.ErrNotFound)
	uc := New(repo)

	err := uc.DeleteService("missing", "s1")
	assert.ErrorIs(t, err, domproj.ErrNotFound)
}
