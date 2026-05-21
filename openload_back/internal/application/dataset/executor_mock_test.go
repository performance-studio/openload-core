package dataset

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	domdataset "openload-backend/internal/domain/dataset"
	domproj "openload-backend/internal/domain/project"
)

// -- mock repo types ----------------------------------------------------------

type mockDatasetRepo struct{ mock.Mock }

func (m *mockDatasetRepo) Create(ctx context.Context, ds *domdataset.Dataset) error {
	return m.Called(ctx, ds).Error(0)
}
func (m *mockDatasetRepo) GetByID(ctx context.Context, id uint) (*domdataset.Dataset, error) {
	args := m.Called(ctx, id)
	if v := args.Get(0); v != nil {
		return v.(*domdataset.Dataset), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockDatasetRepo) GetByDatasetID(ctx context.Context, datasetID string) (*domdataset.Dataset, error) {
	args := m.Called(ctx, datasetID)
	if v := args.Get(0); v != nil {
		return v.(*domdataset.Dataset), args.Error(1)
	}
	return nil, args.Error(1)
}
func (m *mockDatasetRepo) List(ctx context.Context, filter *domdataset.ListFilter) ([]domdataset.Dataset, error) {
	args := m.Called(ctx, filter)
	return args.Get(0).([]domdataset.Dataset), args.Error(1)
}
func (m *mockDatasetRepo) Update(ctx context.Context, ds *domdataset.Dataset) error {
	return m.Called(ctx, ds).Error(0)
}
func (m *mockDatasetRepo) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

// noopProjectRepo satisfies domproj.Repository with no-op implementations.
type noopProjectRepo struct{}

func (n *noopProjectRepo) ListProjects() ([]domproj.Project, error)        { return nil, nil }
func (n *noopProjectRepo) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	return nil, 0, nil
}
func (n *noopProjectRepo) GetProject(iid string) (*domproj.Project, error) {
	return nil, errors.New("not found")
}
func (n *noopProjectRepo) CreateProject(p *domproj.Project) error { return nil }
func (n *noopProjectRepo) UpdateProject(iid string, updates *domproj.Project) (*domproj.Project, error) {
	return nil, nil
}
func (n *noopProjectRepo) DeleteProject(iid string) error { return nil }
func (n *noopProjectRepo) ListServices(projectID uint) ([]domproj.Service, error) {
	return nil, nil
}
func (n *noopProjectRepo) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproj.Service, int64, error) {
	return nil, 0, nil
}
func (n *noopProjectRepo) GetService(projectID uint, iid string) (*domproj.Service, error) {
	return nil, errors.New("not found")
}
func (n *noopProjectRepo) CreateService(s *domproj.Service) error { return nil }
func (n *noopProjectRepo) UpdateService(projectID uint, serviceIID string, updates *domproj.Service) (*domproj.Service, error) {
	return nil, nil
}
func (n *noopProjectRepo) DeleteService(projectID uint, serviceIID string) error { return nil }

// newMockDatasetUC builds a UseCase backed by the given mock repo.
func newMockDatasetUC(repo *mockDatasetRepo) *UseCase {
	return &UseCase{
		repo:         repo,
		projectRepo:  &noopProjectRepo{},
		regexCache:   newBoundedRegexCache(),
		executionSem: make(chan struct{}, maxConcurrentExecutions),
	}
}

func minimalDataset(id string) *domdataset.Dataset {
	return &domdataset.Dataset{
		DatasetID:      id,
		Name:           "Test",
		RoutesJSON:     `[{"method":"GET","path":"/"}]`,
		ExtractorsJSON: `[{"column":"id","extractor_type":"jsonpath","path":"$.id"}]`,
		ColumnsJSON:    `["id"]`,
		RowsJSON:       `[{"id":"1"}]`,
		Status:         domdataset.StatusDraft,
		CollectMode:    "repeat",
		RepeatCount:    1,
	}
}

// -- GetDataset ---------------------------------------------------------------

func TestGetDataset_RepoError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("GetByDatasetID", mock.Anything, "ds1").Return(nil, errors.New("not found"))
	uc := newMockDatasetUC(repo)
	_, err := uc.GetDataset(context.Background(), "ds1")
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestGetDataset_Success(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	ds := minimalDataset("ds_get_1")
	repo.On("GetByDatasetID", mock.Anything, "ds_get_1").Return(ds, nil)
	uc := newMockDatasetUC(repo)
	resp, err := uc.GetDataset(context.Background(), "ds_get_1")
	require.NoError(t, err)
	assert.Equal(t, "ds_get_1", resp.DatasetID)
	repo.AssertExpectations(t)
}

// -- ExecuteDataset -----------------------------------------------------------

func TestExecuteDataset_RepoError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("GetByDatasetID", mock.Anything, "ds1").Return(nil, errors.New("db error"))
	uc := newMockDatasetUC(repo)
	_, err := uc.ExecuteDataset(context.Background(), "ds1")
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestExecuteDataset_RunningStatus_ReturnsNotReady(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	ds := minimalDataset("ds_run")
	ds.Status = domdataset.StatusRunning
	repo.On("GetByDatasetID", mock.Anything, "ds_run").Return(ds, nil)
	uc := newMockDatasetUC(repo)
	_, err := uc.ExecuteDataset(context.Background(), "ds_run")
	assert.ErrorIs(t, err, domdataset.ErrDatasetNotReady)
	repo.AssertExpectations(t)
}

// -- RegenerateDataset --------------------------------------------------------

func TestRegenerateDataset_RepoError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("GetByDatasetID", mock.Anything, "ds2").Return(nil, errors.New("not found"))
	uc := newMockDatasetUC(repo)
	_, err := uc.RegenerateDataset(context.Background(), "ds2")
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestRegenerateDataset_RunningStatus_ReturnsNotReady(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	ds := minimalDataset("ds_regen_run")
	ds.Status = domdataset.StatusRunning
	repo.On("GetByDatasetID", mock.Anything, "ds_regen_run").Return(ds, nil)
	uc := newMockDatasetUC(repo)
	_, err := uc.RegenerateDataset(context.Background(), "ds_regen_run")
	assert.ErrorIs(t, err, domdataset.ErrDatasetNotReady)
	repo.AssertExpectations(t)
}

// -- CloneDataset -------------------------------------------------------------

func TestCloneDataset_RepoGetError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("GetByDatasetID", mock.Anything, "ds3").Return(nil, errors.New("not found"))
	uc := newMockDatasetUC(repo)
	_, err := uc.CloneDataset(context.Background(), "ds3")
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestCloneDataset_CreateError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	source := minimalDataset("ds_src")
	repo.On("GetByDatasetID", mock.Anything, "ds_src").Return(source, nil)
	repo.On("Create", mock.Anything, mock.AnythingOfType("*dataset.Dataset")).Return(errors.New("create failed"))
	uc := newMockDatasetUC(repo)
	_, err := uc.CloneDataset(context.Background(), "ds_src")
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestCloneDataset_DraftSource_EmptyRows(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	source := minimalDataset("ds_draft_src")
	source.Status = domdataset.StatusDraft
	source.ColumnsJSON = `["col1"]`
	source.RowsJSON = `[{"col1":"val"}]`
	repo.On("GetByDatasetID", mock.Anything, "ds_draft_src").Return(source, nil)
	repo.On("Create", mock.Anything, mock.MatchedBy(func(ds *domdataset.Dataset) bool {
		return ds.Status == domdataset.StatusDraft && ds.RowsJSON == "[]" && ds.ColumnsJSON == "[]"
	})).Return(nil)
	uc := newMockDatasetUC(repo)
	resp, err := uc.CloneDataset(context.Background(), "ds_draft_src")
	require.NoError(t, err)
	assert.Contains(t, resp.Name, "(copy)")
	repo.AssertExpectations(t)
}

func TestCloneDataset_CompletedSource_CopiesRows(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	source := minimalDataset("ds_comp_src")
	source.Status = domdataset.StatusCompleted
	source.ColumnsJSON = `["id"]`
	source.RowsJSON = `[{"id":"42"}]`
	source.RowCount = 1
	repo.On("GetByDatasetID", mock.Anything, "ds_comp_src").Return(source, nil)
	repo.On("Create", mock.Anything, mock.MatchedBy(func(ds *domdataset.Dataset) bool {
		return ds.Status == domdataset.StatusCompleted && ds.RowCount == 1
	})).Return(nil)
	uc := newMockDatasetUC(repo)
	resp, err := uc.CloneDataset(context.Background(), "ds_comp_src")
	require.NoError(t, err)
	assert.Equal(t, domdataset.StatusCompleted, resp.Status)
	repo.AssertExpectations(t)
}

// -- ListDatasets -------------------------------------------------------------

func TestListDatasets_RepoError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("List", mock.Anything, mock.Anything).Return([]domdataset.Dataset{}, errors.New("db error"))
	uc := newMockDatasetUC(repo)
	_, err := uc.ListDatasets(context.Background(), &ListDatasetsRequest{})
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestListDatasets_Success_ReturnsItems(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	datasets := []domdataset.Dataset{
		{DatasetID: "d1", Name: "First", ColumnsJSON: `["a"]`, Status: domdataset.StatusCompleted},
		{DatasetID: "d2", Name: "Second", ColumnsJSON: `["b"]`, Status: domdataset.StatusDraft},
	}
	repo.On("List", mock.Anything, mock.Anything).Return(datasets, nil)
	uc := newMockDatasetUC(repo)
	items, err := uc.ListDatasets(context.Background(), &ListDatasetsRequest{})
	require.NoError(t, err)
	assert.Len(t, items, 2)
	assert.Equal(t, "d1", items[0].DatasetID)
	repo.AssertExpectations(t)
}

func TestListDatasets_CorruptColumnsJSON_FallsBackToEmpty(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	datasets := []domdataset.Dataset{
		{DatasetID: "d3", ColumnsJSON: `not json`},
	}
	repo.On("List", mock.Anything, mock.Anything).Return(datasets, nil)
	uc := newMockDatasetUC(repo)
	items, err := uc.ListDatasets(context.Background(), &ListDatasetsRequest{})
	require.NoError(t, err)
	assert.Empty(t, items[0].Columns)
}

// -- DeleteDataset ------------------------------------------------------------

func TestDeleteDataset_RepoGetError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("GetByDatasetID", mock.Anything, "ds_del").Return(nil, errors.New("not found"))
	uc := newMockDatasetUC(repo)
	err := uc.DeleteDataset(context.Background(), "ds_del")
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestDeleteDataset_Success(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	ds := minimalDataset("ds_del_ok")
	ds.ID = 99
	repo.On("GetByDatasetID", mock.Anything, "ds_del_ok").Return(ds, nil)
	repo.On("Delete", mock.Anything, uint(99)).Return(nil)
	uc := newMockDatasetUC(repo)
	err := uc.DeleteDataset(context.Background(), "ds_del_ok")
	assert.NoError(t, err)
	repo.AssertExpectations(t)
}

// -- UpdateDataset ------------------------------------------------------------

func TestUpdateDataset_RepoGetError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("GetByDatasetID", mock.Anything, "ds_upd").Return(nil, errors.New("not found"))
	uc := newMockDatasetUC(repo)
	req := &UpdateDatasetRequest{
		DatasetConfig: DatasetConfig{
			Name:        "Updated",
			CollectMode: "repeat",
			RepeatCount: 1,
			Routes:      []map[string]interface{}{{"method": "GET", "path": "/"}},
			Extractors:  []DatasetExtractorRequest{{Column: "x", ExtractorType: "jsonpath", Path: "$.x"}},
		},
	}
	_, err := uc.UpdateDataset(context.Background(), "ds_upd", req)
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestUpdateDataset_ValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	ds := minimalDataset("ds_upd_val")
	repo.On("GetByDatasetID", mock.Anything, "ds_upd_val").Return(ds, nil)
	uc := newMockDatasetUC(repo)
	// Missing Name → ErrInvalidName
	req := &UpdateDatasetRequest{DatasetConfig: DatasetConfig{}}
	_, err := uc.UpdateDataset(context.Background(), "ds_upd_val", req)
	assert.ErrorIs(t, err, domdataset.ErrInvalidName)
	repo.AssertExpectations(t)
}

func TestUpdateDataset_Success(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	ds := minimalDataset("ds_upd_ok")
	repo.On("GetByDatasetID", mock.Anything, "ds_upd_ok").Return(ds, nil)
	repo.On("Update", mock.Anything, mock.AnythingOfType("*dataset.Dataset")).Return(nil)
	uc := newMockDatasetUC(repo)
	req := &UpdateDatasetRequest{
		DatasetConfig: DatasetConfig{
			Name:        "Updated Name",
			CollectMode: "repeat",
			RepeatCount: 2,
			Routes:      []map[string]interface{}{{"method": "POST", "path": "/api"}},
			Extractors:  []DatasetExtractorRequest{{Column: "id", ExtractorType: "jsonpath", Path: "$.id"}},
		},
	}
	resp, err := uc.UpdateDataset(context.Background(), "ds_upd_ok", req)
	require.NoError(t, err)
	assert.Equal(t, "Updated Name", resp.Name)
	repo.AssertExpectations(t)
}

// -- CreateDataset ------------------------------------------------------------

func TestCreateDataset_ValidationError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	uc := newMockDatasetUC(repo)
	req := &CreateDatasetRequest{DatasetConfig: DatasetConfig{}}
	_, err := uc.CreateDataset(context.Background(), req)
	assert.ErrorIs(t, err, domdataset.ErrInvalidName)
}

func TestCreateDataset_RepoError(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("Create", mock.Anything, mock.AnythingOfType("*dataset.Dataset")).Return(errors.New("db error"))
	uc := newMockDatasetUC(repo)
	req := &CreateDatasetRequest{
		DatasetConfig: DatasetConfig{
			Name:        "New Dataset",
			CollectMode: "repeat",
			RepeatCount: 1,
			Routes:      []map[string]interface{}{{"method": "GET", "path": "/"}},
			Extractors:  []DatasetExtractorRequest{{Column: "id", ExtractorType: "jsonpath", Path: "$.id"}},
		},
	}
	_, err := uc.CreateDataset(context.Background(), req)
	assert.Error(t, err)
	repo.AssertExpectations(t)
}

func TestCreateDataset_Success(t *testing.T) {
	t.Parallel()
	repo := &mockDatasetRepo{}
	repo.On("Create", mock.Anything, mock.AnythingOfType("*dataset.Dataset")).Return(nil)
	uc := newMockDatasetUC(repo)
	req := &CreateDatasetRequest{
		DatasetConfig: DatasetConfig{
			Name:        "Created Dataset",
			CollectMode: "repeat",
			RepeatCount: 3,
			Routes:      []map[string]interface{}{{"method": "GET", "path": "/items"}},
			Extractors:  []DatasetExtractorRequest{{Column: "id", ExtractorType: "jsonpath", Path: "$.id"}},
		},
	}
	resp, err := uc.CreateDataset(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "Created Dataset", resp.Name)
	assert.Equal(t, domdataset.StatusDraft, resp.Status)
	repo.AssertExpectations(t)
}
