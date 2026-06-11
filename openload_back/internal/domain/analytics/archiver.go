package analytics

import (
	"context"
	"errors"
)

// ErrArchiverNotConfigured is returned by NoopArchiver when S3 credentials are absent.
var ErrArchiverNotConfigured = errors.New("S3 archiver is not configured: set S3_BUCKET, S3_REGION, AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY")

// RunArchiver handles opt-in archival of per-run ClickHouse timeseries data to
// object storage (S3 / MinIO / Cloudflare R2). The caller owns the lifecycle:
// it is responsible for deleting data from ClickHouse after a successful Archive,
// and for inserting restored data back into ClickHouse after a successful Restore.
type RunArchiver interface {
	// Archive writes history rows and error events for runID to object storage.
	Archive(ctx context.Context, runID string, history []HistoryData, events []ErrorEvent) error
	// Restore retrieves previously archived data. The caller should check Exists
	// first; behaviour on a missing archive is implementation-defined.
	Restore(ctx context.Context, runID string) (history []HistoryData, events []ErrorEvent, err error)
	// Exists reports whether a complete archive for runID is present in object storage.
	Exists(ctx context.Context, runID string) (bool, error)
	// Delete permanently removes archived objects for runID. Idempotent: missing
	// objects are not treated as errors.
	Delete(ctx context.Context, runID string) error
}

// NoopArchiver is used when S3 is not configured. All operations return
// ErrArchiverNotConfigured so the API surfaces a clear 503-level error.
type NoopArchiver struct{}

func (NoopArchiver) Archive(_ context.Context, _ string, _ []HistoryData, _ []ErrorEvent) error {
	return ErrArchiverNotConfigured
}

func (NoopArchiver) Restore(_ context.Context, _ string) ([]HistoryData, []ErrorEvent, error) {
	return nil, nil, ErrArchiverNotConfigured
}

func (NoopArchiver) Exists(_ context.Context, _ string) (bool, error) {
	return false, ErrArchiverNotConfigured
}

func (NoopArchiver) Delete(_ context.Context, _ string) error {
	return ErrArchiverNotConfigured
}
