package handlers

import (
	appanalytics "openload-backend/internal/application/analytics"
	appproj "openload-backend/internal/application/project"
	"github.com/gofiber/fiber/v3"
)

type AnalyticsHandler struct {
	usecase        *appanalytics.Usecase
	projectUsecase *appproj.Usecase
}

func NewAnalyticsHandler(usecase *appanalytics.Usecase, projectUsecase *appproj.Usecase) *AnalyticsHandler {
	return &AnalyticsHandler{usecase: usecase, projectUsecase: projectUsecase}
}

func (h *AnalyticsHandler) Health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "healthy"})
}

func (h *AnalyticsHandler) Analytics(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Analytics endpoint"})
}

func (h *AnalyticsHandler) ListRuns(c fiber.Ctx) error {
	runs, err := h.usecase.ListRuns()
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(runs)
}

func (h *AnalyticsHandler) GetRun(c fiber.Ctx) error {
	run, err := h.usecase.GetRun(c.Params("run_id"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(run)
}

func (h *AnalyticsHandler) GetRunHistory(c fiber.Ctx) error {
	history, err := h.usecase.GetRunHistory(c.Params("run_id"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(history)
}

func (h *AnalyticsHandler) GetRunRequestStats(c fiber.Ctx) error {
	stats, err := h.usecase.GetRunRequestStats(c.Params("run_id"))
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(stats)
}

func (h *AnalyticsHandler) CreateRun(c fiber.Ctx) error {
	var request appanalytics.CreateRunRequest
	if err := c.Bind().Body(&request); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(
			fiber.Map{"detail": "invalid request body"},
		)
	}

	// Resolve project and service IDs from IIDs
	if request.ProjectIID != "" {
		project, err := h.projectUsecase.GetProject(request.ProjectIID)
		if err != nil {
			return WriteError(c, err)
		}
		request.ProjectID = &project.ID

		if request.ServiceIID != "" {
			service, err := h.projectUsecase.GetService(request.ProjectIID, request.ServiceIID)
			if err != nil {
				return WriteError(c, err)
			}
			request.ServiceID = &service.ID
		}
	}

	run, err := h.usecase.CreateRunDraft(request, nil)
	if err != nil {
		return WriteError(c, err)
	}

	runCopy := *run
	h.usecase.StartRunExecution(&runCopy, request)

	return c.Status(fiber.StatusCreated).JSON(run)
}
