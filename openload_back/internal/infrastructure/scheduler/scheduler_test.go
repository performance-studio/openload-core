package scheduler

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"
	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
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
func (m *mockScheduledRepo) Toggle(ctx context.Context, id uint, active bool, nextRunAt *time.Time) error {
	return m.Called(ctx, id, active, nextRunAt).Error(0)
}
func (m *mockScheduledRepo) UpdateTimestamps(ctx context.Context, id uint, lastRunAt, nextRunAt time.Time) error {
	return m.Called(ctx, id, lastRunAt, nextRunAt).Error(0)
}
func (m *mockScheduledRepo) CountScheduledRuns(onlyActive bool) (int64, error) {
	args := m.Called(onlyActive)
	return args.Get(0).(int64), args.Error(1)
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
func (s *analyticsRepoStub) CountRunsByStatus(string) (int64, error)               { return 0, nil }
func (s *analyticsRepoStub) DeleteRun(id string) error                             { return nil }
func (s *analyticsRepoStub) DeleteRunsByScheduledRunID(id string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRunsByScheduledRunIDPaginated(id string, _, _ int) ([]string, int, error) {
	return nil, 0, nil
}
func (s *analyticsRepoStub) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsForRetention(cutoff time.Time) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsForPurge(cutoff time.Time) ([]string, error) {
	return nil, nil
}

type capturingAnalyticsRepo struct {
	analyticsRepoStub
	createdConfigJSON string
}

func (s *capturingAnalyticsRepo) CreateRun(run *domanalytics.Run) error {
	s.createdConfigJSON = run.ConfigJSON
	return nil
}

func (s *capturingAnalyticsRepo) UpdateRun(run *domanalytics.Run) error {
	return nil
}

type noopRunner struct{}

func (noopRunner) Execute(context.Context, domexec.Plan) (domexec.Result, error) {
	return domexec.Result{Status: domanalytics.RunStatusCompleted}, nil
}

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
	analyticsUC := appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	scheduledUC := appscheduled.NewUseCase(schedRepo, &projRepoStub{}, analyticsUC)
	return NewScheduler(schedRepo, scheduledUC, analyticsUC, 0, 0)
}

// -- Tests -------------------------------------------------------------------

func TestNewScheduler_NotNil(t *testing.T) {
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil, 0, 0)
	assert.NotNil(t, s)
}

func TestNewScheduler_DoneChannelInitialized(t *testing.T) {
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil, 0, 0)
	assert.NotNil(t, s.done)
}

func TestScheduler_StartStop_NoDeadlock(t *testing.T) {
	repo := &mockScheduledRepo{}

	// Signal when ListActive is first called so we know the goroutine is live.
	ticked := make(chan struct{})
	repo.On("ListActive", mock.Anything).
		Run(func(args mock.Arguments) { close(ticked) }).
		Return([]domscheduled.ScheduledRun{}, nil).Once()
	// Subsequent ticks (if any before Stop) return the same empty list.
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{}, nil)

	s := newTestScheduler(repo)
	s.Start()

	// Wait until the goroutine has executed its first tick, then stop.
	select {
	case <-ticked:
	case <-time.After(2 * time.Second):
		t.Fatal("initial tick never called ListActive")
	}

	stopDone := make(chan struct{})
	go func() {
		s.Stop()
		close(stopDone)
	}()

	select {
	case <-stopDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() blocked — possible deadlock")
	}
}

func TestScheduler_Stop_BeforeStart_DoesNotPanic(t *testing.T) {
	// Stop before Start: close(done) via sync.Once — must not block or panic.
	s := NewScheduler(&mockScheduledRepo{}, nil, nil, 0, 0)
	assert.NotPanics(t, func() { s.Stop() })
}

func TestScheduler_Stop_Idempotent(t *testing.T) {
	// Calling Stop twice must not panic (sync.Once guards the close).
	s := NewScheduler(&mockScheduledRepo{}, nil, nil, 0, 0)
	assert.NotPanics(t, func() {
		s.Stop()
		s.Stop()
	})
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
	repo.AssertNotCalled(t, "UpdateTimestamps")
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

	s := newTestScheduler(repo)
	assert.NotPanics(t, func() {
		s.tick(context.Background())
	})
	// CreateRunDraft returns an error (empty request fields fail validation),
	// so executeRun returns early and Update is never called.
	repo.AssertNotCalled(t, "UpdateTimestamps")
}

func TestScheduler_ExecuteRun_RehydratesHooksAndSubRunsFromConfig(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	analyticsRepo := &capturingAnalyticsRepo{}
	runners := infraexec.NewRegistry()
	runners.Register(domexec.KindComposite, noopRunner{})
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(analyticsRepo, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	scheduledUC := appscheduled.NewUseCase(repo, &projRepoStub{}, analyticsUC)
	s := NewScheduler(repo, scheduledUC, analyticsUC, 0, 0)

	now := time.Now()
		sr := domscheduled.ScheduledRun{
		ID:             1,
		ScheduledRunID: "sched_1",
		Name:           "scheduled composite",
		Kind:           domexec.KindComposite,
		CronExpression: "0 * * * *",
			ConfigJSON:     `{"name":"scheduled composite","kind":"composite","target_url":"http://example.com","load_profile":"smoke","load_mode":"workers","load_shape":{"load_value":1,"duration_seconds":10},"dataset_id":"dataset-1","global_pre_hook":{"target_url":"http://seed.example.com","routes":[{"method":"POST","path":"/seed","weight":1,"success_criteria":{"expected_status_code":200,"p99_latency_ms":100}}]},"sub_runs":[{"name":"ws","kind":"websocket","target_url":"ws://example.com","load_mode":"workers","load_shape":{"load_value":1,"duration_seconds":10},"routes":[{"method":"GET","path":"/ws","weight":1}]}]}`,
	}
	schedule, err := s.cronParser.Parse(sr.CronExpression)
	require.NoError(t, err)
	repo.On("UpdateTimestamps", mock.Anything, sr.ID, mock.Anything, mock.Anything).Return(nil).Once()

	s.executeRun(context.Background(), &sr, schedule, now)

	assert.Contains(t, analyticsRepo.createdConfigJSON, `"global_pre_hook"`)
	assert.Contains(t, analyticsRepo.createdConfigJSON, `"sub_runs"`)
	assert.Contains(t, analyticsRepo.createdConfigJSON, `"dataset_id":"dataset-1"`)
	repo.AssertExpectations(t)
}

func TestScheduler_CronParser_InitializedWithCorrectFields(t *testing.T) {
	repo := &mockScheduledRepo{}
	s := NewScheduler(repo, nil, nil, 0, 0)

	// The cron parser should be initialized
	assert.NotNil(t, s.cronParser)
}

// -- maybeRunRetention --------------------------------------------------------

func TestMaybeRunRetention_ZeroDays_IsNoop(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	s := newTestScheduler(repo)
	s.retentionDays = 0
	// Should return immediately without touching analyticsUC — no panic.
	assert.NotPanics(t, func() { s.maybeRunRetention(context.Background()) })
}

func TestMaybeRunRetention_RecentRun_Skips(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	s := newTestScheduler(repo)
	s.retentionDays = 7
	// Simulate last retention ran just now — should skip.
	s.lastRetention = time.Now()
	assert.NotPanics(t, func() { s.maybeRunRetention(context.Background()) })
	// lastRetention should remain unchanged (still ~now).
	assert.WithinDuration(t, time.Now(), s.lastRetention, 2*time.Second)
}

func TestMaybeRunRetention_StaleLastRun_ExecutesAndUpdatesTimestamp(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	scheduledUC := appscheduled.NewUseCase(repo, &projRepoStub{}, analyticsUC)
	s := NewScheduler(repo, scheduledUC, analyticsUC, 7, 0)

	// Force lastRetention stale — well outside the 24 h window.
	staleMark := time.Now().Add(-25 * time.Hour)
	s.lastRetention = staleMark

	assert.NotPanics(t, func() { s.maybeRunRetention(context.Background()) })

	// lastRetention must have advanced beyond the stale value.
	assert.True(t, s.lastRetention.After(staleMark), "lastRetention must advance after a successful run")
	// And it must now be within the throttle window (< 24 h ago).
	assert.True(t, time.Since(s.lastRetention) < retentionInterval)
}

func TestMaybeRunRetention_ZeroValue_LastRetention_ExecutesOnFirstCall(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	scheduledUC := appscheduled.NewUseCase(repo, &projRepoStub{}, analyticsUC)
	s := NewScheduler(repo, scheduledUC, analyticsUC, 14, 0)
	// lastRetention is zero value — must be treated as stale.
	assert.True(t, s.lastRetention.IsZero(), "precondition: lastRetention starts at zero")
	assert.NotPanics(t, func() { s.maybeRunRetention(context.Background()) })
	// After firing, the throttle must block immediate re-entry.
	assert.False(t, s.lastRetention.IsZero(), "lastRetention must be set after first run")
	assert.True(t, time.Since(s.lastRetention) < retentionInterval)
}

// -- maybeRunPurge ------------------------------------------------------------

func TestMaybeRunPurge_ZeroDays_IsNoop(t *testing.T) {
	t.Parallel()
	s := newTestScheduler(&mockScheduledRepo{})
	s.purgeMaxDays = 0
	assert.NotPanics(t, func() { s.maybeRunPurge(context.Background()) })
}

func TestMaybeRunPurge_RecentRun_Skips(t *testing.T) {
	t.Parallel()
	s := newTestScheduler(&mockScheduledRepo{})
	s.purgeMaxDays = 90
	s.lastPurge = time.Now()
	assert.NotPanics(t, func() { s.maybeRunPurge(context.Background()) })
	assert.WithinDuration(t, time.Now(), s.lastPurge, 2*time.Second)
}

func TestMaybeRunPurge_StaleLastPurge_ExecutesAndUpdatesTimestamp(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	scheduledUC := appscheduled.NewUseCase(repo, &projRepoStub{}, analyticsUC)
	s := NewScheduler(repo, scheduledUC, analyticsUC, 0, 90)

	staleMark := time.Now().Add(-25 * time.Hour)
	s.lastPurge = staleMark

	assert.NotPanics(t, func() { s.maybeRunPurge(context.Background()) })
	assert.True(t, s.lastPurge.After(staleMark), "lastPurge must advance after a successful run")
	assert.True(t, time.Since(s.lastPurge) < retentionInterval)
}

func TestMaybeRunPurge_ZeroValue_ExecutesOnFirstCall(t *testing.T) {
	t.Parallel()
	repo := &mockScheduledRepo{}
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(&analyticsRepoStub{}, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	scheduledUC := appscheduled.NewUseCase(repo, &projRepoStub{}, analyticsUC)
	s := NewScheduler(repo, scheduledUC, analyticsUC, 0, 90)

	assert.True(t, s.lastPurge.IsZero(), "precondition: lastPurge starts at zero")
	assert.NotPanics(t, func() { s.maybeRunPurge(context.Background()) })
	assert.False(t, s.lastPurge.IsZero(), "lastPurge must be set after first run")
	assert.True(t, time.Since(s.lastPurge) < retentionInterval)
}
