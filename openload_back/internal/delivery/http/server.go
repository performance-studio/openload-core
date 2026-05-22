package http

import (
	"strings"
	"time"

	"openload-backend/internal/delivery/http/handlers"
	"openload-backend/internal/delivery/http/router"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"github.com/gofiber/fiber/v3/middleware/cache"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

func init() {
	log.MustSetContextTemplate(log.ContextConfig{Format: log.RequestIDFormat})
}

func NewServer(analytics *handlers.AnalyticsHandler, project *handlers.ProjectHandler, scheduled *handlers.ScheduledHandler, sequence *handlers.SequenceHandler, dataset *handlers.DatasetHandler) *fiber.App {
	app := fiber.New()

	// Recover from panics and return 500 instead of crashing.
	app.Use(recover.New())

	app.Use(logger.New())

	// Compress all responses (gzip preferred, brotli if client supports it).
	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
	}))

	app.Use(cors.New(cors.Config{
		AllowOrigins: []string{"*"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept"},
		AllowMethods: []string{
			fiber.MethodGet,
			fiber.MethodPost,
			fiber.MethodPut,
			fiber.MethodDelete,
			fiber.MethodOptions,
		},
		AllowCredentials: false,
	}))

	// Cache stable GET responses for a short window.
	// Skipped for: run endpoints (change during active tests), progress/cancel,
	// and any mutation method (cache middleware only processes GET/HEAD by default,
	// but the Next guard makes the intent explicit).
	app.Use(cache.New(cache.Config{
		Expiration: 15 * time.Second,
		Next: func(c fiber.Ctx) bool {
			// Only cache GET requests.
			if c.Method() != fiber.MethodGet {
				return true
			}
			path := c.Path()
			// Skip real-time / rapidly-changing run endpoints.
			if strings.HasPrefix(path, "/api/v1/runs") {
				return true
			}
			// Skip live progress and health (always fresh).
			if strings.HasSuffix(path, "/progress") || path == "/health" {
				return true
			}
			return false
		},
	}))

	router.Register(app, analytics, project, scheduled, sequence, dataset)
	return app
}
