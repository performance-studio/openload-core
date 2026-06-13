package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// ---- helpers -----------------------------------------------------------------

func newArchiveUC(repo *mockAnalyticsRepo, tsRepo *mockAnalyticsTSRepo, archiver *mockRunArchiver) *Usecase {
	return newMockUCWithArchiver(repo, tsRepo, archiver)
}

func completedRun(runID string) *domanalytics.Run {
	return &domanalytics.Run{
		RunID:  runID,
		Status: domanalytics.RunStatusCompleted,
	}
}

// ---- ArchiveRun --------------------------------------------------------------

func TestArchiveRun_RunNotFound(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return((*domanalytics.Run)(nil), errors.New("not found"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get run")
}

func TestArchiveRun_RunIsRunning_Rejected(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	run := &domanalytics.Run{RunID: "r1", Status: domanalytics.RunStatusRunning}
	repo.On("GetRun", "r1").Return(run, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "RUNNING")
}

func TestArchiveRun_RunIsQueued_Rejected(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	run := &domanalytics.Run{RunID: "r1", Status: domanalytics.RunStatusQueued}
	repo.On("GetRun", "r1").Return(run, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
}

func TestArchiveRun_AlreadyArchived_Rejected(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	now := time.Now()
	run := &domanalytics.Run{RunID: "r1", Status: domanalytics.RunStatusCompleted, ArchivedAt: &now}
	repo.On("GetRun", "r1").Return(run, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already archived")
}

func TestArchiveRun_GetHistoryError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(completedRun("r1"), nil)
	tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{}, errors.New("ch error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fetch history")
}

func TestArchiveRun_GetErrorEventsError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(completedRun("r1"), nil)
	tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "r1").Return([]domanalytics.ErrorEvent{}, errors.New("ch error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "fetch error events")
}

func TestArchiveRun_S3Fails_ClickHouseNotDeleted(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(completedRun("r1"), nil)
	tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "r1").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "r1", mock.Anything, mock.Anything).Return(errors.New("s3 down"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "upload to S3")
	tsRepo.AssertNotCalled(t, "DeleteRunData", mock.Anything)
}

func TestArchiveRun_ClickHouseDeleteFails_UpdateRunNotCalled(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(completedRun("r1"), nil)
	tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "r1").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "r1", mock.Anything, mock.Anything).Return(nil)
	tsRepo.On("DeleteRunData", "r1").Return(errors.New("ch delete failed"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "delete from clickhouse")
	repo.AssertNotCalled(t, "UpdateRun", mock.Anything)
}

func TestArchiveRun_UpdateRunFails(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(completedRun("r1"), nil)
	tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "r1").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "r1", mock.Anything, mock.Anything).Return(nil)
	tsRepo.On("DeleteRunData", "r1").Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(errors.New("pg error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.ArchiveRun(context.Background(), "r1")
	require.Error(t, err)
}

func TestArchiveRun_HappyPath_SetsArchivedAt(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	run := completedRun("r1")
	repo.On("GetRun", "r1").Return(run, nil)
	tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{{UserCount: 5}}, nil)
	tsRepo.On("GetRunErrorEvents", "r1").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "r1", mock.Anything, mock.Anything).Return(nil)
	tsRepo.On("DeleteRunData", "r1").Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	require.NoError(t, uc.ArchiveRun(context.Background(), "r1"))
	require.NotNil(t, run.ArchivedAt, "ArchivedAt must be stamped after successful archive")
	archiver.AssertExpectations(t)
	tsRepo.AssertExpectations(t)
	repo.AssertExpectations(t)
}

func TestArchiveRun_AllTerminalStatuses_Accepted(t *testing.T) {
	t.Parallel()
	terminals := []string{
		domanalytics.RunStatusCompleted,
		domanalytics.RunStatusCompletedWithErrors,
		domanalytics.RunStatusFailed,
		domanalytics.RunStatusStopped,
	}
	for _, status := range terminals {
		status := status
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			repo := &mockAnalyticsRepo{}
			tsRepo := &mockAnalyticsTSRepo{}
			archiver := &mockRunArchiver{}
			run := &domanalytics.Run{RunID: "r1", Status: status}
			repo.On("GetRun", "r1").Return(run, nil)
			tsRepo.On("GetRunHistory", "r1").Return([]domanalytics.HistoryData{}, nil)
			tsRepo.On("GetRunErrorEvents", "r1").Return([]domanalytics.ErrorEvent{}, nil)
			archiver.On("Archive", mock.Anything, "r1", mock.Anything, mock.Anything).Return(nil)
			tsRepo.On("DeleteRunData", "r1").Return(nil)
			repo.On("UpdateRun", mock.Anything).Return(nil)
			uc := newArchiveUC(repo, tsRepo, archiver)
			require.NoError(t, uc.ArchiveRun(context.Background(), "r1"))
		})
	}
}

// ---- RestoreRun --------------------------------------------------------------

func archivedRun(runID string) *domanalytics.Run {
	now := time.Now()
	return &domanalytics.Run{
		RunID:      runID,
		Status:     domanalytics.RunStatusCompleted,
		ArchivedAt: &now,
	}
}

func TestRestoreRun_RunNotFound(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return((*domanalytics.Run)(nil), errors.New("not found"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "get run")
}

func TestRestoreRun_NotArchived_Rejected(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	run := &domanalytics.Run{RunID: "r1", Status: domanalytics.RunStatusCompleted}
	repo.On("GetRun", "r1").Return(run, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not archived")
}

func TestRestoreRun_ExistsCheckFails(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(false, errors.New("s3 error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "check S3")
}

func TestRestoreRun_NotInS3(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(false, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found in S3")
}

func TestRestoreRun_RestoreFails(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(
		[]domanalytics.HistoryData(nil), []domanalytics.ErrorEvent(nil), errors.New("s3 read error"),
	)
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "download from S3")
}

func TestRestoreRun_CreateHistoryFails(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	history := []domanalytics.HistoryData{{UserCount: 1}}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(history, []domanalytics.ErrorEvent(nil), nil)
	tsRepo.On("HasHistory", "r1").Return(false, nil)
	tsRepo.On("CreateHistory", "r1", history).Return(errors.New("ch write error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "insert history into clickhouse")
}

func TestRestoreRun_CreateErrorEventsFails(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	history := []domanalytics.HistoryData{{UserCount: 1}}
	events := []domanalytics.ErrorEvent{{RunID: "r1", StatusCode: 500}}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(history, events, nil)
	tsRepo.On("HasHistory", "r1").Return(false, nil)
	tsRepo.On("CreateHistory", "r1", history).Return(nil)
	tsRepo.On("CreateErrorEvents", "r1", events).Return(errors.New("ch write error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "insert error events into clickhouse")
}

func TestRestoreRun_UpdateRunFails(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(
		[]domanalytics.HistoryData(nil), []domanalytics.ErrorEvent(nil), nil,
	)
	tsRepo.On("HasHistory", "r1").Return(false, nil)
	tsRepo.On("CreateHistory", "r1", []domanalytics.HistoryData(nil)).Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(errors.New("pg error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
}

func TestRestoreRun_HappyPath_ClearsArchivedAt(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	run := archivedRun("r1")
	history := []domanalytics.HistoryData{{UserCount: 3}}
	events := []domanalytics.ErrorEvent{{RunID: "r1", StatusCode: 429}}
	repo.On("GetRun", "r1").Return(run, nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(history, events, nil)
	tsRepo.On("HasHistory", "r1").Return(false, nil)
	tsRepo.On("CreateHistory", "r1", history).Return(nil)
	tsRepo.On("CreateErrorEvents", "r1", events).Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	require.NoError(t, uc.RestoreRun(context.Background(), "r1"))
	assert.Nil(t, run.ArchivedAt, "ArchivedAt must be cleared after restore")
	archiver.AssertExpectations(t)
	tsRepo.AssertExpectations(t)
	repo.AssertExpectations(t)
}

func TestRestoreRun_AlreadyHasHistory_SkipsInsert(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	run := archivedRun("r1")
	repo.On("GetRun", "r1").Return(run, nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(
		[]domanalytics.HistoryData(nil), []domanalytics.ErrorEvent(nil), nil,
	)
	tsRepo.On("HasHistory", "r1").Return(true, nil)
	repo.On("UpdateRun", mock.Anything).Return(nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	require.NoError(t, uc.RestoreRun(context.Background(), "r1"))
	tsRepo.AssertNotCalled(t, "CreateHistory", mock.Anything, mock.Anything)
}

// ---- isTerminal --------------------------------------------------------------

func TestIsTerminal_TerminalStatuses(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		domanalytics.RunStatusCompleted,
		domanalytics.RunStatusCompletedWithErrors,
		domanalytics.RunStatusFailed,
		domanalytics.RunStatusStopped,
	} {
		assert.True(t, isTerminal(s), "expected %q to be terminal", s)
	}
}

func TestIsTerminal_NonTerminalStatuses(t *testing.T) {
	t.Parallel()
	for _, s := range []string{
		domanalytics.RunStatusRunning,
		domanalytics.RunStatusQueued,
		"UNKNOWN",
		"",
	} {
		assert.False(t, isTerminal(s), "expected %q to be non-terminal", s)
	}
}

// ---- ArchiveServiceRuns ------------------------------------------------------

func TestArchiveServiceRuns_ListError_ReturnsError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("ListRunIDsEligibleForArchival", "proj1", "svc1").Return([]string(nil), errors.New("db error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	_, _, err := uc.ArchiveServiceRuns(context.Background(), "proj1", "svc1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list runs for archival")
}

func TestArchiveServiceRuns_EmptyList_ReturnsZero(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("ListRunIDsEligibleForArchival", "", "").Return([]string{}, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	archived, failed, err := uc.ArchiveServiceRuns(context.Background(), "", "")
	require.NoError(t, err)
	assert.Equal(t, 0, archived)
	assert.Equal(t, 0, failed)
}

func TestArchiveServiceRuns_AllSucceed_CountsArchived(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("ListRunIDsEligibleForArchival", "p", "s").Return([]string{"r1", "r2"}, nil)
	for _, id := range []string{"r1", "r2"} {
		repo.On("GetRun", id).Return(completedRun(id), nil)
		tsRepo.On("GetRunHistory", id).Return([]domanalytics.HistoryData{}, nil)
		tsRepo.On("GetRunErrorEvents", id).Return([]domanalytics.ErrorEvent{}, nil)
		archiver.On("Archive", mock.Anything, id, mock.Anything, mock.Anything).Return(nil)
		tsRepo.On("DeleteRunData", id).Return(nil)
		repo.On("UpdateRun", mock.Anything).Return(nil)
	}
	uc := newArchiveUC(repo, tsRepo, archiver)

	archived, failed, err := uc.ArchiveServiceRuns(context.Background(), "p", "s")
	require.NoError(t, err)
	assert.Equal(t, 2, archived)
	assert.Equal(t, 0, failed)
}

func TestArchiveServiceRuns_PartialFailure_CountsBoth(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("ListRunIDsEligibleForArchival", "p", "s").Return([]string{"ok", "fail"}, nil)

	// "ok" succeeds
	repo.On("GetRun", "ok").Return(completedRun("ok"), nil)
	tsRepo.On("GetRunHistory", "ok").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "ok").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "ok", mock.Anything, mock.Anything).Return(nil)
	tsRepo.On("DeleteRunData", "ok").Return(nil)
	repo.On("UpdateRun", mock.Anything).Return(nil)

	// "fail" errors at GetRun
	repo.On("GetRun", "fail").Return((*domanalytics.Run)(nil), errors.New("not found"))

	uc := newArchiveUC(repo, tsRepo, archiver)

	archived, failed, err := uc.ArchiveServiceRuns(context.Background(), "p", "s")
	require.NoError(t, err)
	assert.Equal(t, 1, archived)
	assert.Equal(t, 1, failed)
}

// ---- RunRetentionArchival ----------------------------------------------------

func TestRunRetentionArchival_ListError_ReturnsError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -7)
	repo.On("ListRunIDsForRetention", cutoff).Return([]string(nil), errors.New("db error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	_, _, err := uc.RunRetentionArchival(context.Background(), cutoff)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list runs for retention")
}

func TestRunRetentionArchival_EmptyList_ReturnsZero(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -7)
	repo.On("ListRunIDsForRetention", cutoff).Return([]string{}, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	archived, failed, err := uc.RunRetentionArchival(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 0, archived)
	assert.Equal(t, 0, failed)
}

func TestRunRetentionArchival_AllSucceed_CountsArchived(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -14)
	repo.On("ListRunIDsForRetention", cutoff).Return([]string{"r1", "r2", "r3"}, nil)
	for _, id := range []string{"r1", "r2", "r3"} {
		repo.On("GetRun", id).Return(completedRun(id), nil)
		tsRepo.On("GetRunHistory", id).Return([]domanalytics.HistoryData{}, nil)
		tsRepo.On("GetRunErrorEvents", id).Return([]domanalytics.ErrorEvent{}, nil)
		archiver.On("Archive", mock.Anything, id, mock.Anything, mock.Anything).Return(nil)
		tsRepo.On("DeleteRunData", id).Return(nil)
		repo.On("UpdateRun", mock.Anything).Return(nil)
	}
	uc := newArchiveUC(repo, tsRepo, archiver)

	archived, failed, err := uc.RunRetentionArchival(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 3, archived)
	assert.Equal(t, 0, failed)
}

func TestRunRetentionArchival_PartialFailure_ContinuesBatch(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -7)
	repo.On("ListRunIDsForRetention", cutoff).Return([]string{"a", "b", "c"}, nil)

	// "a" and "c" succeed; "b" fails at S3 upload
	for _, id := range []string{"a", "c"} {
		repo.On("GetRun", id).Return(completedRun(id), nil)
		tsRepo.On("GetRunHistory", id).Return([]domanalytics.HistoryData{}, nil)
		tsRepo.On("GetRunErrorEvents", id).Return([]domanalytics.ErrorEvent{}, nil)
		archiver.On("Archive", mock.Anything, id, mock.Anything, mock.Anything).Return(nil)
		tsRepo.On("DeleteRunData", id).Return(nil)
		repo.On("UpdateRun", mock.Anything).Return(nil)
	}
	repo.On("GetRun", "b").Return(completedRun("b"), nil)
	tsRepo.On("GetRunHistory", "b").Return([]domanalytics.HistoryData{}, nil)
	tsRepo.On("GetRunErrorEvents", "b").Return([]domanalytics.ErrorEvent{}, nil)
	archiver.On("Archive", mock.Anything, "b", mock.Anything, mock.Anything).Return(errors.New("s3 timeout"))

	uc := newArchiveUC(repo, tsRepo, archiver)

	archived, failed, err := uc.RunRetentionArchival(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 2, archived)
	assert.Equal(t, 1, failed)
}

// ---- mockRunArchiver ---------------------------------------------------------
// (defined here so it's co-located with archive tests; uses testify/mock)

type mockRunArchiver struct{ mock.Mock }

func (m *mockRunArchiver) Archive(ctx context.Context, runID string, history []domanalytics.HistoryData, events []domanalytics.ErrorEvent) error {
	return m.Called(ctx, runID, history, events).Error(0)
}

func (m *mockRunArchiver) Restore(ctx context.Context, runID string) ([]domanalytics.HistoryData, []domanalytics.ErrorEvent, error) {
	args := m.Called(ctx, runID)
	history, _ := args.Get(0).([]domanalytics.HistoryData)
	events, _ := args.Get(1).([]domanalytics.ErrorEvent)
	return history, events, args.Error(2)
}

func (m *mockRunArchiver) Exists(ctx context.Context, runID string) (bool, error) {
	args := m.Called(ctx, runID)
	return args.Bool(0), args.Error(1)
}

func (m *mockRunArchiver) Delete(ctx context.Context, runID string) error {
	return m.Called(ctx, runID).Error(0)
}

// ---- PurgeArchivedRuns -------------------------------------------------------

func TestPurgeArchivedRuns_ListError_ReturnsError(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -90)
	repo.On("ListRunIDsForPurge", cutoff).Return([]string(nil), errors.New("db error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	_, _, err := uc.PurgeArchivedRuns(context.Background(), cutoff)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list runs for purge")
}

func TestPurgeArchivedRuns_EmptyList_ReturnsZero(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -90)
	repo.On("ListRunIDsForPurge", cutoff).Return([]string{}, nil)
	uc := newArchiveUC(repo, tsRepo, archiver)

	purged, failed, err := uc.PurgeArchivedRuns(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 0, purged)
	assert.Equal(t, 0, failed)
}

func TestPurgeArchivedRuns_AllSucceed_CountsPurged(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -90)
	repo.On("ListRunIDsForPurge", cutoff).Return([]string{"r1", "r2"}, nil)
	for _, id := range []string{"r1", "r2"} {
		archiver.On("Delete", mock.Anything, id).Return(nil)
		repo.On("DeleteRun", id).Return(nil)
	}
	uc := newArchiveUC(repo, tsRepo, archiver)

	purged, failed, err := uc.PurgeArchivedRuns(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 2, purged)
	assert.Equal(t, 0, failed)
}

func TestPurgeArchivedRuns_S3DeleteFails_CountsFailed(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -90)
	repo.On("ListRunIDsForPurge", cutoff).Return([]string{"ok", "fail"}, nil)

	archiver.On("Delete", mock.Anything, "ok").Return(nil)
	repo.On("DeleteRun", "ok").Return(nil)
	archiver.On("Delete", mock.Anything, "fail").Return(errors.New("s3 error"))

	uc := newArchiveUC(repo, tsRepo, archiver)

	purged, failed, err := uc.PurgeArchivedRuns(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 1, purged)
	assert.Equal(t, 1, failed)
	repo.AssertNotCalled(t, "DeleteRun", "fail")
}

func TestPurgeArchivedRuns_DBDeleteFails_CountsFailed(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	cutoff := time.Now().AddDate(0, 0, -90)
	repo.On("ListRunIDsForPurge", cutoff).Return([]string{"r1"}, nil)
	archiver.On("Delete", mock.Anything, "r1").Return(nil)
	repo.On("DeleteRun", "r1").Return(errors.New("pg error"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	purged, failed, err := uc.PurgeArchivedRuns(context.Background(), cutoff)
	require.NoError(t, err)
	assert.Equal(t, 0, purged)
	assert.Equal(t, 1, failed)
}
