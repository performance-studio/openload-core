package clickhouse

import (
	domanalytics "openload-backend/internal/domain/analytics"
	"gorm.io/gorm"
)

type HistoryRepository struct {
	db *gorm.DB
}

func NewHistoryRepository(db *gorm.DB) *HistoryRepository {
	return &HistoryRepository{db: db}
}

// historyRow represents the ClickHouse table schema
type historyRow struct {
	RunID          string  `gorm:"column:run_id" json:"run_id"`
	ScheduledRunID *string `gorm:"column:scheduled_run_id" json:"scheduled_run_id"`
	Timestamp      int32   `gorm:"column:timestamp" json:"timestamp"`
	UserCount      int32   `gorm:"column:user_count" json:"user_count"`
	ReqPerSec      float64 `gorm:"column:req_per_sec" json:"req_per_sec"`
	FailuresPerSec float64 `gorm:"column:failures_per_sec" json:"failures_per_sec"`
	Median         float64 `gorm:"column:median" json:"median"`
	Avg            float64 `gorm:"column:avg" json:"avg"`
	Min            float64 `gorm:"column:min" json:"min"`
	Max            float64 `gorm:"column:max" json:"max"`
	P50            float64 `gorm:"column:p50" json:"p50"`
	P75            float64 `gorm:"column:p75" json:"p75"`
	P95            float64 `gorm:"column:p95" json:"p95"`
	P99            float64 `gorm:"column:p99" json:"p99"`
}

func (historyRow) TableName() string {
	return "history_data"
}

func (r *HistoryRepository) GetRunHistory(runID string) ([]domanalytics.HistoryData, error) {
	var rows []historyRow
	if err := r.db.Where("run_id = ?", runID).Order("timestamp asc").Find(&rows).Error; err != nil {
		return nil, err
	}

	result := make([]domanalytics.HistoryData, len(rows))
	for i, row := range rows {
		result[i] = domanalytics.HistoryData{
			Timestamp:      int(row.Timestamp),
			UserCount:      int(row.UserCount),
			ReqPerSec:      row.ReqPerSec,
			FailuresPerSec: row.FailuresPerSec,
			Median:         row.Median,
			Avg:            row.Avg,
			Min:            row.Min,
			Max:            row.Max,
			P50:            row.P50,
			P75:            row.P75,
			P95:            row.P95,
			P99:            row.P99,
		}
	}

	return result, nil
}

func (r *HistoryRepository) HasHistory(runID string) (bool, error) {
	var count int64
	if err := r.db.Model(&historyRow{}).Where("run_id = ?", runID).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// HasHistoryBatch checks which runs have history in a single query
func (r *HistoryRepository) HasHistoryBatch(runIDs []string) (map[string]bool, error) {
	if len(runIDs) == 0 {
		return map[string]bool{}, nil
	}

	// Get distinct run IDs that have history
	var runsWithHistory []string
	if err := r.db.Model(&historyRow{}).
		Where("run_id IN ?", runIDs).
		Distinct("run_id").
		Pluck("run_id", &runsWithHistory).Error; err != nil {
		return nil, err
	}

	// Build result map
	result := make(map[string]bool, len(runIDs))
	for _, id := range runIDs {
		result[id] = false
	}
	for _, id := range runsWithHistory {
		result[id] = true
	}

	return result, nil
}

// GetRunsByScheduledRunID retrieves all distinct runs executed by a scheduled run
func (r *HistoryRepository) GetRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	var runIDs []string
	if err := r.db.Model(&historyRow{}).
		Where("scheduled_run_id = ?", scheduledRunID).
		Distinct("run_id").
		Order("run_id desc").
		Pluck("run_id", &runIDs).Error; err != nil {
		return nil, err
	}
	return runIDs, nil
}

func (r *HistoryRepository) CreateHistory(runID string, history []domanalytics.HistoryData) error {
	if len(history) == 0 {
		return nil
	}

	rows := make([]historyRow, len(history))
	for i, h := range history {
		rows[i] = historyRow{
			RunID:          runID,
			ScheduledRunID: h.ScheduledRunID,
			Timestamp:      int32(h.Timestamp),
			UserCount:      int32(h.UserCount),
			ReqPerSec:      h.ReqPerSec,
			FailuresPerSec: h.FailuresPerSec,
			Median:         h.Median,
			Avg:            h.Avg,
			Min:            h.Min,
			Max:            h.Max,
			P50:            h.P50,
			P75:            h.P75,
			P95:            h.P95,
			P99:            h.P99,
		}
	}

	return r.db.Create(&rows).Error
}

func Migrate(db *gorm.DB) error {
	// Try to add the scheduled_run_id column if it doesn't exist
	// ClickHouse doesn't support standard ALTER TABLE, so we use a migration pattern
	alterSQL := `
	ALTER TABLE history_data ADD COLUMN IF NOT EXISTS scheduled_run_id Nullable(String)
	`

	// Attempt to add the column (will silently fail if table doesn't exist yet)
	_ = db.Exec(alterSQL).Error

	// Create table with all columns if it doesn't exist
	sql := `
	CREATE TABLE IF NOT EXISTS history_data (
		run_id          String,
		scheduled_run_id Nullable(String),
		timestamp       UInt32,
		user_count      Int32,
		req_per_sec     Float64,
		failures_per_sec Float64,
		median          Float64,
		avg             Float64,
		min             Float64,
		max             Float64,
		p50             Float64,
		p75             Float64,
		p95             Float64,
		p99             Float64
	) ENGINE = MergeTree()
	ORDER BY (run_id, timestamp);
	`

	return db.Exec(sql).Error
}
