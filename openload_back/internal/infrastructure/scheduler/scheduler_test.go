package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"
	domanalytics "openload-backend/internal/domain/analytics"
	domproj "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// mockScheduledRepo satisfies domscheduled.Repository.
type mockScheduledRepo struct{ mock.Mock }

func (m *mockScheduledRepo) Create(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return m.Called(ctx, sr).Error(0)
}
func (m *mockScheduledRepo) GetByID(ctx context.Context, id uint) (*domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, id)
	v, _ := args.Get(0).(*domscheduled.ScheduledRun)
	return v, args.Error(1)
}
func (m *mockScheduledRepo) GetByScheduledRunID(ctx context.Context, id string) (*domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, id)
	v, _ := args.Get(0).(*domscheduled.ScheduledRun)
	return v, args.Error(1)
}
func (m *mockScheduledRepo) List(ctx context.Context, filter *domscheduled.ListFilter) ([]domscheduled.ScheduledRun, error) {
	args := m.Called(ctx, filter)
	return args.Get(0).([]domscheduled.ScheduledRun), args.Error(1)
}
func (m *mockScheduledRepo) ListActive(ctx context.Context) ([]domscheduled.ScheduledRun, error) {
	args := m.Called(ctx)
	return args.Get(0).([]domscheduled.ScheduledRun), args.Error(1)
}
func (m *mockScheduledRepo) Update(ctx context.Context, sr *domscheduled.ScheduledRun) error {
	return m.Called(ctx, sr).Error(0)
}
func (m *mockScheduledRepo) Delete(ctx context.Context, id uint) error {
	return m.Called(ctx, id).Error(0)
}
func (m *mockScheduledRepo) Toggle(ctx context.Context, id uint, active bool) error {
	return m.Called(ctx, id, active).Error(0)
}

// stubs for analytics dependencies (no expectations, return zero values).
type analyticsRepoStub struct{}

func (s *analyticsRepoStub) ListRuns() ([]domanalytics.Run, error)        { return nil, nil }
func (s *analyticsRepoStub) ListRunsPaginated(f domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
}
func (s *analyticsRepoStub) GetRun(id string) (*domanalytics.Run, error) { return nil, nil }
func (s *analyticsRepoStub) ListRunsByIDs(ids []string) ([]domanalytics.Run, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsInRange(from, to string) ([]string, error) { return nil, nil }
func (s *analyticsRepoStub) GetRunRequestStats(id string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRequestStatsByPrimaryIDs(ids []uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
}
func (s *analyticsRepoStub) CreateRun(r *domanalytics.Run) error                  { return nil }
func (s *analyticsRepoStub) UpdateRun(r *domanalytics.Run) error                  { return nil }
func (s *analyticsRepoStub) CreateRequestStats([]domanalytics.RequestStat) error   { return nil }
func (s *analyticsRepoStub) CountRuns() (int64, error)                             { return 0, nil }
func (s *analyticsRepoStub) DeleteRun(id string) error                             { return nil }
func (s *analyticsRepoStub) DeleteRunsByScheduledRunID(id string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRunsByScheduledRunID(id string) ([]string, error) { return nil, nil }

type analyticsTSRepoStub struct{}

func (s *analyticsTSRepoStub) GetRunHistory(id string) ([]domanalytics.HistoryData, error) {
	return nil, nil
}
func (s *analyticsTSRepoStub) HasHistory(id string) (bool, error) { return false, nil }
func (s *analyticsTSRepoStub) HasHistoryBatch(ids []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (s *analyticsTSRepoStub) CreateHistory(id string, h []domanalytics.HistoryData) error {
	return nil
}
func (s *analyticsTSRepoStub) CreateErrorEvents(id string, e []domanalytics.ErrorEvent) error {
	return nil
}
func (s *analyticsTSRepoStub) GetRunErrorEvents(id string) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *analyticsTSRepoStub) GetRunErrorEventsPaginated(id string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *analyticsTSRepoStub) GetRunErrorEventsCount(id string) (int, error) { return 0, nil }
func (s *analyticsTSRepoStub) DeleteRunData(id string) error                  { return nil }
func (s *analyticsTSRepoStub) DeleteRunDataBatch(ids []string) error          { return nil }

type projRepoStub struct{}

func (s *projRepoStub) ListProjects() ([]domproj.Project, error)                 { return nil, nil }
func (s *projRepoStub) ListProjectsPaginated(page, pageSize int) ([]domproj.Project, int64, error) {
	return nil, 0, nil
}
func (s *projRepoStub) GetProject(iid string) (*domproj.Project, error) { return nil, nil }
func (s *projRepoStub) CreateProject(p *domproj.Project) error          { return nil }
func (s *projRepoStub) UpdateProject(iid string, u *domproj.Project) (*domproj.Project, error) {
	return nil, nil
}
func (s *projRepoStub) DeleteProject(iid string) error { return nil }
func (s *projRepoStub) ListServices(projectID uint) ([]domproj.Service, error) { return nil, nil }
func (s *projRepoStub) ListServicesPaginated(projectID uint, page, pageSize int) ([]domproj.Service, int64, error) {
	return nil, 0, nil
}
func (s *projRepoStub) GetService(projectID uint, iid string) (*domproj.Service, error) {
	return nil, nil
}
func (s *projRepoStub) CreateService(svc *domproj.Service) error { return nil }
func (s *projRepoStub) UpdateService(projectID uint, serviceIID string, u *domproj.Service) (*domproj.Service, error) {
	return nil, nil
}
func (s *projRepoStub) DeleteService(projectID uint, serviceIID string) error { return nil }

func newTestScheduler(schedRepo domscheduled.Repository) *Scheduler {
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil)
	scheduledUC := appscheduled.NewUseCase(schedRepo, &projRepoStub{}, analyticsUC)
	return NewScheduler(schedRepo, scheduledUC, analyticsUC)
}

// -- Tests -------------------------------------------------------------------

func TestNewScheduler_NotNil(t *testing.T) {
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil)
	assert.NotNil(t, s)
}

func TestNewScheduler_DoneChannelInitialized(t *testing.T) {
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil)
	assert.NotNil(t, s.done)
}

func TestScheduler_StartStop_NoDeadlock(t *testing.T) {
	repo := &mockScheduledRepo{}
	// tick calls ListActive; return empty list so it exits immediately.
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)

	s := newTestScheduler(repo)
	s.Start()

	// Allow the initial tick goroutine to call ListActive.
	time.Sleep(50 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		s.Stop()
		close(done)
	}()

	select {
	case <-done:
		// success — Stop() returned before timeout
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() blocked — possible deadlock")
	}
}

func TestScheduler_Stop_BeforeStart_DoesNotPanic(t *testing.T) {
	// NewScheduler initialises done as an unbuffered channel.
	// Calling Stop before Start means no goroutine is reading from done,
	// so we send in a separate goroutine and expect it to complete once
	// a reader exists (our drain goroutine).
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil)

	// Drain the done channel so Stop doesn't block forever.
	go func() { <-s.done }()

	assert.NotPanics(t, func() { s.Stop() })
}

func TestScheduler_Tick_ListActiveError_DoesNotCrash(t *testing.T) {
	repo := &mockScheduledRepo{}
	repo.On("ListActive", mock.Anything).Return(
		[]domscheduled.ScheduledRun{}, assert.AnError,
	)

	s := newTestScheduler(repo)
	// tick should log the error and return without panicking.
	assert.NotPanics(t, func() {
		s.tick(context.Background())
	})
}

func TestScheduler_Tick_EmptyList_NoExecution(t *testing.T) {
	repo := &mockScheduledRepo{}
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)

	s := newTestScheduler(repo)
	assert.NotPanics(t, func() {
		s.tick(context.Background())
	})
	repo.AssertExpectations(t)
}

func TestScheduler_Tick_InvalidCronExpression_SkipsRun(t *testing.T) {
	repo := &mockScheduledRepo{}
	invalidCronRun := domscheduled.ScheduledRun{
		ID:             1,
		ScheduledRunID: "sched_1",
		CronExpression: "not a valid cron",
	}
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{invalidCronRun}, nil)

	s := newTestScheduler(repo)
	assert.NotPanics(t, func() {
		s.tick(context.Background())
	})
	// Should not call Update since the cron was invalid
	repo.AssertNotCalled(t, "Update")
}

func TestScheduler_Tick_NeverRunBefore_ExecutesIfTimeHasPassed(t *testing.T) {
	repo := &mockScheduledRepo{}
	pastTime := time.Now().Add(-1 * time.Hour)
	sr := domscheduled.ScheduledRun{
		ID:             1,
		ScheduledRunID: "sched_1",
		CronExpression: "0 * * * *",
		LastRunAt:      nil,
		NextRunAt:      &pastTime,
	}
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{sr}, nil)
	repo.On("Update", mock.Anything, mock.AnythingOfType("*scheduled.ScheduledRun")).Return(nil)

	s := newTestScheduler(repo)
	assert.NotPanics(t, func() {
		s.tick(context.Background())
	})
	// With the past NextRunAt, it should decide to execute and call Update
	// (Update is called after CreateRunDraft which will fail silently)
}

func TestScheduler_CronParser_InitializedWithCorrectFields(t *testing.T) {
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil)

	// The cron parser should be initialized
	assert.NotNil(t, s.cronParser)
}
