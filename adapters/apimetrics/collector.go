// Package apimetrics provides lightweight per-request telemetry for the Go API.
// A buffered Collector captures every non-diagnostic HTTP call asynchronously,
// batches inserts to PostgreSQL, and runs a daily cleanup to keep the table
// bounded to the last 7 days of data.
package apimetrics

import (
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"gorm.io/gorm"
)

const retainDays = 7

// APIRequestLog is the GORM model persisted to the api_request_logs table.
type APIRequestLog struct {
	ID         uint      `gorm:"primaryKey;autoIncrement"`
	Method     string    `gorm:"size:10;not null"`
	Endpoint   string    `gorm:"size:255;not null"` // normalized route pattern, e.g. /api/v1/runs/:run_id
	StatusCode int       `gorm:"not null"`
	DurationMs int64     `gorm:"not null"`
	CreatedAt  time.Time `gorm:"not null"`
}

func (APIRequestLog) TableName() string { return "api_request_logs" }

// DailyAPIStats holds one day's aggregated counts for the 7-day activity chart.
type DailyAPIStats struct {
	Day       string `json:"day"`        // "Mon 02"
	Successes int64  `json:"successes"`  // 1xx–3xx
	Errors4xx int64  `json:"errors_4xx"` // 4xx
	Errors5xx int64  `json:"errors_5xx"` // 5xx
}

// ErrorCodeCount pairs an HTTP status code with its 7-day hit count.
type ErrorCodeCount struct {
	Code  int   `json:"code"`
	Count int64 `json:"count"`
}

type entry struct {
	Method     string
	Endpoint   string
	StatusCode int
	DurationMs int64
	At         time.Time
}

type statsCache struct {
	history    []DailyAPIStats
	errorCodes []ErrorCodeCount
}

// Collector captures API request telemetry asynchronously.
// Create one with NewCollector; call Stop() on shutdown.
type Collector struct {
	db     *gorm.DB
	buffer chan entry
	done   chan struct{}
	once   sync.Once

	statsMu sync.RWMutex
	stats   statsCache
}

// NewCollector creates a Collector and starts its background write and cleanup goroutines.
func NewCollector(db *gorm.DB) *Collector {
	c := &Collector{
		db:     db,
		buffer: make(chan entry, 4096),
		done:   make(chan struct{}),
	}
	go c.writeLoop()
	go c.cleanupLoop()
	go c.statsRefreshLoop()
	return c
}

// Stop signals background goroutines to exit after flushing any pending data.
func (c *Collector) Stop() {
	c.once.Do(func() { close(c.done) })
}

// Middleware returns a Fiber handler that records every API call.
// /health and /api/v1/app-info are skipped so high-frequency polling
// does not drown out meaningful request data.
func (c *Collector) Middleware() fiber.Handler {
	return func(ctx fiber.Ctx) error {
		p := ctx.Path()
		if p == "/health" || p == "/api/v1/app-info" {
			return ctx.Next()
		}
		start := time.Now()
		err := ctx.Next()
		select {
		case c.buffer <- entry{
			Method:     ctx.Method(),
			Endpoint:   ctx.Route().Path,
			StatusCode: ctx.Response().StatusCode(),
			DurationMs: time.Since(start).Milliseconds(),
			At:         start,
		}:
		default: // buffer full — drop rather than block the request
		}
		return err
	}
}

func (c *Collector) writeLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	batch := make([]APIRequestLog, 0, 200)
	for {
		select {
		case e := <-c.buffer:
			batch = append(batch, APIRequestLog{
				Method:     e.Method,
				Endpoint:   e.Endpoint,
				StatusCode: e.StatusCode,
				DurationMs: e.DurationMs,
				CreatedAt:  e.At,
			})
			if len(batch) >= 200 {
				c.flush(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				c.flush(batch)
				batch = batch[:0]
			}
		case <-c.done:
			// Drain without blocking: new entries may arrive concurrently until
			// producers observe the closed done channel, so use select+default.
		drain:
			for {
				select {
				case e := <-c.buffer:
					batch = append(batch, APIRequestLog{
						Method:     e.Method,
						Endpoint:   e.Endpoint,
						StatusCode: e.StatusCode,
						DurationMs: e.DurationMs,
						CreatedAt:  e.At,
					})
				default:
					break drain
				}
			}
			if len(batch) > 0 {
				c.flush(batch)
			}
			return
		}
	}
}

func (c *Collector) flush(batch []APIRequestLog) {
	if err := c.db.Create(&batch).Error; err != nil {
		log.Errorw("api metrics flush error", "error", err)
	}
}

func (c *Collector) cleanupLoop() {
	c.purgeOld() // run immediately on startup
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			c.purgeOld()
		case <-c.done:
			return
		}
	}
}

func (c *Collector) purgeOld() {
	cutoff := time.Now().AddDate(0, 0, -retainDays)
	result := c.db.Where("created_at < ?", cutoff).Delete(&APIRequestLog{})
	if result.Error != nil {
		log.Errorw("api metrics cleanup error", "error", result.Error)
		return
	}
	if result.RowsAffected > 0 {
		log.Infow("api metrics cleanup", "deleted_rows", result.RowsAffected, "retain_days", retainDays)
	}
}

// Last7DaysStats returns the most recently computed daily aggregates and top
// error codes. Results are pre-computed by statsRefreshLoop every 30 seconds
// so this call never blocks on a DB query.
func (c *Collector) Last7DaysStats() ([]DailyAPIStats, []ErrorCodeCount) {
	c.statsMu.RLock()
	defer c.statsMu.RUnlock()
	return c.stats.history, c.stats.errorCodes
}

func (c *Collector) statsRefreshLoop() {
	c.refreshStats() // populate cache immediately on startup
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			c.refreshStats()
		case <-c.done:
			return
		}
	}
}

func (c *Collector) refreshStats() {
	type dayRow struct {
		Day       time.Time
		Successes int64
		Errors4xx int64 `gorm:"column:errors4xx"`
		Errors5xx int64 `gorm:"column:errors5xx"`
	}
	var dayRows []dayRow
	c.db.Raw(`
		SELECT
			date_trunc('day', created_at)                                          AS day,
			SUM(CASE WHEN status_code < 400             THEN 1 ELSE 0 END)         AS successes,
			SUM(CASE WHEN status_code BETWEEN 400 AND 499 THEN 1 ELSE 0 END)       AS errors4xx,
			SUM(CASE WHEN status_code >= 500            THEN 1 ELSE 0 END)         AS errors5xx
		FROM api_request_logs
		WHERE created_at >= NOW() - INTERVAL '7 days'
		GROUP BY date_trunc('day', created_at)
		ORDER BY day ASC
	`).Scan(&dayRows)

	history := make([]DailyAPIStats, 0, len(dayRows))
	for _, r := range dayRows {
		history = append(history, DailyAPIStats{
			Day:       r.Day.UTC().Format("Mon 02"),
			Successes: r.Successes,
			Errors4xx: r.Errors4xx,
			Errors5xx: r.Errors5xx,
		})
	}

	type codeRow struct {
		StatusCode int
		Count      int64
	}
	var codeRows []codeRow
	c.db.Raw(`
		SELECT status_code, COUNT(*) AS count
		FROM api_request_logs
		WHERE created_at >= NOW() - INTERVAL '7 days'
		  AND status_code >= 400
		GROUP BY status_code
		ORDER BY count DESC
		LIMIT 10
	`).Scan(&codeRows)

	errCodes := make([]ErrorCodeCount, 0, len(codeRows))
	for _, r := range codeRows {
		errCodes = append(errCodes, ErrorCodeCount{Code: r.StatusCode, Count: r.Count})
	}

	c.statsMu.Lock()
	c.stats = statsCache{history: history, errorCodes: errCodes}
	c.statsMu.Unlock()
}
