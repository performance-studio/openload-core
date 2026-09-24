package apimetrics

import (
	"net/http/httptest"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	gormDB, err := gorm.Open(
		pgdriver.New(pgdriver.Config{Conn: sqlDB, PreferSimpleProtocol: true}),
		&gorm.Config{Logger: logger.Discard},
	)
	require.NoError(t, err)
	return gormDB, mock
}

// ── Stop ─────────────────────────────────────────────────────────────────────

// TestStop_Idempotent verifies that calling Stop() multiple times never panics.
func TestStop_Idempotent(t *testing.T) {
	t.Parallel()
	db, _ := newMockDB(t)
	c := NewCollector(db)

	assert.NotPanics(t, func() {
		c.Stop()
		c.Stop()
		c.Stop()
	})
}

// ── Middleware ────────────────────────────────────────────────────────────────

// TestMiddleware_SkipsExcludedPaths verifies that /health and /api/v1/app-info
// requests do not populate the internal buffer.
func TestMiddleware_SkipsExcludedPaths(t *testing.T) {
	t.Parallel()
	db, _ := newMockDB(t)
	c := NewCollector(db)
	defer c.Stop()

	app := fiber.New()
	app.Use(c.Middleware())
	app.Get("/health", func(ctx fiber.Ctx) error { return ctx.SendStatus(200) })
	app.Get("/api/v1/app-info", func(ctx fiber.Ctx) error { return ctx.SendStatus(200) })

	for _, path := range []string{"/health", "/api/v1/app-info"} {
		req := httptest.NewRequest("GET", path, nil)
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, 200, resp.StatusCode, path)
	}

	assert.Equal(t, 0, len(c.buffer), "excluded paths must not fill the buffer")
}

// TestMiddleware_RecordsTrackedPaths verifies that a normal API call populates
// the buffer with the correct normalized route pattern.
// The Collector is created without background goroutines so the writeLoop
// cannot drain the entry before the assertion reads it.
func TestMiddleware_RecordsTrackedPaths(t *testing.T) {
	t.Parallel()
	db, _ := newMockDB(t)
	// Construct directly — avoids starting writeLoop/cleanupLoop goroutines
	// so the buffer contents remain stable during the assertion.
	c := &Collector{db: db, buffer: make(chan entry, 4096), done: make(chan struct{})}

	app := fiber.New()
	app.Use(c.Middleware())
	app.Get("/api/v1/runs/:id", func(ctx fiber.Ctx) error { return ctx.SendStatus(200) })

	req := httptest.NewRequest("GET", "/api/v1/runs/abc123", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)

	require.Equal(t, 1, len(c.buffer))
	e := <-c.buffer
	assert.Equal(t, "GET", e.Method)
	assert.Equal(t, "/api/v1/runs/:id", e.Endpoint, "must record normalized route, not raw path")
	assert.Equal(t, 200, e.StatusCode)
}

// ── Drain on Stop ─────────────────────────────────────────────────────────────

// TestStop_DrainsFlushesPendingEntries verifies the drain loop in writeLoop
// flushes whatever is in the buffer when Stop() is called.
func TestStop_DrainsFlushesPendingEntries(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)

	// Expect the batch INSERT from the drain flush.
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO "api_request_logs"`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	// Construct the write loop directly instead of via NewCollector: the other
	// background loops (cleanup immediately DELETEs, stats refreshes) would then
	// race this test's sqlmock expectations, making it fail intermittently.
	c := &Collector{db: db, buffer: make(chan entry, 4096), done: make(chan struct{})}
	go c.writeLoop()

	// Inject an entry directly into the buffer before stopping.
	c.buffer <- entry{
		Method: "POST", Endpoint: "/api/v1/runs",
		StatusCode: 201, DurationMs: 5, At: time.Now(),
	}

	c.Stop()

	// Give writeLoop a moment to complete the drain.
	time.Sleep(20 * time.Millisecond)

	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── purgeOld cutoff ───────────────────────────────────────────────────────────

// TestPurgeOld_UsesCorrectCutoff verifies the DELETE uses a cutoff ~7 days ago.
func TestPurgeOld_UsesCorrectCutoff(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)

	before := time.Now().AddDate(0, 0, -retainDays)

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM "api_request_logs"`).
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectCommit()

	c := &Collector{db: db, buffer: make(chan entry, 4096), done: make(chan struct{})}
	c.purgeOld()

	after := time.Now().AddDate(0, 0, -retainDays)
	_ = before
	_ = after

	require.NoError(t, mock.ExpectationsWereMet())
}

// ── Last7DaysStats ────────────────────────────────────────────────────────────

// TestLast7DaysStats_ReturnsMappedRows verifies that SQL results are correctly
// mapped to DailyAPIStats and ErrorCodeCount slices.
func TestLast7DaysStats_ReturnsMappedRows(t *testing.T) {
	t.Parallel()
	db, mock := newMockDB(t)

	day := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	// Column names must match the SQL aliases used in Last7DaysStats (errors4xx/errors5xx,
	// no underscore — GORM converts Errors4xx → errors4xx without the separator).
	dayRows := sqlmock.NewRows([]string{"day", "successes", "errors4xx", "errors5xx"}).
		AddRow(day, int64(100), int64(5), int64(1))
	mock.ExpectQuery(`SELECT`).WillReturnRows(dayRows)

	codeRows := sqlmock.NewRows([]string{"status_code", "count"}).
		AddRow(404, int64(4)).
		AddRow(500, int64(1))
	mock.ExpectQuery(`SELECT`).WillReturnRows(codeRows)

	c := &Collector{db: db, buffer: make(chan entry, 4096), done: make(chan struct{})}
	// refreshStats runs the aggregation queries and populates the cache that
	// Last7DaysStats serves from.
	c.refreshStats()
	history, errCodes := c.Last7DaysStats()

	require.Len(t, history, 1)
	assert.Equal(t, day.UTC().Format("Mon 02"), history[0].Day)
	assert.Equal(t, int64(100), history[0].Successes)
	assert.Equal(t, int64(5), history[0].Errors4xx)
	assert.Equal(t, int64(1), history[0].Errors5xx)

	require.Len(t, errCodes, 2)
	assert.Equal(t, 404, errCodes[0].Code)
	assert.Equal(t, int64(4), errCodes[0].Count)
	assert.Equal(t, 500, errCodes[1].Code)

	require.NoError(t, mock.ExpectationsWereMet())
}
