package analytics

import (
	"openload-backend/internal/controller/http/helpers"
	"openload-backend/internal/entity"
	"openload-backend/internal/usecase"

	"github.com/gofiber/fiber/v3"
)

type Handler struct {
	analytics *usecase.AnalyticsUsecase
}

func New(analyticsUsecase *usecase.AnalyticsUsecase) *Handler {
	return &Handler{analytics: analyticsUsecase}
}

func (h *Handler) Health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "healthy"})
}

func (h *Handler) Analytics(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Analytics endpoint"})
}

func (h *Handler) ListRuns(c fiber.Ctx) error {
	runs, err := h.analytics.ListRuns()
	if err != nil {
		return helpers.WriteError(c, err)
	}

	return c.JSON(runs)
}

func (h *Handler) GetRun(c fiber.Ctx) error {
	run, err := h.analytics.GetRun(c.Params("run_id"))
	if err != nil {
		return helpers.WriteError(c, err)
	}

	return c.JSON(run)
}

func (h *Handler) GetRunHistory(c fiber.Ctx) error {
	history, err := h.analytics.GetRunHistory(c.Params("run_id"))
	if err != nil {
		return helpers.WriteError(c, err)
	}

	return c.JSON(history)
}

func (h *Handler) GetRunRequestStats(c fiber.Ctx) error {
	stats, err := h.analytics.GetRunRequestStats(c.Params("run_id"))
	if err != nil {
		return helpers.WriteError(c, err)
	}

	return c.JSON(stats)
}

func (h *Handler) CreateRun(c fiber.Ctx) error {
	var request entity.CreateRunRequest
	if err := c.Bind().Body(&request); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(
			fiber.Map{"detail": "invalid request body"},
		)
	}

	run, err := h.analytics.CreateRunDraft(request)
	if err != nil {
		return helpers.WriteError(c, err)
	}

	runCopy := *run
	h.analytics.StartRunExecution(&runCopy, request)

	return c.Status(fiber.StatusCreated).JSON(run)
}
