package analytics

import (
	"context"
	"errors"
	"testing"

	domanalytics "openload-backend/internal/domain/analytics"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestRestoreRun_HasHistoryError_Propagates covers the HasHistory error branch
// in RestoreRun (archive.go) — the guard added to avoid double-inserting on a
// partially-completed restore must surface a query failure rather than silently
// re-inserting.
func TestRestoreRun_HasHistoryError_Propagates(t *testing.T) {
	t.Parallel()
	repo := &mockAnalyticsRepo{}
	tsRepo := &mockAnalyticsTSRepo{}
	archiver := &mockRunArchiver{}
	repo.On("GetRun", "r1").Return(archivedRun("r1"), nil)
	archiver.On("Exists", mock.Anything, "r1").Return(true, nil)
	archiver.On("Restore", mock.Anything, "r1").Return(
		[]domanalytics.HistoryData(nil), []domanalytics.ErrorEvent(nil), nil,
	)
	tsRepo.On("HasHistory", "r1").Return(false, errors.New("ch query failed"))
	uc := newArchiveUC(repo, tsRepo, archiver)

	err := uc.RestoreRun(context.Background(), "r1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "check clickhouse history")
	tsRepo.AssertNotCalled(t, "CreateHistory", mock.Anything, mock.Anything)
	repo.AssertNotCalled(t, "UpdateRun", mock.Anything)
}
