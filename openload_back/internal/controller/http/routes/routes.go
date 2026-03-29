package routes

import (
	analyticshandler "openload-backend/internal/controller/http/handlers/analytics"
	projecthandler "openload-backend/internal/controller/http/handlers/project"

	"github.com/gofiber/fiber/v3"
)

func Register(app *fiber.App, analytics *analyticshandler.Handler, project *projecthandler.Handler) {
	app.Get("/health", analytics.Health)

	v1 := app.Group("/api/v1")
	v1.Get("/analytics", analytics.Analytics)
	v1.Get("/runs", analytics.ListRuns)
	v1.Post("/runs", analytics.CreateRun)
	v1.Get("/runs/:run_id", analytics.GetRun)
	v1.Get("/runs/:run_id/history", analytics.GetRunHistory)
	v1.Get("/runs/:run_id/request-stats", analytics.GetRunRequestStats)

	v1.Get("/projects", project.ListProjects)
	v1.Post("/projects", project.CreateProject)
	v1.Get("/projects/:project_iid", project.GetProject)
	v1.Put("/projects/:project_iid", project.UpdateProject)
	v1.Delete("/projects/:project_iid", project.DeleteProject)
	v1.Get("/projects/:project_iid/services", project.ListServices)
	v1.Post("/projects/:project_iid/services", project.CreateService)
	v1.Get("/projects/:project_iid/services/:service_iid", project.GetService)
	v1.Put("/projects/:project_iid/services/:service_iid", project.UpdateService)
	v1.Delete("/projects/:project_iid/services/:service_iid", project.DeleteService)
}
