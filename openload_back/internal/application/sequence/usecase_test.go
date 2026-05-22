package sequence

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	domproj "openload-backend/internal/domain/project"
	domseq "openload-backend/internal/domain/sequence"
)

var ctx = context.Background()

// -- mocks -------------------------------------------------------------------

type mockSeqRepo struct{ mock.Mock }

func (m *mockSeqRepo) Create(ctx context.Context, seq *domseq.Sequence) error {
	return m.Called(ctx, seq).Error(0)
}
func (m *mockSeqRepo) GetByID(ctx context.Context, id uint) (*domseq.Sequence, error) {
	args := m.Called(ctx, id)
	v, _ := args.Get(0).(*domseq.Sequence)
	return v, args.Error(1)
}
func (m *mockSeqRepo) GetBySequenceID(ctx context.Context, sequenceID string) (*domseq.Sequence, error) {
	args := m.Called(ctx, sequenceID)
	v, _ := args.Get(0).(*domseq.Sequence)
	return v, args.Error(1)
}
func (m *mockSeqRepo) List(ctx context.Context, filter *domseq.ListFilter) ([]domseq.Sequence, error) {
	args := m.Called(ctx, filter)
	return args.Get(0).([]domseq.Sequence), args.Error(1)
}
func (m *mockSeqRepo) Update(ctx context.Context, seq *domseq.Sequence) error {
	return m.Called(ctx, seq).Error(0)
}
func (m *mockSeqRepo) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}

type mockProjRepoSeq struct{ mock.Mock }

func (m *mockProjRepoSeq) ListProjects() ([]domproj.Project, error) {
	args := m.Called()
	return args.Get(0).([]domproj.Project), args.Error(1)
}
func (m *mockProjRepoSeq) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	args := m.Called(page, pageSize)
	return args.Get(0).([]domproj.Project), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjRepoSeq) GetProject(iid string) (*domproj.Project, error) {
	args := m.Called(iid)
	v, _ := args.Get(0).(*domproj.Project)
	return v, args.Error(1)
}
func (m *mockProjRepoSeq) CreateProject(p *domproj.Project) error {
	return m.Called(p).Error(0)
}
func (m *mockProjRepoSeq) UpdateProject(iid string, updates *domproj.Project) (*domproj.Project, error) {
	args := m.Called(iid, updates)
	v, _ := args.Get(0).(*domproj.Project)
	return v, args.Error(1)
}
func (m *mockProjRepoSeq) DeleteProject(iid string) error {
	return m.Called(iid).Error(0)
}
func (m *mockProjRepoSeq) ListServices(projectID uint) ([]domproj.Service, error) {
	args := m.Called(projectID)
	return args.Get(0).([]domproj.Service), args.Error(1)
}
func (m *mockProjRepoSeq) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproj.Service, int64, error) {
	args := m.Called(projectID, page, pageSize)
	return args.Get(0).([]domproj.Service), args.Get(1).(int64), args.Error(2)
}
func (m *mockProjRepoSeq) GetService(projectID uint, iid string) (*domproj.Service, error) {
	args := m.Called(projectID, iid)
	v, _ := args.Get(0).(*domproj.Service)
	return v, args.Error(1)
}
func (m *mockProjRepoSeq) CreateService(s *domproj.Service) error {
	return m.Called(s).Error(0)
}
func (m *mockProjRepoSeq) UpdateService(projectID uint, serviceIID string, updates *domproj.Service) (*domproj.Service, error) {
	args := m.Called(projectID, serviceIID, updates)
	v, _ := args.Get(0).(*domproj.Service)
	return v, args.Error(1)
}
func (m *mockProjRepoSeq) DeleteService(projectID uint, serviceIID string) error {
	return m.Called(projectID, serviceIID).Error(0)
}

func newUC(seqRepo *mockSeqRepo, projRepo *mockProjRepoSeq) *UseCase {
	return NewUseCase(seqRepo, projRepo)
}

var validStep = domseq.Step{Order: 1, Name: "Step 1", Method: "GET", Path: "/health"}

// -- CreateSequence -----------------------------------------------------------

func TestCreateSequence_EmptyName_ReturnsErrInvalidName(t *testing.T) {
	t.Parallel()
	uc := newUC(&mockSeqRepo{}, &mockProjRepoSeq{})
	_, err := uc.CreateSequence(ctx, &CreateSequenceRequest{Steps: []domseq.Step{validStep}})
	assert.ErrorIs(t, err, domseq.ErrInvalidName)
}

func TestCreateSequence_EmptySteps_ReturnsErrInvalidSteps(t *testing.T) {
	t.Parallel()
	uc := newUC(&mockSeqRepo{}, &mockProjRepoSeq{})
	_, err := uc.CreateSequence(ctx, &CreateSequenceRequest{Name: "Seq1", Steps: []domseq.Step{}})
	assert.ErrorIs(t, err, domseq.ErrInvalidSteps)
}

func TestCreateSequence_Success(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("Create", ctx, mock.AnythingOfType("*sequence.Sequence")).Return(nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	resp, err := uc.CreateSequence(ctx, &CreateSequenceRequest{
		Name:  "Seq1",
		Steps: []domseq.Step{validStep},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "Seq1", resp.Name)
	assert.Len(t, resp.Steps, 1)
}

func TestCreateSequence_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("Create", ctx, mock.Anything).Return(errors.New("db error"))
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	_, err := uc.CreateSequence(ctx, &CreateSequenceRequest{Name: "Seq1", Steps: []domseq.Step{validStep}})
	assert.Error(t, err)
}

func TestCreateSequence_WithProjectIID_ResolvesProject(t *testing.T) {
	t.Parallel()
	projID := uint(42)
	projRepo := &mockProjRepoSeq{}
	projRepo.On("GetProject", "proj1").Return(&domproj.Project{ID: projID, IID: "proj1"}, nil)

	seqRepo := &mockSeqRepo{}
	seqRepo.On("Create", ctx, mock.AnythingOfType("*sequence.Sequence")).Return(nil)
	uc := newUC(seqRepo, projRepo)

	resp, err := uc.CreateSequence(ctx, &CreateSequenceRequest{
		Name:       "Seq1",
		Steps:      []domseq.Step{validStep},
		ProjectIID: "proj1",
	})
	require.NoError(t, err)
	assert.Equal(t, "proj1", resp.ProjectIID)
}

func TestCreateSequence_ProjectNotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	projRepo := &mockProjRepoSeq{}
	projRepo.On("GetProject", "missing").Return((*domproj.Project)(nil), errors.New("not found"))
	uc := newUC(&mockSeqRepo{}, projRepo)

	_, err := uc.CreateSequence(ctx, &CreateSequenceRequest{
		Name:       "Seq1",
		Steps:      []domseq.Step{validStep},
		ProjectIID: "missing",
	})
	assert.Error(t, err)
}

func TestCreateSequence_ServiceNotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	projRepo := &mockProjRepoSeq{}
	proj := &domproj.Project{ID: 1, IID: "proj1", Services: []domproj.Service{{ID: 10, IID: "svc1"}}}
	projRepo.On("GetProject", "proj1").Return(proj, nil)
	uc := newUC(&mockSeqRepo{}, projRepo)

	_, err := uc.CreateSequence(ctx, &CreateSequenceRequest{
		Name:       "Seq1",
		Steps:      []domseq.Step{validStep},
		ProjectIID: "proj1",
		ServiceIID: "missing-svc",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "service not found")
}

// -- GetSequence --------------------------------------------------------------

func TestGetSequence_NotFound_ReturnsErrSequenceNotFound(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("GetBySequenceID", ctx, "missing").Return((*domseq.Sequence)(nil), nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	_, err := uc.GetSequence(ctx, "missing")
	assert.ErrorIs(t, err, domseq.ErrSequenceNotFound)
}

func TestGetSequence_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("GetBySequenceID", ctx, "seq1").Return((*domseq.Sequence)(nil), errors.New("db error"))
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	_, err := uc.GetSequence(ctx, "seq1")
	assert.Error(t, err)
}

func TestGetSequence_Success(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seq := &domseq.Sequence{
		SequenceID: "seq_1",
		Name:       "Seq1",
		StepsJSON:  `[{"order":1,"name":"step1","method":"GET","path":"/"}]`,
	}
	seqRepo.On("GetBySequenceID", ctx, "seq_1").Return(seq, nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	resp, err := uc.GetSequence(ctx, "seq_1")
	require.NoError(t, err)
	assert.Equal(t, "seq_1", resp.SequenceID)
	assert.Equal(t, "Seq1", resp.Name)
}

func TestGetSequence_InvalidStepsJSON_ReturnsEmptySteps(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seq := &domseq.Sequence{SequenceID: "seq_1", Name: "Seq1", StepsJSON: "not json"}
	seqRepo.On("GetBySequenceID", ctx, "seq_1").Return(seq, nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	resp, err := uc.GetSequence(ctx, "seq_1")
	require.NoError(t, err)
	assert.Empty(t, resp.Steps)
}

// -- ListSequences ------------------------------------------------------------

func TestListSequences_NoFilter_ReturnsAll(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqs := []domseq.Sequence{
		{SequenceID: "seq_1", Name: "S1", StepsJSON: "[]"},
		{SequenceID: "seq_2", Name: "S2", StepsJSON: "[]"},
	}
	seqRepo.On("List", ctx, mock.Anything).Return(seqs, nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	result, err := uc.ListSequences(ctx, &ListSequencesRequest{Limit: 10})
	require.NoError(t, err)
	assert.Len(t, result, 2)
}

func TestListSequences_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("List", ctx, mock.Anything).Return([]domseq.Sequence{}, errors.New("db error"))
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	_, err := uc.ListSequences(ctx, &ListSequencesRequest{})
	assert.Error(t, err)
}

func TestListSequences_WithProjectIID_FiltersToProject(t *testing.T) {
	t.Parallel()
	projID := uint(1)
	projRepo := &mockProjRepoSeq{}
	projRepo.On("GetProject", "proj1").Return(&domproj.Project{ID: projID, IID: "proj1"}, nil)
	seqRepo := &mockSeqRepo{}
	seqRepo.On("List", ctx, mock.MatchedBy(func(f *domseq.ListFilter) bool {
		return f.ProjectID != nil && *f.ProjectID == projID
	})).Return([]domseq.Sequence{{SequenceID: "seq_1", StepsJSON: "[]"}}, nil)
	uc := newUC(seqRepo, projRepo)

	result, err := uc.ListSequences(ctx, &ListSequencesRequest{ProjectIID: "proj1"})
	require.NoError(t, err)
	assert.Len(t, result, 1)
}

// -- UpdateSequence -----------------------------------------------------------

func TestUpdateSequence_NotFound_ReturnsErrSequenceNotFound(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("GetBySequenceID", ctx, "missing").Return((*domseq.Sequence)(nil), nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	_, err := uc.UpdateSequence(ctx, "missing", &UpdateSequenceRequest{Steps: []domseq.Step{validStep}})
	assert.ErrorIs(t, err, domseq.ErrSequenceNotFound)
}

func TestUpdateSequence_Success(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	existing := &domseq.Sequence{SequenceID: "seq_1", Name: "Old", StepsJSON: "[]"}
	seqRepo.On("GetBySequenceID", ctx, "seq_1").Return(existing, nil)
	seqRepo.On("Update", ctx, mock.AnythingOfType("*sequence.Sequence")).Return(nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	resp, err := uc.UpdateSequence(ctx, "seq_1", &UpdateSequenceRequest{
		Name:  "New Name",
		Steps: []domseq.Step{validStep},
	})
	require.NoError(t, err)
	assert.Equal(t, "New Name", resp.Name)
}

// -- DeleteSequence -----------------------------------------------------------

func TestDeleteSequence_NotFound_ReturnsErrSequenceNotFound(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seqRepo.On("GetBySequenceID", ctx, "missing").Return((*domseq.Sequence)(nil), nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	err := uc.DeleteSequence(ctx, "missing")
	assert.ErrorIs(t, err, domseq.ErrSequenceNotFound)
}

func TestDeleteSequence_Success(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seq := &domseq.Sequence{ID: 5, SequenceID: "seq_1"}
	seqRepo.On("GetBySequenceID", ctx, "seq_1").Return(seq, nil)
	seqRepo.On("Delete", ctx, uint(5)).Return(nil)
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	require.NoError(t, uc.DeleteSequence(ctx, "seq_1"))
	seqRepo.AssertExpectations(t)
}

func TestDeleteSequence_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	seqRepo := &mockSeqRepo{}
	seq := &domseq.Sequence{ID: 5, SequenceID: "seq_1"}
	seqRepo.On("GetBySequenceID", ctx, "seq_1").Return(seq, nil)
	seqRepo.On("Delete", ctx, uint(5)).Return(errors.New("delete failed"))
	uc := newUC(seqRepo, &mockProjRepoSeq{})

	assert.Error(t, uc.DeleteSequence(ctx, "seq_1"))
}
