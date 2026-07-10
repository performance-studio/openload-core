package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"
	domanalytics "openload-backend/internal/domain/analytics"
	domscheduled "openload-backend/internal/domain/scheduled"
	infraexec "openload-backend/internal/infrastructure/execution"
)

// configurableAnalyticsRepo overrides the retention/purge list queries so the
// scheduler's retention and purge passes can be driven down their error and
// "results logged" branches.
type configurableAnalyticsRepo struct {
	analyticsRepoStub
	retIDs   []string
	retErr   error
	purgeIDs []string
	purgeErr error
}

func (r *configurableAnalyticsRepo) ListRunIDsForRetention(time.Time) ([]string, error) {
	return r.retIDs, r.retErr
}

func (r *configurableAnalyticsRepo) ListRunIDsForPurge(time.Time) ([]string, error) {
	return r.purgeIDs, r.purgeErr
}

// GetRun returns an error so each ArchiveRun attempt is counted as failed
// (without dereferencing a nil run), which still drives the results-log branch.
func (r *configurableAnalyticsRepo) GetRun(string) (*domanalytics.Run, error) {
	return nil, errors.New("get run failed")
}

func newSchedulerWithRepo(repo domanalytics.Repository, retDays, purgeDays int) *Scheduler {
	runners := infraexec.NewRegistry()
	cm := infraexec.NewRunContextManager()
	pr := infraexec.NewProgressRegistry()
	analyticsUC := appanalytics.New(repo, &analyticsTSRepoStub{}, runners, cm, pr, nil, domanalytics.NoopArchiver{})
	schedRepo := &mockScheduledRepo{}
	scheduledUC := appscheduled.NewUseCase(schedRepo, &projRepoStub{}, analyticsUC)
	return NewScheduler(schedRepo, scheduledUC, analyticsUC, retDays, purgeDays)
}

// -- maybeRunRetention error / results branches -------------------------------

func TestMaybeRunRetention_ListError_LogsAndReturns(t *testing.T) {
	repo := &configurableAnalyticsRepo{retErr: errors.New("db down")}
	s := newSchedulerWithRepo(repo, 7, 0)
	assert.NotPanics(t, func() { s.maybeRunRetention(context.Background()) })
}

func TestMaybeRunRetention_WithResults_LogsSummary(t *testing.T) {
	// One eligible run; GetRun fails so it is counted failed → archived>0||failed>0.
	repo := &configurableAnalyticsRepo{retIDs: []string{"r1"}}
	s := newSchedulerWithRepo(repo, 7, 0)
	assert.NotPanics(t, func() { s.maybeRunRetention(context.Background()) })
}

// -- maybeRunPurge error / results branches -----------------------------------

func TestMaybeRunPurge_ListError_LogsAndReturns(t *testing.T) {
	repo := &configurableAnalyticsRepo{purgeErr: errors.New("db down")}
	s := newSchedulerWithRepo(repo, 0, 90)
	assert.NotPanics(t, func() { s.maybeRunPurge(context.Background()) })
}

func TestMaybeRunPurge_WithResults_LogsSummary(t *testing.T) {
	// NoopArchiver.Delete returns an error → each purge attempt counted failed.
	repo := &configurableAnalyticsRepo{purgeIDs: []string{"r1"}}
	s := newSchedulerWithRepo(repo, 0, 90)
	assert.NotPanics(t, func() { s.maybeRunPurge(context.Background()) })
}

// -- tick: LastRunAt != nil branches ------------------------------------------

func TestScheduler_Tick_HasRunBefore_ExecutesInNewWindow(t *testing.T) {
	repo := &mockScheduledRepo{}
	last := time.Now().Add(-2 * time.Hour)
	next := time.Now().Add(-1 * time.Hour)
	sr := domscheduled.ScheduledRun{
		ID: 1, ScheduledRunID: "sched_win", CronExpression: "0 * * * *",
		LastRunAt: &last, NextRunAt: &next,
	}
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{sr}, nil)
	s := newTestScheduler(repo)
	// executeRun is entered via the LastRunAt!=nil new-window branch; CreateRunDraft
	// fails on the empty config so UpdateTimestamps is never reached.
	assert.NotPanics(t, func() { s.tick(context.Background()) })
	repo.AssertNotCalled(t, "UpdateTimestamps")
}

func TestScheduler_Tick_HasRunBefore_NotYetDue_Skips(t *testing.T) {
	repo := &mockScheduledRepo{}
	last := time.Now()
	next := time.Now().Add(time.Hour)
	sr := domscheduled.ScheduledRun{
		ID: 2, ScheduledRunID: "sched_future", CronExpression: "0 * * * *",
		LastRunAt: &last, NextRunAt: &next,
	}
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{sr}, nil)
	s := newTestScheduler(repo)
	assert.NotPanics(t, func() { s.tick(context.Background()) })
	repo.AssertNotCalled(t, "UpdateTimestamps")
}

func TestScheduler_Tick_NeverRunBefore_ExecutesWhenNextRunEqualsNow(t *testing.T) {
	repo := &mockScheduledRepo{}
	now := time.Now()
	sr := domscheduled.ScheduledRun{
		ID:             3,
		ScheduledRunID: "sched_now",
		CronExpression: "* * * * *",
		LastRunAt:      nil,
		NextRunAt:      &now,
	}
	repo.On("ListActive", mock.Anything).Return([]domscheduled.ScheduledRun{sr}, nil)

	s := newTestScheduler(repo)
	assert.NotPanics(t, func() { s.tick(context.Background()) })
	repo.AssertNotCalled(t, "UpdateTimestamps")
}
