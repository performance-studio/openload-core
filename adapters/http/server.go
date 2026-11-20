package http

import (
	"openload-backend/adapters/http/handlers"
	"openload-backend/adapters/http/router"

	fiberzap "github.com/gofiber/contrib/v3/zap"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"go.uber.org/zap"
)

// requestLogger is the zap logger behind the request-logging middleware.
// Caller attribution is disabled: the log call site is the middleware itself,
// so every entry would otherwise report "zap@v1.0.10/zap.go:107". For a
// request the interesting fields are method, url, status and latency — the
// per-request caller carries no signal.
var requestLogger = func() *zap.Logger {
	cfg := zap.NewProductionConfig()
	cfg.DisableCaller = true
	logger, err := cfg.Build()
	if err != nil {
		panic(err)
	}
	return logger
}()

type serverOptions struct {
	middlewares   []fiber.Handler
	corsOrigins   []string
	apiToken      string
	enableSwagger bool
	enableMonitor bool
}

// ServerOption customizes the Fiber application.
type ServerOption func(*serverOptions)

func WithMiddleware(mws ...fiber.Handler) ServerOption {
	return func(options *serverOptions) {
		options.middlewares = append(options.middlewares, mws...)
	}
}

func WithCORSOrigins(origins []string) ServerOption {
	return func(options *serverOptions) {
		options.corsOrigins = origins
	}
}

func WithAPIToken(token string) ServerOption {
	return func(options *serverOptions) {
		options.apiToken = token
	}
}

func WithFeatureFlags(swagger, monitor bool) ServerOption {
	return func(options *serverOptions) {
		options.enableSwagger = swagger
		options.enableMonitor = monitor
	}
}

// WithUptime was removed: uptime needs a Redis backing store the rest of the
// stack does not have. Re-add it together with gofiber/storage/redis/v3 when
// a Redis instance becomes part of the deployment.

// NewServer builds and returns the Fiber application.
// Options are applied (in order) after the built-in middleware stack and
// before the route registry, so they see all requests with their final
// status codes already set.
func NewServer(analytics *handlers.AnalyticsHandler, project *handlers.ProjectHandler, scheduled *handlers.ScheduledHandler, sequence *handlers.SequenceHandler, dataset *handlers.DatasetHandler, appInfo *handlers.AppInfoHandler, opts ...ServerOption) *fiber.App {
	options := serverOptions{corsOrigins: []string{"http://localhost:8180"}}
	for _, opt := range opts {
		opt(&options)
	}
	app := fiber.New()

	// Recover from panics and return 500 instead of crashing.
	app.Use(recover.New())

	// Structured request logs via zap.
	app.Use(fiberzap.New(fiberzap.Config{Logger: requestLogger}))

	// Compress all responses (gzip preferred, brotli if client supports it).
	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
	}))

	app.Use(cors.New(cors.Config{
		AllowOrigins: options.corsOrigins,
		AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization"},
		AllowMethods: []string{
			fiber.MethodGet,
			fiber.MethodPost,
			fiber.MethodPut,
			fiber.MethodDelete,
			fiber.MethodOptions,
		},
		AllowCredentials: false,
	}))

	for _, middleware := range options.middlewares {
		app.Use(middleware)
	}
	app.Use(RequireBearerToken(options.apiToken))

	router.Register(app, analytics, project, scheduled, sequence, dataset, appInfo, router.FeatureFlags{
		EnableSwagger: options.enableSwagger,
		EnableMonitor: options.enableMonitor,
	})
	return app
}
