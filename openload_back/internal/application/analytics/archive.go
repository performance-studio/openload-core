package analytics

import (
	"context"
	"fmt"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
)

// ArchiveRun moves a completed run's ClickHouse timeseries data to S3.
//
// Order of operations (fail-safe — ClickHouse data is never deleted unless the
// S3 upload succeeded):
//  1. Verify the run exists and is in a terminal state.
//  2. Fetch history + error events from ClickHouse.
//  3. Upload to S3 via the configured RunArchiver.
//  4. Delete from ClickHouse.
//  5. Stamp run.ArchivedAt in Postgres.
func (u *Usecase) ArchiveRun(ctx context.Context, runID string) error {
	run, err := u.repo.GetRun(runID)
	if err != nil {
		return fmt.Errorf("get run: %w", err)
	}
	if !isTerminal(run.Status) {
		return fmt.Errorf("run %s is still %s; only terminal runs can be archived: %w", runID, run.Status, domanalytics.ErrRunNotTerminal)
	}
	if run.ArchivedAt != nil {
		return fmt.Errorf("run %s is already archived: %w", runID, domanalytics.ErrRunAlreadyArchived)
	}

	history, err := u.tsRepo.GetRunHistory(runID)
	if err != nil {
		return fmt.Errorf("fetch history: %w", err)
	}
	events, err := u.tsRepo.GetRunErrorEvents(runID)
	if err != nil {
		return fmt.Errorf("fetch error events: %w", err)
	}

	if err := u.archiver.Archive(ctx, runID, history, events); err != nil {
		return fmt.Errorf("upload to S3: %w", err)
	}

	// Only delete from ClickHouse after the upload is confirmed.
	if err := u.tsRepo.DeleteRunData(runID); err != nil {
		return fmt.Errorf("delete from clickhouse (S3 copy exists): %w", err)
	}

	now := time.Now().UTC()
	run.ArchivedAt = &now
	return u.repo.UpdateRun(run)
}

// RestoreRun downloads a previously archived run's timeseries data from S3 back
// into ClickHouse and clears the ArchivedAt stamp.
//
//  1. Verify the run exists and is currently archived.
//  2. Check that the archive still exists in S3.
//  3. Download and re-insert into ClickHouse.
//  4. Clear run.ArchivedAt in Postgres.
func (u *Usecase) RestoreRun(ctx context.Context, runID string) error {
	run, err := u.repo.GetRun(runID)
	if err != nil {
		return fmt.Errorf("get run: %w", err)
	}
	if run.ArchivedAt == nil {
		return fmt.Errorf("run %s is not archived: %w", runID, domanalytics.ErrRunNotArchived)
	}

	exists, err := u.archiver.Exists(ctx, runID)
	if err != nil {
		return fmt.Errorf("check S3: %w", err)
	}
	if !exists {
		return fmt.Errorf("archive for run %s not found in S3", runID)
	}

	history, events, err := u.archiver.Restore(ctx, runID)
	if err != nil {
		return fmt.Errorf("download from S3: %w", err)
	}

	// Guard against double-insert if a previous restore partially succeeded.
	alreadyPresent, err := u.tsRepo.HasHistory(runID)
	if err != nil {
		return fmt.Errorf("check clickhouse history: %w", err)
	}
	if !alreadyPresent {
		if err := u.tsRepo.CreateHistory(runID, history); err != nil {
			return fmt.Errorf("insert history into clickhouse: %w", err)
		}
	}
	if len(events) > 0 {
		if err := u.tsRepo.CreateErrorEvents(runID, events); err != nil {
			return fmt.Errorf("insert error events into clickhouse: %w", err)
		}
	}

	run.ArchivedAt = nil
	return u.repo.UpdateRun(run)
}

// ArchiveServiceRuns archives every eligible (terminal, not yet archived) run
// for the given project/service pair. Both IIDs may be empty to target all runs.
// Individual failures are counted but do not abort the batch.
func (u *Usecase) ArchiveServiceRuns(ctx context.Context, projectIID, serviceIID string) (archived, failed int, err error) {
	runIDs, err := u.repo.ListRunIDsEligibleForArchival(projectIID, serviceIID)
	if err != nil {
		return 0, 0, fmt.Errorf("list runs for archival: %w", err)
	}
	for _, id := range runIDs {
		if archErr := u.ArchiveRun(ctx, id); archErr != nil {
			failed++
			continue
		}
		archived++
	}
	return archived, failed, nil
}

// RunRetentionArchival archives all terminal runs whose ended_at is before
// cutoff. Used by the retention scheduler. Individual failures are counted but
// do not abort the batch.
func (u *Usecase) RunRetentionArchival(ctx context.Context, cutoff time.Time) (archived, failed int, err error) {
	runIDs, err := u.repo.ListRunIDsForRetention(cutoff)
	if err != nil {
		return 0, 0, fmt.Errorf("list runs for retention: %w", err)
	}
	for _, id := range runIDs {
		if archErr := u.ArchiveRun(ctx, id); archErr != nil {
			failed++
			continue
		}
		archived++
	}
	return archived, failed, nil
}

// PurgeArchivedRuns permanently deletes S3 objects and postgres records for
// archived runs whose archived_at is before cutoff (the max-retention window).
// Individual failures are counted but do not abort the batch.
func (u *Usecase) PurgeArchivedRuns(ctx context.Context, cutoff time.Time) (purged, failed int, err error) {
	runIDs, err := u.repo.ListRunIDsForPurge(cutoff)
	if err != nil {
		return 0, 0, fmt.Errorf("list runs for purge: %w", err)
	}
	for _, id := range runIDs {
		if delErr := u.archiver.Delete(ctx, id); delErr != nil {
			failed++
			continue
		}
		if delErr := u.repo.DeleteRun(id); delErr != nil {
			failed++
			continue
		}
		purged++
	}
	return purged, failed, nil
}

func isTerminal(status string) bool {
	switch status {
	case domanalytics.RunStatusCompleted,
		domanalytics.RunStatusCompletedWithErrors,
		domanalytics.RunStatusFailed,
		domanalytics.RunStatusStopped:
		return true
	}
	return false
}
