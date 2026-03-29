package server

import (
	analyticshandler "openload-backend/internal/controller/http/handlers/analytics"
	projecthandler "openload-backend/internal/controller/http/handlers/project"
	"openload-backend/internal/controller/http/routes"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/logger"
)

func New(analytics *analyticshandler.Handler, project *projecthandler.Handler) *fiber.App {
	app := fiber.New()

	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: []string{"*"},
		AllowHeaders: []string{"Origin", "Content-Type", "Accept"},
		AllowMethods: []string{
			fiber.MethodGet,
			fiber.MethodPost,
			fiber.MethodPut,
			fiber.MethodOptions,
		},
		AllowCredentials: false,
	}))

	routes.Register(app, analytics, project)
	return app
}
