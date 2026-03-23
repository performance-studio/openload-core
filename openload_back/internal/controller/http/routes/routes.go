package routes

import (
	analyticshandler "openload-backend/internal/controller/http/handlers/analytics"

	"github.com/gofiber/fiber/v3"
)

func Register(app *fiber.App, analytics *analyticshandler.Handler) {
	app.Get("/health", analytics.Health)

	v1 := app.Group("/api/v1")
	v1.Get("/analytics", analytics.Analytics)
	v1.Get("/runs", analytics.ListRuns)
	v1.Post("/runs", analytics.CreateRun)
	v1.Get("/runs/:run_id", analytics.GetRun)
	v1.Get("/runs/:run_id/history", analytics.GetRunHistory)
	v1.Get("/runs/:run_id/request-stats", analytics.GetRunRequestStats)
}
