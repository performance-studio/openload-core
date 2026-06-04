package clickhouse

import (
	"github.com/gofiber/fiber/v3/log"
	domanalytics "openload-backend/internal/domain/analytics"

	"gorm.io/gorm"
)

// tryAlter executes an idempotent ALTER TABLE statement. With IF NOT EXISTS / IF EXISTS,
// ClickHouse only errors on structural problems (permissions, disk full, schema mismatch),
// not on already-applied alters. Any error is therefore worth propagating.
func tryAlter(db *gorm.DB, stmt string) error {
	if err := db.Exec(stmt).Error; err != nil {
		log.Warnw("migration: ALTER failed", "error", err)
		return err
	}
	return nil
}

type HistoryRepository struct {
	db *gorm.DB
}

func NewHistoryRepository(db *gorm.DB) *HistoryRepository {
	return &HistoryRepository{db: db}
}

// historyRow represents the ClickHouse table schema
type historyRow struct {
	RunID            string  `gorm:"column:run_id" json:"run_id"`
	ScheduledRunID   *string `gorm:"column:scheduled_run_id" json:"scheduled_run_id"`
	Timestamp        int     `gorm:"column:timestamp" json:"timestamp"`
	UserCount        int32   `gorm:"column:user_count" json:"user_count"`
	ReqPerSec        float64 `gorm:"column:req_per_sec" json:"req_per_sec"`
	FailuresPerSec   float64 `gorm:"column:failures_per_sec" json:"failures_per_sec"`
	Median           float64 `gorm:"column:median" json:"median"`
	Avg              float64 `gorm:"column:avg" json:"avg"`
	Min              float64 `gorm:"column:min" json:"min"`
	Max              float64 `gorm:"column:max" json:"max"`
	P50              float64 `gorm:"column:p50" json:"p50"`
	P75              float64 `gorm:"column:p75" json:"p75"`
	P95              float64 `gorm:"column:p95" json:"p95"`
	P99              float64 `gorm:"column:p99" json:"p99"`
	PassP50          float64 `gorm:"column:pass_p50" json:"pass_p50"`
	PassP75          float64 `gorm:"column:pass_p75" json:"pass_p75"`
	PassP95          float64 `gorm:"column:pass_p95" json:"pass_p95"`
	PassP99          float64 `gorm:"column:pass_p99" json:"pass_p99"`
	FailP50          float64 `gorm:"column:fail_p50" json:"fail_p50"`
	FailP75          float64 `gorm:"column:fail_p75" json:"fail_p75"`
	FailP95          float64 `gorm:"column:fail_p95" json:"fail_p95"`
	FailP99          float64 `gorm:"column:fail_p99" json:"fail_p99"`
	HandshakeP50     float64 `gorm:"column:handshake_p50" json:"handshake_p50"`
	HandshakeP75     float64 `gorm:"column:handshake_p75" json:"handshake_p75"`
	HandshakeP95     float64 `gorm:"column:handshake_p95" json:"handshake_p95"`
	HandshakeP99     float64 `gorm:"column:handshake_p99" json:"handshake_p99"`
	HandshakePassP50 float64 `gorm:"column:handshake_pass_p50" json:"handshake_pass_p50"`
	HandshakePassP75 float64 `gorm:"column:handshake_pass_p75" json:"handshake_pass_p75"`
	HandshakePassP95 float64 `gorm:"column:handshake_pass_p95" json:"handshake_pass_p95"`
	HandshakePassP99 float64 `gorm:"column:handshake_pass_p99" json:"handshake_pass_p99"`
	HandshakeFailP50 float64 `gorm:"column:handshake_fail_p50" json:"handshake_fail_p50"`
	HandshakeFailP75 float64 `gorm:"column:handshake_fail_p75" json:"handshake_fail_p75"`
	HandshakeFailP95 float64 `gorm:"column:handshake_fail_p95" json:"handshake_fail_p95"`
	HandshakeFailP99 float64 `gorm:"column:handshake_fail_p99" json:"handshake_fail_p99"`
	MessageP50       float64 `gorm:"column:message_p50" json:"message_p50"`
	MessageP75       float64 `gorm:"column:message_p75" json:"message_p75"`
	MessageP95       float64 `gorm:"column:message_p95" json:"message_p95"`
	MessageP99       float64 `gorm:"column:message_p99" json:"message_p99"`
	MessagePassP50   float64 `gorm:"column:message_pass_p50" json:"message_pass_p50"`
	MessagePassP75   float64 `gorm:"column:message_pass_p75" json:"message_pass_p75"`
	MessagePassP95   float64 `gorm:"column:message_pass_p95" json:"message_pass_p95"`
	MessagePassP99   float64 `gorm:"column:message_pass_p99" json:"message_pass_p99"`
	MessageFailP50   float64 `gorm:"column:message_fail_p50" json:"message_fail_p50"`
	MessageFailP75   float64 `gorm:"column:message_fail_p75" json:"message_fail_p75"`
	MessageFailP95   float64 `gorm:"column:message_fail_p95" json:"message_fail_p95"`
	MessageFailP99   float64 `gorm:"column:message_fail_p99" json:"message_fail_p99"`
}

// errorEventRow represents the ClickHouse error_events table schema
type errorEventRow struct {
	RunID           string  `gorm:"column:run_id"`
	Timestamp       float64 `gorm:"column:timestamp"`
	RouteMethod     string  `gorm:"column:route_method"`
	RoutePath       string  `gorm:"column:route_path"`
	StatusCode      int32   `gorm:"column:status_code"`
	ResponseTimeMS  float64 `gorm:"column:response_time_ms"`
	RequestHeaders  string  `gorm:"column:request_headers"`
	QueryParams     string  `gorm:"column:query_params"`
	RequestBody     string  `gorm:"column:request_body"`
	ResponseBody    string  `gorm:"column:response_body"`
	ResponseHeaders string  `gorm:"column:response_headers"`
}

func (errorEventRow) TableName() string { return "error_events" }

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
			Timestamp:        row.Timestamp,
			UserCount:        int(row.UserCount),
			ReqPerSec:        row.ReqPerSec,
			FailuresPerSec:   row.FailuresPerSec,
			Median:           row.Median,
			Avg:              row.Avg,
			Min:              row.Min,
			Max:              row.Max,
			P50:              row.P50,
			P75:              row.P75,
			P95:              row.P95,
			P99:              row.P99,
			PassP50:          row.PassP50,
			PassP75:          row.PassP75,
			PassP95:          row.PassP95,
			PassP99:          row.PassP99,
			FailP50:          row.FailP50,
			FailP75:          row.FailP75,
			FailP95:          row.FailP95,
			FailP99:          row.FailP99,
			HandshakeP50:     row.HandshakeP50,
			HandshakeP75:     row.HandshakeP75,
			HandshakeP95:     row.HandshakeP95,
			HandshakeP99:     row.HandshakeP99,
			HandshakePassP50: row.HandshakePassP50,
			HandshakePassP75: row.HandshakePassP75,
			HandshakePassP95: row.HandshakePassP95,
			HandshakePassP99: row.HandshakePassP99,
			HandshakeFailP50: row.HandshakeFailP50,
			HandshakeFailP75: row.HandshakeFailP75,
			HandshakeFailP95: row.HandshakeFailP95,
			HandshakeFailP99: row.HandshakeFailP99,
			MessageP50:       row.MessageP50,
			MessageP75:       row.MessageP75,
			MessageP95:       row.MessageP95,
			MessageP99:       row.MessageP99,
			MessagePassP50:   row.MessagePassP50,
			MessagePassP75:   row.MessagePassP75,
			MessagePassP95:   row.MessagePassP95,
			MessagePassP99:   row.MessagePassP99,
			MessageFailP50:   row.MessageFailP50,
			MessageFailP75:   row.MessageFailP75,
			MessageFailP95:   row.MessageFailP95,
			MessageFailP99:   row.MessageFailP99,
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

func (r *HistoryRepository) CreateHistory(runID string, history []domanalytics.HistoryData) error {
	if len(history) == 0 {
		return nil
	}

	rows := make([]historyRow, len(history))
	for i, h := range history {
		rows[i] = historyRow{
			RunID:            runID,
			ScheduledRunID:   h.ScheduledRunID,
			Timestamp:        h.Timestamp,
			UserCount:        int32(h.UserCount),
			ReqPerSec:        h.ReqPerSec,
			FailuresPerSec:   h.FailuresPerSec,
			Median:           h.Median,
			Avg:              h.Avg,
			Min:              h.Min,
			Max:              h.Max,
			P50:              h.P50,
			P75:              h.P75,
			P95:              h.P95,
			P99:              h.P99,
			PassP50:          h.PassP50,
			PassP75:          h.PassP75,
			PassP95:          h.PassP95,
			PassP99:          h.PassP99,
			FailP50:          h.FailP50,
			FailP75:          h.FailP75,
			FailP95:          h.FailP95,
			FailP99:          h.FailP99,
			HandshakeP50:     h.HandshakeP50,
			HandshakeP75:     h.HandshakeP75,
			HandshakeP95:     h.HandshakeP95,
			HandshakeP99:     h.HandshakeP99,
			HandshakePassP50: h.HandshakePassP50,
			HandshakePassP75: h.HandshakePassP75,
			HandshakePassP95: h.HandshakePassP95,
			HandshakePassP99: h.HandshakePassP99,
			HandshakeFailP50: h.HandshakeFailP50,
			HandshakeFailP75: h.HandshakeFailP75,
			HandshakeFailP95: h.HandshakeFailP95,
			HandshakeFailP99: h.HandshakeFailP99,
			MessageP50:       h.MessageP50,
			MessageP75:       h.MessageP75,
			MessageP95:       h.MessageP95,
			MessageP99:       h.MessageP99,
			MessagePassP50:   h.MessagePassP50,
			MessagePassP75:   h.MessagePassP75,
			MessagePassP95:   h.MessagePassP95,
			MessagePassP99:   h.MessagePassP99,
			MessageFailP50:   h.MessageFailP50,
			MessageFailP75:   h.MessageFailP75,
			MessageFailP95:   h.MessageFailP95,
			MessageFailP99:   h.MessageFailP99,
		}
	}

	return r.db.Create(&rows).Error
}

const maxErrorEventFieldBytes = 4 * 1024 // 4 KB cap per field to keep ClickHouse row sizes bounded

func truncateField(s string) string {
	if len(s) <= maxErrorEventFieldBytes {
		return s
	}
	return s[:maxErrorEventFieldBytes]
}

func (r *HistoryRepository) CreateErrorEvents(runID string, events []domanalytics.ErrorEvent) error {
	if len(events) == 0 {
		return nil
	}
	rows := make([]errorEventRow, len(events))
	for i, e := range events {
		rows[i] = errorEventRow{
			RunID:           runID,
			Timestamp:       e.Timestamp,
			RouteMethod:     e.RouteMethod,
			RoutePath:       e.RoutePath,
			StatusCode:      int32(e.StatusCode),
			ResponseTimeMS:  e.ResponseTimeMS,
			RequestHeaders:  truncateField(e.RequestHeaders),
			QueryParams:     e.QueryParams,
			RequestBody:     e.RequestBody,
			ResponseBody:    truncateField(e.ResponseBody),
			ResponseHeaders: truncateField(e.ResponseHeaders),
		}
	}
	return r.db.Create(&rows).Error
}

func (r *HistoryRepository) GetRunErrorEvents(runID string) ([]domanalytics.ErrorEvent, error) {
	var rows []errorEventRow
	if err := r.db.Where("run_id = ?", runID).Order("timestamp asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]domanalytics.ErrorEvent, len(rows))
	for i, row := range rows {
		result[i] = domanalytics.ErrorEvent{
			RunID:           row.RunID,
			Timestamp:       row.Timestamp,
			RouteMethod:     row.RouteMethod,
			RoutePath:       row.RoutePath,
			StatusCode:      int(row.StatusCode),
			ResponseTimeMS:  row.ResponseTimeMS,
			RequestHeaders:  row.RequestHeaders,
			QueryParams:     row.QueryParams,
			RequestBody:     row.RequestBody,
			ResponseBody:    row.ResponseBody,
			ResponseHeaders: row.ResponseHeaders,
		}
	}
	return result, nil
}

func (r *HistoryRepository) GetRunErrorEventsPaginated(runID string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	var rows []errorEventRow
	if err := r.db.Where("run_id = ?", runID).Order("timestamp asc").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]domanalytics.ErrorEvent, len(rows))
	for i, row := range rows {
		result[i] = domanalytics.ErrorEvent{
			RunID:           row.RunID,
			Timestamp:       row.Timestamp,
			RouteMethod:     row.RouteMethod,
			RoutePath:       row.RoutePath,
			StatusCode:      int(row.StatusCode),
			ResponseTimeMS:  row.ResponseTimeMS,
			RequestHeaders:  row.RequestHeaders,
			QueryParams:     row.QueryParams,
			RequestBody:     row.RequestBody,
			ResponseBody:    row.ResponseBody,
			ResponseHeaders: row.ResponseHeaders,
		}
	}
	return result, nil
}

func (r *HistoryRepository) GetRunErrorEventsCount(runID string) (int, error) {
	var count int64
	if err := r.db.Where("run_id = ?", runID).Model(&errorEventRow{}).Count(&count).Error; err != nil {
		return 0, err
	}
	return int(count), nil
}

func (r *HistoryRepository) DeleteRunData(runID string) error {
	if err := r.db.Where("run_id = ?", runID).Delete(&historyRow{}).Error; err != nil {
		return err
	}
	if err := r.db.Where("run_id = ?", runID).Delete(&errorEventRow{}).Error; err != nil {
		return err
	}
	return nil
}

func (r *HistoryRepository) DeleteRunDataBatch(runIDs []string) error {
	if len(runIDs) == 0 {
		return nil
	}
	if err := r.db.Where("run_id IN ?", runIDs).Delete(&historyRow{}).Error; err != nil {
		return err
	}
	if err := r.db.Where("run_id IN ?", runIDs).Delete(&errorEventRow{}).Error; err != nil {
		return err
	}
	return nil
}

func Migrate(db *gorm.DB) error {
	// alter is a fail-fast wrapper: records the first error and skips subsequent calls.
	var firstAlterErr error
	alter := func(stmt string) {
		if firstAlterErr == nil {
			firstAlterErr = tryAlter(db, stmt)
		}
	}

	// Try to add the scheduled_run_id column if it doesn't exist
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS scheduled_run_id Nullable(String)`)

	// Migrate timestamp from UInt32 to Float64 if needed (new installs get Float64 directly)
	alter(`ALTER TABLE history_data MODIFY COLUMN IF EXISTS timestamp Float64`)

	if firstAlterErr != nil {
		return firstAlterErr
	}

	// Create history_data table with all columns if it doesn't exist
	if err := db.Exec(`
	CREATE TABLE IF NOT EXISTS history_data (
		run_id           String,
		scheduled_run_id Nullable(String),
		timestamp        Float64,
		user_count       Int32,
		req_per_sec      Float64,
		failures_per_sec Float64,
		median           Float64,
		avg              Float64,
		min              Float64,
		max              Float64,
		p50              Float64,
		p75              Float64,
		p95              Float64,
		p99              Float64,
		pass_p50         Float64 DEFAULT 0,
		pass_p75         Float64 DEFAULT 0,
		pass_p95         Float64 DEFAULT 0,
		pass_p99         Float64 DEFAULT 0,
		fail_p50           Float64 DEFAULT 0,
		fail_p75           Float64 DEFAULT 0,
		fail_p95           Float64 DEFAULT 0,
		fail_p99           Float64 DEFAULT 0,
		handshake_p50      Float64 DEFAULT 0,
		handshake_p75      Float64 DEFAULT 0,
		handshake_p95      Float64 DEFAULT 0,
		handshake_p99      Float64 DEFAULT 0,
		handshake_pass_p50 Float64 DEFAULT 0,
		handshake_pass_p75 Float64 DEFAULT 0,
		handshake_pass_p95 Float64 DEFAULT 0,
		handshake_pass_p99 Float64 DEFAULT 0,
		handshake_fail_p50 Float64 DEFAULT 0,
		handshake_fail_p75 Float64 DEFAULT 0,
		handshake_fail_p95 Float64 DEFAULT 0,
		handshake_fail_p99 Float64 DEFAULT 0,
		message_p50        Float64 DEFAULT 0,
		message_p75        Float64 DEFAULT 0,
		message_p95        Float64 DEFAULT 0,
		message_p99        Float64 DEFAULT 0,
		message_pass_p50   Float64 DEFAULT 0,
		message_pass_p75   Float64 DEFAULT 0,
		message_pass_p95   Float64 DEFAULT 0,
		message_pass_p99   Float64 DEFAULT 0,
		message_fail_p50   Float64 DEFAULT 0,
		message_fail_p75   Float64 DEFAULT 0,
		message_fail_p95   Float64 DEFAULT 0,
		message_fail_p99   Float64 DEFAULT 0
	) ENGINE = MergeTree()
	ORDER BY (run_id, timestamp);
	`).Error; err != nil {
		return err
	}

	// Add pass/fail percentile columns for existing installations.
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS pass_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS pass_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS pass_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS pass_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS fail_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS fail_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS fail_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS fail_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_pass_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_pass_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_pass_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_pass_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_fail_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_fail_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_fail_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS handshake_fail_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_pass_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_pass_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_pass_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_pass_p99 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_fail_p50 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_fail_p75 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_fail_p95 Float64 DEFAULT 0`)
	alter(`ALTER TABLE history_data ADD COLUMN IF NOT EXISTS message_fail_p99 Float64 DEFAULT 0`)

	if firstAlterErr != nil {
		return firstAlterErr
	}

	// Add new columns to error_events if upgrading from older schema.
	alter(`ALTER TABLE error_events ADD COLUMN IF NOT EXISTS request_headers String DEFAULT ''`)
	alter(`ALTER TABLE error_events ADD COLUMN IF NOT EXISTS query_params String DEFAULT ''`)
	alter(`ALTER TABLE error_events ADD COLUMN IF NOT EXISTS request_body String DEFAULT ''`)
	alter(`ALTER TABLE error_events ADD COLUMN IF NOT EXISTS response_body String DEFAULT ''`)
	alter(`ALTER TABLE error_events ADD COLUMN IF NOT EXISTS response_headers String DEFAULT ''`)

	if firstAlterErr != nil {
		return firstAlterErr
	}

	// Create error_events table
	return db.Exec(`
	CREATE TABLE IF NOT EXISTS error_events (
		run_id           String,
		timestamp        Float64,
		route_method     String,
		route_path       String,
		status_code      Int32,
		response_time_ms Float64,
		request_headers  String DEFAULT '',
		query_params     String DEFAULT '',
		request_body     String DEFAULT '',
		response_body    String DEFAULT '',
		response_headers String DEFAULT ''
	) ENGINE = MergeTree()
	ORDER BY (run_id, timestamp);
	`).Error
}
