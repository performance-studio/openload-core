package handlers

import (
	appanalytics "openload-backend/internal/application/analytics"
	"github.com/gofiber/fiber/v3"
)

type AnalyticsHandler struct {
	usecase *appanalytics.Usecase
}

func NewAnalyticsHandler(usecase *appanalytics.Usecase) *AnalyticsHandler {
	return &AnalyticsHandler{usecase: usecase}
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

	run, err := h.usecase.CreateRunDraft(request)
	if err != nil {
		return WriteError(c, err)
	}

	runCopy := *run
	h.usecase.StartRunExecution(&runCopy, request)

	return c.Status(fiber.StatusCreated).JSON(run)
}
