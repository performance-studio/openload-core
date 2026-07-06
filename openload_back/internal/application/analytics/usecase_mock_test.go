package analytics

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// mockAnalyticsRepo implements domanalytics.Repository using testify/mock.
type mockAnalyticsRepo struct{ mock.Mock }

func (m *mockAnalyticsRepo) ListRuns() ([]domanalytics.Run, error) {
	args := m.Called()
	return args.Get(0).([]domanalytics.Run), args.Error(1)
}
func (m *mockAnalyticsRepo) ListRunsPaginated(filter domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	args := m.Called(filter)
	v, _ := args.Get(0).(*domanalytics.PaginatedRuns)
	return v, args.Error(1)
}
func (m *mockAnalyticsRepo) GetRun(runID string) (*domanalytics.Run, error) {
	args := m.Called(runID)
	v, _ := args.Get(0).(*domanalytics.Run)
	return v, args.Error(1)
}
func (m *mockAnalyticsRepo) ListRunsByIDs(runIDs []string) ([]domanalytics.Run, error) {
	args := m.Called(runIDs)
	return args.Get(0).([]domanalytics.Run), args.Error(1)
}
func (m *mockAnalyticsRepo) ListRunIDsInRange(fromID, toID string) ([]string, error) {
	args := m.Called(fromID, toID)
	return args.Get(0).([]string), args.Error(1)
}
func (m *mockAnalyticsRepo) GetRunRequestStats(runID string) ([]domanalytics.RequestStat, error) {
	args := m.Called(runID)
	return args.Get(0).([]domanalytics.RequestStat), args.Error(1)
}
func (m *mockAnalyticsRepo) GetRequestStatsByPrimaryIDs(primaryIDs []uint) (map[uint][]domanalytics.RequestStat, error) {
	args := m.Called(primaryIDs)
	return args.Get(0).(map[uint][]domanalytics.RequestStat), args.Error(1)
}
func (m *mockAnalyticsRepo) CreateRun(run *domanalytics.Run) error {
	return m.Called(run).Error(0)
}
func (m *mockAnalyticsRepo) UpdateRun(run *domanalytics.Run) error {
	return m.Called(run).Error(0)
}
func (m *mockAnalyticsRepo) CreateRequestStats(stats []domanalytics.RequestStat) error {
	return m.Called(stats).Error(0)
}
func (m *mockAnalyticsRepo) CountRuns() (int64, error) {
	args := m.Called()
	return args.Get(0).(int64), args.Error(1)
}
func (m *mockAnalyticsRepo) CountRunsByStatus(status string) (int64, error) {
	args := m.Called(status)
	return args.Get(0).(int64), args.Error(1)
}
func (m *mockAnalyticsRepo) DeleteRun(runID string) error {
	return m.Called(runID).Error(0)
}
func (m *mockAnalyticsRepo) DeleteRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	args := m.Called(scheduledRunID)
	v, _ := args.Get(0).([]string)
	return v, args.Error(1)
}
func (m *mockAnalyticsRepo) GetRunsByScheduledRunIDPaginated(scheduledRunID string, page, pageSize int) ([]string, int, error) {
	args := m.Called(scheduledRunID, page, pageSize)
	return args.Get(0).([]string), args.Int(1), args.Error(2)
}
func (m *mockAnalyticsRepo) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	args := m.Called(projectIID, serviceIID)
	v, _ := args.Get(0).([]string)
	return v, args.Error(1)
}
func (m *mockAnalyticsRepo) ListRunIDsForRetention(cutoff time.Time) ([]string, error) {
	args := m.Called(cutoff)
	v, _ := args.Get(0).([]string)
	return v, args.Error(1)
}
func (m *mockAnalyticsRepo) ListRunIDsForPurge(cutoff time.Time) ([]string, error) {
	args := m.Called(cutoff)
	v, _ := args.Get(0).([]string)
	return v, args.Error(1)
}

// mockAnalyticsTSRepo implements domanalytics.TimeSeriesRepository using testify/mock.
type mockAnalyticsTSRepo struct{ mock.Mock }

func (m *mockAnalyticsTSRepo) GetRunHistory(runID string) ([]domanalytics.HistoryData, error) {
	args := m.Called(runID)
	return args.Get(0).([]domanalytics.HistoryData), args.Error(1)
}
func (m *mockAnalyticsTSRepo) HasHistory(runID string) (bool, error) {
	args := m.Called(runID)
	return args.Bool(0), args.Error(1)
}
func (m *mockAnalyticsTSRepo) HasHistoryBatch(runIDs []string) (map[string]bool, error) {
	args := m.Called(runIDs)
	return args.Get(0).(map[string]bool), args.Error(1)
}
func (m *mockAnalyticsTSRepo) CreateHistory(runID string, history []domanalytics.HistoryData) error {
	return m.Called(runID, history).Error(0)
}
func (m *mockAnalyticsTSRepo) CreateErrorEvents(runID string, events []domanalytics.ErrorEvent) error {
	return m.Called(runID, events).Error(0)
}
func (m *mockAnalyticsTSRepo) GetRunErrorEvents(runID string) ([]domanalytics.ErrorEvent, error) {
	args := m.Called(runID)
	return args.Get(0).([]domanalytics.ErrorEvent), args.Error(1)
}
func (m *mockAnalyticsTSRepo) GetRunErrorEventsPaginated(runID string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	args := m.Called(runID, offset, limit)
	return args.Get(0).([]domanalytics.ErrorEvent), args.Error(1)
}
func (m *mockAnalyticsTSRepo) GetRunErrorEventsCount(runID string) (int, error) {
	args := m.Called(runID)
	return args.Int(0), args.Error(1)
}
func (m *mockAnalyticsTSRepo) DeleteRunData(runID string) error {
	return m.Called(runID).Error(0)
}
func (m *mockAnalyticsTSRepo) DeleteRunDataBatch(runIDs []string) error {
	return m.Called(runIDs).Error(0)
}

func newMockUC(repo *mockAnalyticsRepo, tsRepo *mockAnalyticsTSRepo) *Usecase {
	return newMockUCWithArchiver(repo, tsRepo, domanalytics.NoopArchiver{})
}

func newMockUCWithArchiver(repo *mockAnalyticsRepo, tsRepo *mockAnalyticsTSRepo, archiver domanalytics.RunArchiver) *Usecase {
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	return New(repo, tsRepo, runners, cm, pr, nil, archiver)
}

// -- ListRuns -----------------------------------------------------------------

func TestMockListRuns_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("ListRuns").Return([]domanalytics.Run{}, errors.New("db down"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.ListRuns()
	assert.EqualError(t, err, "db down")
}

func TestMockListRuns_TSRepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("ListRuns").Return([]domanalytics.Run{{RunID: "run_1"}}, nil)
	tsRepo.On("HasHistoryBatch", []string{"run_1"}).Return(map[string]bool{}, errors.New("ch down"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.ListRuns()
	assert.Error(t, err)
}

func TestMockListRuns_SetsHasReport(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("ListRuns").Return([]domanalytics.Run{{RunID: "run_1"}}, nil)
	tsRepo.On("HasHistoryBatch", []string{"run_1"}).Return(map[string]bool{"run_1": true}, nil)
	uc := newMockUC(repo, tsRepo)

	runs, err := uc.ListRuns()
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.True(t, runs[0].HasReport)
}

// -- GetRun -------------------------------------------------------------------

func TestMockGetRun_NotFound_ReturnsError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("GetRun", "missing").Return((*domanalytics.Run)(nil), errors.New("not found"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.GetRun("missing")
	assert.Error(t, err)
}

func TestMockGetRun_TSRepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	run := &domanalytics.Run{RunID: "run_1"}
	repo.On("GetRun", "run_1").Return(run, nil)
	tsRepo.On("HasHistory", "run_1").Return(false, errors.New("ch error"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.GetRun("run_1")
	assert.Error(t, err)
}

func TestMockGetRun_Success_SetsHasReport(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	run := &domanalytics.Run{RunID: "run_2", Status: domanalytics.RunStatusCompleted}
	repo.On("GetRun", "run_2").Return(run, nil)
	tsRepo.On("HasHistory", "run_2").Return(true, nil)
	uc := newMockUC(repo, tsRepo)

	got, err := uc.GetRun("run_2")
	require.NoError(t, err)
	assert.True(t, got.HasReport)
}

// -- CountRuns ----------------------------------------------------------------

func TestMockCountRuns_ReturnsCount(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("CountRuns").Return(int64(7), nil)
	uc := newMockUC(repo, tsRepo)

	count, err := uc.CountRuns()
	require.NoError(t, err)
	assert.Equal(t, int64(7), count)
}

func TestMockCountRuns_Error_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("CountRuns").Return(int64(0), errors.New("db error"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.CountRuns()
	assert.Error(t, err)
}

// -- DeleteRun ----------------------------------------------------------------

func TestMockDeleteRun_Success(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	tsRepo.On("DeleteRunData", "run_1").Return(nil)
	repo.On("DeleteRun", "run_1").Return(nil)
	uc := newMockUC(repo, tsRepo)

	require.NoError(t, uc.DeleteRun("run_1"))
	repo.AssertExpectations(t)
	tsRepo.AssertExpectations(t)
}

func TestMockDeleteRun_TSError_ShortCircuits(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	tsRepo.On("DeleteRunData", "run_1").Return(errors.New("ch error"))
	uc := newMockUC(repo, tsRepo)

	assert.Error(t, uc.DeleteRun("run_1"))
	repo.AssertNotCalled(t, "DeleteRun")
}

// -- BulkDeleteScheduledRunExecutions -----------------------------------------

func TestMockBulkDelete_NoRuns_SkipsTSDelete(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("DeleteRunsByScheduledRunID", "sched_1").Return([]string{}, nil)
	uc := newMockUC(repo, tsRepo)

	require.NoError(t, uc.BulkDeleteScheduledRunExecutions("sched_1"))
	tsRepo.AssertNotCalled(t, "DeleteRunDataBatch")
}

func TestMockBulkDelete_WithRuns_DeletesBatch(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("DeleteRunsByScheduledRunID", "sched_2").Return([]string{"run_a", "run_b"}, nil)
	tsRepo.On("DeleteRunDataBatch", []string{"run_a", "run_b"}).Return(nil)
	uc := newMockUC(repo, tsRepo)

	require.NoError(t, uc.BulkDeleteScheduledRunExecutions("sched_2"))
	tsRepo.AssertExpectations(t)
}

func TestMockBulkDelete_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("DeleteRunsByScheduledRunID", "sched_3").Return([]string(nil), errors.New("db error"))
	uc := newMockUC(repo, tsRepo)

	assert.Error(t, uc.BulkDeleteScheduledRunExecutions("sched_3"))
}

// -- CreateRunDraft -----------------------------------------------------------

func TestMockCreateRunDraft_InvalidRequest_ReturnsError(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	_, err := uc.CreateRunDraft(CreateRunRequest{}, nil)
	assert.Error(t, err)
}

func TestMockCreateRunDraft_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("CreateRun", mock.Anything).Return(errors.New("insert failed"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.CreateRunDraft(buildValidRequest(), nil)
	assert.Error(t, err)
}

func TestMockCreateRunDraft_WithScheduledRunID(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("CreateRun", mock.AnythingOfType("*analytics.Run")).Return(nil)
	uc := newMockUC(repo, tsRepo)

	schedID := "sched_xyz"
	run, err := uc.CreateRunDraft(buildValidRequest(), &schedID)
	require.NoError(t, err)
	require.NotNil(t, run.ScheduledRunID)
	assert.Equal(t, "sched_xyz", *run.ScheduledRunID)
}

// -- GetRunHistory ------------------------------------------------------------

func TestMockGetRunHistory_DelegatesToTSRepo(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	tsRepo.On("GetRunHistory", "run_1").Return([]domanalytics.HistoryData{{UserCount: 10}}, nil)
	uc := newMockUC(repo, tsRepo)

	history, err := uc.GetRunHistory("run_1")
	require.NoError(t, err)
	require.Len(t, history, 1)
	assert.Equal(t, 10, history[0].UserCount)
}

// -- GetRunRequestStats -------------------------------------------------------

func TestMockGetRunRequestStats_NoRole_ReturnsAll(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	stats := []domanalytics.RequestStat{{Name: "/a"}, {Name: "/b"}}
	repo.On("GetRunRequestStats", "run_1").Return(stats, nil)
	uc := newMockUC(repo, tsRepo)

	got, err := uc.GetRunRequestStats("run_1", "")
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestMockGetRunRequestStats_WithRole_Filters(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	stats := []domanalytics.RequestStat{
		{Name: "/a", ScenarioRole: "main"},
		{Name: "/b", ScenarioRole: "setup"},
	}
	repo.On("GetRunRequestStats", "run_1").Return(stats, nil)
	uc := newMockUC(repo, tsRepo)

	got, err := uc.GetRunRequestStats("run_1", "main")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "/a", got[0].Name)
}

// -- GetRunErrorEventsPaginated -----------------------------------------------

func TestMockGetRunErrorEventsPaginated_ReturnsAndCaches(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	tsRepo.On("GetRunErrorEventsPaginated", "run_1", 0, 10).Return([]domanalytics.ErrorEvent{}, nil).Once()
	tsRepo.On("GetRunErrorEventsCount", "run_1").Return(3, nil).Once()
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetRunErrorEventsPaginated("run_1", 0, 10)
	require.NoError(t, err)
	assert.Equal(t, 3, result["total"])

	// Second call served from cache — mock not called again
	result2, err := uc.GetRunErrorEventsPaginated("run_1", 0, 10)
	require.NoError(t, err)
	assert.Equal(t, 3, result2["total"])
	tsRepo.AssertExpectations(t)
}

// -- GetRunsBatch -------------------------------------------------------------

func TestMockGetRunsBatch_EmptyIDs(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	assert.Empty(t, uc.GetRunsBatch([]string{}))
}

func TestMockGetRunsBatch_RepoError_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("ListRunsByIDs", []string{"run_1"}).Return([]domanalytics.Run{}, errors.New("db error"))
	uc := newMockUC(repo, tsRepo)

	assert.Empty(t, uc.GetRunsBatch([]string{"run_1"}))
}

func TestMockGetRunsBatch_Success(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	runs := []domanalytics.Run{{ID: 1, RunID: "run_1"}}
	repo.On("ListRunsByIDs", []string{"run_1"}).Return(runs, nil)
	tsRepo.On("HasHistoryBatch", []string{"run_1"}).Return(map[string]bool{}, nil)
	repo.On("GetRequestStatsByPrimaryIDs", []uint{1}).Return(map[uint][]domanalytics.RequestStat{}, nil)
	uc := newMockUC(repo, tsRepo)

	result := uc.GetRunsBatch([]string{"run_1"})
	require.Len(t, result, 1)
	assert.NotNil(t, result["run_1"])
}

// -- ExpandRunRanges ----------------------------------------------------------

func TestMockExpandRunRanges_SingleID(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	assert.Equal(t, []string{"run_abc"}, uc.ExpandRunRanges("run_abc"))
}

func TestMockExpandRunRanges_Range_UsesRepo(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("ListRunIDsInRange", "run_a", "run_b").Return([]string{"run_a", "run_b"}, nil)
	uc := newMockUC(repo, tsRepo)

	result := uc.ExpandRunRanges("run_a-run_b")
	assert.Equal(t, []string{"run_a", "run_b"}, result)
}

func TestMockExpandRunRanges_Deduplicates(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	result := uc.ExpandRunRanges("run_x,run_x")
	assert.Equal(t, []string{"run_x"}, result)
}

// -- ListRunsPaginated --------------------------------------------------------

func TestMockListRunsPaginated_Success(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	filter := domanalytics.RunFilter{Page: 1, PageSize: 10}
	paginated := &domanalytics.PaginatedRuns{Runs: []domanalytics.Run{{RunID: "run_1"}}, Total: 1}
	repo.On("ListRunsPaginated", filter).Return(paginated, nil)
	tsRepo.On("HasHistoryBatch", []string{"run_1"}).Return(map[string]bool{"run_1": true}, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.ListRunsPaginated(filter)
	require.NoError(t, err)
	assert.True(t, result.Runs[0].HasReport)
}

func TestMockListRunsPaginated_RepoError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	filter := domanalytics.RunFilter{}
	repo.On("ListRunsPaginated", filter).Return((*domanalytics.PaginatedRuns)(nil), errors.New("db error"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.ListRunsPaginated(filter)
	assert.Error(t, err)
}

// -- GetScheduledRunExecutions ------------------------------------------------

func TestMockGetScheduledRunExecutions_Empty(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("GetRunsByScheduledRunIDPaginated", "sched_1", 1, 10).Return([]string{}, 0, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetScheduledRunExecutions("sched_1", 1, 10)
	require.NoError(t, err)
	assert.Empty(t, result.Runs)
	assert.Equal(t, 0, result.Total)
}

func TestMockGetScheduledRunExecutions_WithRuns(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("GetRunsByScheduledRunIDPaginated", "sched_2", 1, 10).Return([]string{"run_1"}, 1, nil)
	repo.On("ListRunsByIDs", []string{"run_1"}).Return([]domanalytics.Run{{RunID: "run_1"}}, nil)
	tsRepo.On("HasHistoryBatch", []string{"run_1"}).Return(map[string]bool{}, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetScheduledRunExecutions("sched_2", 1, 10)
	require.NoError(t, err)
	require.Len(t, result.Runs, 1)
	assert.Equal(t, "run_1", result.Runs[0].RunID)
	assert.Equal(t, 1, result.Total)
	assert.Equal(t, 1, result.Page)
	assert.Equal(t, 10, result.PageSize)
}

func TestMockGetScheduledRunExecutions_PageClamping(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	// page=0 should be clamped to 1; page_size=0 clamped to 10
	repo.On("GetRunsByScheduledRunIDPaginated", "sched_3", 1, 10).Return([]string{}, 0, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetScheduledRunExecutions("sched_3", 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, result.Page)
	assert.Equal(t, 10, result.PageSize)
}

func TestMockGetScheduledRunExecutions_LargePageSizePassedThrough(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("GetRunsByScheduledRunIDPaginated", "sched_4", 1, 999).Return([]string{}, 0, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetScheduledRunExecutions("sched_4", 1, 999)
	require.NoError(t, err)
	assert.Equal(t, 999, result.PageSize)
}

func TestMockGetScheduledRunExecutions_SecondPage(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("GetRunsByScheduledRunIDPaginated", "sched_5", 2, 5).Return([]string{"run_6"}, 6, nil)
	repo.On("ListRunsByIDs", []string{"run_6"}).Return([]domanalytics.Run{{RunID: "run_6"}}, nil)
	tsRepo.On("HasHistoryBatch", []string{"run_6"}).Return(map[string]bool{}, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetScheduledRunExecutions("sched_5", 2, 5)
	require.NoError(t, err)
	assert.Equal(t, 2, result.Page)
	assert.Equal(t, 6, result.Total)
	require.Len(t, result.Runs, 1)
	assert.Equal(t, "run_6", result.Runs[0].RunID)
}

func TestMockGetScheduledRunExecutions_OrderPreserved(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	// Paginated returns IDs newest-first; ListRunsByIDs may return them in any order.
	repo.On("GetRunsByScheduledRunIDPaginated", "sched_6", 1, 10).
		Return([]string{"run_3", "run_1", "run_2"}, 3, nil)
	// Return in different order than the IDs slice to verify reassembly.
	repo.On("ListRunsByIDs", []string{"run_3", "run_1", "run_2"}).
		Return([]domanalytics.Run{{RunID: "run_1"}, {RunID: "run_2"}, {RunID: "run_3"}}, nil)
	tsRepo.On("HasHistoryBatch", mock.Anything).Return(map[string]bool{}, nil)
	uc := newMockUC(repo, tsRepo)

	result, err := uc.GetScheduledRunExecutions("sched_6", 1, 10)
	require.NoError(t, err)
	require.Len(t, result.Runs, 3)
	// Must match the paginated order, not the ListRunsByIDs order.
	assert.Equal(t, "run_3", result.Runs[0].RunID)
	assert.Equal(t, "run_1", result.Runs[1].RunID)
	assert.Equal(t, "run_2", result.Runs[2].RunID)
}

// -- GetRunErrorEvents --------------------------------------------------------

func TestMockGetRunErrorEvents_Delegates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	tsRepo.On("GetRunErrorEvents", "run_1").Return([]domanalytics.ErrorEvent{{RunID: "run_1", StatusCode: 500}}, nil)
	uc := newMockUC(repo, tsRepo)

	events, err := uc.GetRunErrorEvents("run_1")
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, 500, events[0].StatusCode)
}

// -- GetRunProgress -----------------------------------------------------------

func TestMockGetRunProgress_RepoError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	repo.On("GetRun", "run_1").Return((*domanalytics.Run)(nil), errors.New("not found"))
	uc := newMockUC(repo, tsRepo)

	_, err := uc.GetRunProgress("run_1")
	assert.Error(t, err)
}

func TestMockGetRunProgress_RunningStatus_ReturnsRunningProgress(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	run := &domanalytics.Run{RunID: "run_1", Status: domanalytics.RunStatusRunning, DurationSeconds: 60}
	repo.On("GetRun", "run_1").Return(run, nil)
	uc := newMockUC(repo, tsRepo)

	resp, err := uc.GetRunProgress("run_1")
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusRunning, resp.Status)
	assert.Equal(t, 60, resp.DurationSec)
}

func TestMockGetRunProgress_CompletedStatus_FetchesHistory(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	run := &domanalytics.Run{RunID: "run_1", Status: domanalytics.RunStatusCompleted, DurationSeconds: 30, TotalRequests: 100}
	repo.On("GetRun", "run_1").Return(run, nil)
	tsRepo.On("GetRunHistory", "run_1").Return([]domanalytics.HistoryData{}, nil)
	repo.On("GetRunRequestStats", "run_1").Return([]domanalytics.RequestStat{}, nil)
	uc := newMockUC(repo, tsRepo)

	resp, err := uc.GetRunProgress("run_1")
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusCompleted, resp.Status)
	assert.Equal(t, 100, resp.TotalRequests)
}

func TestMockGetRunProgress_RunningStatus_ReturnsEarlyProgress(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	run := &domanalytics.Run{RunID: "run_1", Status: domanalytics.RunStatusRunning, DurationSeconds: 10}
	repo.On("GetRun", "run_1").Return(run, nil)
	uc := newMockUC(repo, tsRepo)

	resp, err := uc.GetRunProgress("run_1")
	require.NoError(t, err)
	assert.Equal(t, domanalytics.RunStatusRunning, resp.Status)
}

// -- buildExecutionPlan -------------------------------------------------------

func TestMockBuildExecutionPlan_ValidRequest_BuildsPlan(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	req := buildValidRequest()
	plan, err := uc.buildExecutionPlan(req)
	require.NoError(t, err)
	assert.Equal(t, "http", plan.Kind)
	assert.Equal(t, "https://api.example.com", plan.TargetURL)
	assert.Len(t, plan.Routes, 1)
	assert.Equal(t, "/health", plan.Routes[0].Path)
}

func TestMockBuildExecutionPlan_WSHoldConnection_MapsToDomain(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	req := buildValidRequest()
	req.Kind = "websocket"
	req.Routes = []RouteDefinitionRequest{
		{Method: "WS", Path: "/ws", Weight: 1, HoldConnection: true,
			SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 500}},
	}
	plan, err := uc.buildExecutionPlan(req)
	require.NoError(t, err)
	require.Len(t, plan.Routes, 1)
	assert.True(t, plan.Routes[0].HoldConnection, "hold_connection must flow from request DTO through to the execution plan")
}

func TestMockBuildExecutionPlan_WithScenario_ValidRole_IncludesIt(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	req := buildValidRequest()
	req.Scenarios = []ScenarioRequest{
		{
			Role:  "pre",
			Label: "setup",
			Routes: []RouteDefinitionRequest{
				{Method: "GET", Path: "/setup", Weight: 1,
					SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 500}},
			},
		},
	}
	plan, err := uc.buildExecutionPlan(req)
	require.NoError(t, err)
	assert.Len(t, plan.Scenarios, 1)
	assert.Equal(t, "pre", plan.Scenarios[0].Role)
}

func TestMockBuildExecutionPlan_WithScenario_InvalidRole_Skips(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	req := buildValidRequest()
	req.Scenarios = []ScenarioRequest{
		{Role: "invalid"},
	}
	plan, err := uc.buildExecutionPlan(req)
	require.NoError(t, err)
	assert.Empty(t, plan.Scenarios)
}

func TestMockBuildExecutionPlan_DefaultWSFailureThreshold(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	req := buildValidRequest()
	req.WebSocketFailurePercentage = 0
	plan, err := uc.buildExecutionPlan(req)
	require.NoError(t, err)
	assert.Equal(t, 5, plan.WebSocketFailurePercentage)
}

func TestMockBuildExecutionPlan_CustomWSFailureThreshold(t *testing.T) {
	t.Parallel()
	uc := newMockUC(&mockAnalyticsRepo{}, &mockAnalyticsTSRepo{})
	req := buildValidRequest()
	req.WebSocketFailurePercentage = 20
	plan, err := uc.buildExecutionPlan(req)
	require.NoError(t, err)
	assert.Equal(t, 20, plan.WebSocketFailurePercentage)
}

// -- GetRunProgress completed run path ----------------------------------------

func TestMockGetRunProgress_CompletedWithStats_BuildsRouteSnapshots(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	run := &domanalytics.Run{RunID: "run_2", Status: domanalytics.RunStatusCompleted, DurationSeconds: 10}
	repo.On("GetRun", "run_2").Return(run, nil)
	tsRepo.On("GetRunHistory", "run_2").Return([]domanalytics.HistoryData{}, nil)
	repo.On("GetRunRequestStats", "run_2").Return([]domanalytics.RequestStat{{Name: "/api", Requests: 50}}, nil)
	uc := newMockUC(repo, tsRepo)

	resp, err := uc.GetRunProgress("run_2")
	require.NoError(t, err)
	require.Len(t, resp.Routes, 1)
	assert.Equal(t, "/api", resp.Routes[0].Path)
	assert.Equal(t, 50, resp.Routes[0].Requests)
}

// -- buildValidRequest helper -------------------------------------------------

func buildValidRequest() CreateRunRequest {
	return CreateRunRequest{
		Name:        "Test Run",
		Kind:        "http",
		TargetURL:   "https://api.example.com",
		LoadProfile: "constant",
		LoadMode:    "workers",
		LoadShape: LoadShapeRequest{
			LoadValue:       5,
			DurationSeconds: 30,
			RampUpSeconds:   0,
		},
		Routes: []RouteDefinitionRequest{
			{
				Method: "GET",
				Path:   "/health",
				Weight: 1,
				SuccessCriteria: RouteSuccessCriteriaRequest{
					ExpectedStatusCode: 200,
					P99LatencyMS:       1000,
				},
			},
		},
	}
}
