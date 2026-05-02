package http

import (
	"openload-backend/internal/delivery/http/handlers"
	"openload-backend/internal/delivery/http/router"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
)

func NewServer(analytics *handlers.AnalyticsHandler, project *handlers.ProjectHandler, scheduled *handlers.ScheduledHandler, sequence *handlers.SequenceHandler, dataset *handlers.DatasetHandler) *fiber.App {
	app := fiber.New()

	app.Use(logger.New())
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

	router.Register(app, analytics, project, scheduled, sequence, dataset)
	return app
}
