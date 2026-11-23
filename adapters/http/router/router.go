package router

import (
	"openload-backend/adapters/http/handlers"
	"openload-backend/adapters/http/openapi"

	"github.com/gofiber/contrib/v3/monitor"
	"github.com/gofiber/fiber/v3"
)

type FeatureFlags struct {
	EnableSwagger bool
	EnableMonitor bool
}

func Register(app *fiber.App, analytics *handlers.AnalyticsHandler, project *handlers.ProjectHandler, scheduled *handlers.ScheduledHandler, sequence *handlers.SequenceHandler, dataset *handlers.DatasetHandler, appInfo *handlers.AppInfoHandler, featureOptions ...FeatureFlags) {
	var features FeatureFlags
	if len(featureOptions) > 0 {
		features = featureOptions[0]
	}
	if features.EnableSwagger {
		openapi.Register(app)
	}
	app.Get("/health", analytics.Health)
	// Live metrics dashboard (status-monitor style): process and request
	// stats. Opt-in like Swagger — it exposes request paths and process
	// internals on the public port, so it must not be on by default.
	if features.EnableMonitor {
		app.Get("/monitor", monitor.New(monitor.Config{Title: "OpenLoad Monitor"}))
	}
	app.Get("/api/v1/app-info", appInfo.GetAppInfo)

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
	v1.Get("/runs/:run_id/shards", analytics.GetRunShards)
	v1.Get("/runs/:run_id/error-events", analytics.GetRunErrorEvents)
	v1.Delete("/runs/:run_id", analytics.DeleteRun)
	v1.Post("/runs/:run_id/archive", analytics.ArchiveRun)
	v1.Post("/runs/:run_id/restore", analytics.RestoreRun)

	v1.Post("/projects/:project_iid/services/:service_iid/runs/archive", analytics.ArchiveServiceRuns)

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

	v1.Post("/datasets", dataset.CreateDataset)
	v1.Get("/datasets", dataset.ListDatasets)
	v1.Get("/datasets/:dataset_id", dataset.GetDataset)
	v1.Put("/datasets/:dataset_id", dataset.UpdateDataset)
	v1.Delete("/datasets/:dataset_id", dataset.DeleteDataset)
	v1.Post("/datasets/:dataset_id/execute", dataset.ExecuteDataset)
	v1.Post("/datasets/:dataset_id/preview", dataset.PreviewDataset)
	v1.Post("/datasets/:dataset_id/regenerate", dataset.RegenerateDataset)
	v1.Get("/datasets/:dataset_id/rows", dataset.GetRows)
	v1.Post("/datasets/:dataset_id/clone", dataset.CloneDataset)
}
