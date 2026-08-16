package postgres

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	domfleet "openload-backend/internal/domain/fleet"
)

// ShardRepository persists fleet shard assignments.
type ShardRepository struct {
	db *gorm.DB
}

func NewShardRepository(db *gorm.DB) *ShardRepository {
	return &ShardRepository{db: db}
}

// RecordShard upserts a shard assignment.
//
// Upsert rather than insert: dispatch can be retried, and a duplicate row would
// make the same shard look like two, so a run would appear to be missing one
// result forever.
func (r *ShardRepository) RecordShard(rec domfleet.ShardRecord) error {
	rec.UpdatedAt = time.Now()
	if rec.DispatchedAt.IsZero() {
		rec.DispatchedAt = rec.UpdatedAt
	}
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "run_id"}, {Name: "shard_index"}},
		DoUpdates: clause.AssignmentColumns([]string{"worker_id", "status", "deadline_at", "updated_at"}),
	}).Create(&rec).Error
}

func (r *ShardRepository) MarkShardStatus(runID string, shardIndex int, status string) error {
	return r.db.Model(&domfleet.ShardRecord{}).
		Where("run_id = ? AND shard_index = ?", runID, shardIndex).
		Updates(map[string]any{"status": status, "updated_at": time.Now()}).Error
}

// RecordShardOutcome writes a finished shard's status and summary metrics.
//
// Truncates the error text: it comes from a remote process and is stored in a
// sized column, so an unbounded message would fail the write and lose the
// outcome along with it.
func (r *ShardRepository) RecordShardOutcome(runID string, shardIndex int, out domfleet.ShardOutcome) error {
	const maxErrLen = 1000
	if len(out.Error) > maxErrLen {
		out.Error = out.Error[:maxErrLen]
	}
	return r.db.Model(&domfleet.ShardRecord{}).
		Where("run_id = ? AND shard_index = ?", runID, shardIndex).
		Updates(map[string]any{
			"status":     out.Status,
			"requests":   out.Requests,
			"failures":   out.Failures,
			"p50_ms":     out.P50MS,
			"p95_ms":     out.P95MS,
			"p99_ms":     out.P99MS,
			"error":      out.Error,
			"updated_at": time.Now(),
		}).Error
}

// UnfinishedRunIDs returns runs with a shard still marked running past its
// deadline.
//
// The deadline filter is what makes this safe to call at boot: a run whose
// deadline has not passed might still be legitimately in flight, and reaping it
// would kill a healthy run that merely outlived a master restart.
func (r *ShardRepository) UnfinishedRunIDs(now time.Time) ([]string, error) {
	var runIDs []string
	err := r.db.Model(&domfleet.ShardRecord{}).
		Distinct("run_id").
		Where("status = ? AND deadline_at < ?", domfleet.ShardRunning, now).
		Pluck("run_id", &runIDs).Error
	return runIDs, err
}

func (r *ShardRepository) DeleteShards(runID string) error {
	return r.db.Where("run_id = ?", runID).Delete(&domfleet.ShardRecord{}).Error
}

func (r *ShardRepository) ShardsForRun(runID string) ([]domfleet.ShardRecord, error) {
	var out []domfleet.ShardRecord
	err := r.db.Where("run_id = ?", runID).Order("shard_index").Find(&out).Error
	return out, err
}
