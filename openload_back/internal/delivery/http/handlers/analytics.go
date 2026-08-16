package handlers

import (
	"errors"
	"strconv"

	appanalytics "openload-backend/internal/application/analytics"
	appproj "openload-backend/internal/application/project"
	domanalytics "openload-backend/internal/domain/analytics"
	domfleet "openload-backend/internal/domain/fleet"
	infraexec "openload-backend/internal/infrastructure/execution"

	"github.com/gofiber/fiber/v3"
)

type AnalyticsHandler struct {
	usecase        *appanalytics.Usecase
	projectUsecase *appproj.Usecase
	contextManager *infraexec.RunContextManager
}

func NewAnalyticsHandler(usecase *appanalytics.Usecase, projectUsecase *appproj.Usecase, contextManager *infraexec.RunContextManager) *AnalyticsHandler {
	return &AnalyticsHandler{usecase: usecase, projectUsecase: projectUsecase, contextManager: contextManager}
}

func (h *AnalyticsHandler) Health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "healthy"})
}

func (h *AnalyticsHandler) Analytics(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"message": "Analytics endpoint"})
}

func (h *AnalyticsHandler) ListRuns(c fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	pageSize, _ := strconv.Atoi(c.Query("page_size", "20"))

	filter := domanalytics.RunFilter{
		Search:     c.Query("search"),
		Status:     c.Query("status"),
		ProjectIID: c.Query("project_iid"),
		ServiceIID: c.Query("service_iid"),
		RunType:    c.Query("run_type"),
		Kind:       c.Query("kind"),
		SortBy:     c.Query("sort_by", "created_at"),
		SortOrder:  c.Query("sort_order", "desc"),
		Page:       page,
		PageSize:   pageSize,
	}

	result, err := h.usecase.ListRunsPaginated(filter)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(fiber.Map{
		"runs":      result.Runs,
		"total":     result.Total,
		"page":      result.Page,
		"page_size": result.PageSize,
	})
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
	runID := c.Params("run_id")
	scenarioRole := c.Query("scenario_role", "")
	stats, err := h.usecase.GetRunRequestStats(runID, scenarioRole)
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(stats)
}

// GetRunShards returns the per-shard breakdown of a distributed run.
//
// A single-process run has no shards, which is not an error condition — it
// answers with an empty list and distributed:false so the UI can simply not
// draw the panel.
func (h *AnalyticsHandler) GetRunShards(c fiber.Ctx) error {
	runID := c.Params("run_id")

	shards, err := h.usecase.GetRunShards(runID)
	if err != nil {
		if errors.Is(err, domfleet.ErrRunNotDistributed) {
			return c.JSON(fiber.Map{"distributed": false, "shards": []any{}})
		}
		return WriteError(c, err)
	}

	return c.JSON(fiber.Map{"distributed": true, "shards": shards})
}

func (h *AnalyticsHandler) GetRunErrorEvents(c fiber.Ctx) error {
	offset := 0
	limit := 100
	if o := c.Query("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}

	result, err := h.usecase.GetRunErrorEventsPaginated(c.Params("run_id"), offset, limit)
	if err != nil {
		return WriteError(c, err)
	}
	return c.JSON(result)
}

func (h *AnalyticsHandler) DeleteRun(c fiber.Ctx) error {
	if err := h.usecase.DeleteRun(c.Params("run_id")); err != nil {
		return WriteError(c, err)
	}
	return c.JSON(fiber.Map{"ok": true})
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

func (h *AnalyticsHandler) BatchGetRuns(c fiber.Ctx) error {
	var req struct {
		RunIDs []string `json:"run_ids"`
	}
	if err := c.Bind().Body(&req); err != nil || len(req.RunIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "run_ids required"})
	}
	result := h.usecase.GetRunsBatch(req.RunIDs)
	return c.JSON(result)
}

func (h *AnalyticsHandler) ExpandRunRanges(c fiber.Ctx) error {
	var req struct {
		Ranges string `json:"ranges"`
	}
	if err := c.Bind().Body(&req); err != nil || req.Ranges == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "ranges required"})
	}
	runIDs := h.usecase.ExpandRunRanges(req.Ranges)
	return c.JSON(fiber.Map{"run_ids": runIDs})
}

func (h *AnalyticsHandler) CancelRun(c fiber.Ctx) error {
	runID := c.Params("run_id")

	// Get the run to check its status
	run, err := h.usecase.GetRun(runID)
	if err != nil {
		return WriteError(c, err)
	}

	// Only allow cancelling running tests
	if run.Status != domanalytics.RunStatusRunning {
		return c.Status(fiber.StatusBadRequest).JSON(
			fiber.Map{"detail": "run is not in running state"},
		)
	}

	// Stop the fleet first. The master's own context is cancelled below, but
	// the workers hold their own contexts and would otherwise keep generating
	// against a run nobody is recording.
	h.usecase.CancelOnFleet(runID)

	// Cancel the run execution
	if !h.contextManager.Cancel(runID) {
		return c.Status(fiber.StatusBadRequest).JSON(
			fiber.Map{"detail": "failed to cancel run"},
		)
	}

	return c.Status(fiber.StatusOK).JSON(
		fiber.Map{"message": "run cancellation requested"},
	)
}

func (h *AnalyticsHandler) GetRunProgress(c fiber.Ctx) error {
	runID := c.Params("run_id")

	progress, err := h.usecase.GetRunProgress(runID)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(progress)
}

func (h *AnalyticsHandler) ArchiveRun(c fiber.Ctx) error {
	if err := h.usecase.ArchiveRun(c.Context(), c.Params("run_id")); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "run archived"})
}

func (h *AnalyticsHandler) ArchiveServiceRuns(c fiber.Ctx) error {
	archived, failed, err := h.usecase.ArchiveServiceRuns(
		c.Context(),
		c.Params("project_iid"),
		c.Params("service_iid"),
	)
	if err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"archived": archived,
		"failed":   failed,
	})
}

func (h *AnalyticsHandler) RestoreRun(c fiber.Ctx) error {
	if err := h.usecase.RestoreRun(c.Context(), c.Params("run_id")); err != nil {
		return WriteError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "run restored"})
}
