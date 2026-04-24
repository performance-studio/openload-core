package router

import (
	"openload-backend/internal/delivery/http/handlers"
	"github.com/gofiber/fiber/v3"
)

func Register(app *fiber.App, analytics *handlers.AnalyticsHandler, project *handlers.ProjectHandler, scheduled *handlers.ScheduledHandler, sequence *handlers.SequenceHandler) {
	app.Get("/health", analytics.Health)

	v1 := app.Group("/api/v1")
	v1.Get("/analytics", analytics.Analytics)
	v1.Get("/runs", analytics.ListRuns)
	v1.Post("/runs/batch", analytics.BatchGetRuns)
	v1.Post("/runs/expand-ranges", analytics.ExpandRunRanges)
	v1.Post("/runs", analytics.CreateRun)
	v1.Get("/runs/:run_id", analytics.GetRun)
	v1.Get("/runs/:run_id/progress", analytics.GetRunProgress)
	v1.Post("/runs/:run_id/cancel", analytics.CancelRun)
	v1.Get("/runs/:run_id/history", analytics.GetRunHistory)
	v1.Get("/runs/:run_id/request-stats", analytics.GetRunRequestStats)
	v1.Get("/runs/:run_id/error-events", analytics.GetRunErrorEvents)
	v1.Delete("/runs/:run_id", analytics.DeleteRun)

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

	v1.Post("/scheduled-runs", scheduled.CreateScheduledRun)
	v1.Get("/scheduled-runs", scheduled.ListScheduledRuns)
	v1.Get("/scheduled-runs/:scheduled_run_id", scheduled.GetScheduledRun)
	v1.Get("/scheduled-runs/:scheduled_run_id/executions", scheduled.GetScheduledRunExecutions)
	v1.Put("/scheduled-runs/:scheduled_run_id", scheduled.UpdateScheduledRun)
	v1.Delete("/scheduled-runs/:scheduled_run_id", scheduled.DeleteScheduledRun)
	v1.Put("/scheduled-runs/:scheduled_run_id/toggle", scheduled.ToggleScheduledRun)

	v1.Post("/sequences", sequence.CreateSequence)
	v1.Get("/sequences", sequence.ListSequences)
	v1.Get("/sequences/:sequence_id", sequence.GetSequence)
	v1.Put("/sequences/:sequence_id", sequence.UpdateSequence)
	v1.Delete("/sequences/:sequence_id", sequence.DeleteSequence)
	v1.Post("/sequences/:sequence_id/run", sequence.RunSequence)
}
