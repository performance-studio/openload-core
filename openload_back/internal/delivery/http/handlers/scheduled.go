package handlers

import (
	"errors"
	"net/http"
	"strconv"

	appanalytics "openload-backend/internal/application/analytics"
	appscheduled "openload-backend/internal/application/scheduled"

	"github.com/gofiber/fiber/v3"
)

// ScheduledHandler handles scheduled run endpoints.
type ScheduledHandler struct {
	uc          *appscheduled.UseCase
	analyticsUC *appanalytics.Usecase
}

// NewScheduledHandler creates a new scheduled handler.
func NewScheduledHandler(uc *appscheduled.UseCase, analyticsUC *appanalytics.Usecase) *ScheduledHandler {
	return &ScheduledHandler{
		uc:          uc,
		analyticsUC: analyticsUC,
	}
}

// CreateScheduledRun creates a new scheduled run.
func (h *ScheduledHandler) CreateScheduledRun(c fiber.Ctx) error {
	var req appscheduled.CreateScheduledRunRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "invalid request body"})
	}

	resp, err := h.uc.CreateScheduledRun(c.Context(), &req)
	if err != nil {
		if errors.Is(err, appscheduled.ErrValidation) {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": err.Error()})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.Status(http.StatusCreated).JSON(resp)
}

// GetScheduledRun retrieves a scheduled run.
func (h *ScheduledHandler) GetScheduledRun(c fiber.Ctx) error {
	scheduledRunID := c.Params("scheduled_run_id")
	if scheduledRunID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "scheduled_run_id is required"})
	}

	resp, err := h.uc.GetScheduledRun(c.Context(), scheduledRunID)
	if err != nil {
		if errors.Is(err, appscheduled.ErrNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": err.Error()})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(resp)
}

// ListScheduledRuns lists scheduled runs.
func (h *ScheduledHandler) ListScheduledRuns(c fiber.Ctx) error {
	limit := 50
	offset := 0

	if l := c.Query("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 {
			limit = val
		}
	}
	if o := c.Query("offset"); o != "" {
		if val, err := strconv.Atoi(o); err == nil && val >= 0 {
			offset = val
		}
	}

	req := &appscheduled.ListScheduledRunsRequest{
		ProjectIID: c.Query("project_iid"),
		ServiceIID: c.Query("service_iid"),
		Limit:      limit,
		Offset:     offset,
	}

	if isActive := c.Query("is_active"); isActive != "" {
		if isActive == "true" {
			trueVal := true
			req.IsActive = &trueVal
		} else if isActive == "false" {
			falseVal := false
			req.IsActive = &falseVal
		}
	}

	resp, err := h.uc.ListScheduledRuns(c.Context(), req)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(resp)
}

// DeleteScheduledRun deletes a scheduled run.
func (h *ScheduledHandler) DeleteScheduledRun(c fiber.Ctx) error {
	scheduledRunID := c.Params("scheduled_run_id")
	if scheduledRunID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "scheduled_run_id is required"})
	}

	if err := h.uc.DeleteScheduledRunByID(c.Context(), scheduledRunID); err != nil {
		if errors.Is(err, appscheduled.ErrNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": err.Error()})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(fiber.Map{"message": "scheduled run deleted"})
}

// ToggleScheduledRun toggles a scheduled run's active status.
func (h *ScheduledHandler) ToggleScheduledRun(c fiber.Ctx) error {
	scheduledRunID := c.Params("scheduled_run_id")
	if scheduledRunID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "scheduled_run_id is required"})
	}

	var req appscheduled.ToggleScheduledRunRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "invalid request body"})
	}

	updated, err := h.uc.ToggleScheduledRunByID(c.Context(), scheduledRunID, req.IsActive)
	if err != nil {
		if errors.Is(err, appscheduled.ErrNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": err.Error()})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(updated)
}

// UpdateScheduledRun updates an existing scheduled run.
func (h *ScheduledHandler) UpdateScheduledRun(c fiber.Ctx) error {
	scheduledRunID := c.Params("scheduled_run_id")
	if scheduledRunID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "scheduled_run_id is required"})
	}

	var req appscheduled.UpdateScheduledRunRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "invalid request body"})
	}

	resp, err := h.uc.UpdateScheduledRun(c.Context(), scheduledRunID, &req)
	if err != nil {
		if errors.Is(err, appscheduled.ErrNotFound) {
			return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": err.Error()})
		}
		if errors.Is(err, appscheduled.ErrValidation) {
			return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": err.Error()})
		}
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(resp)
}

// GetScheduledRunExecutions retrieves a paginated execution history for a scheduled run.
func (h *ScheduledHandler) GetScheduledRunExecutions(c fiber.Ctx) error {
	scheduledRunID := c.Params("scheduled_run_id")
	if scheduledRunID == "" {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": "scheduled_run_id is required"})
	}

	page := 1
	pageSize := 10
	if p, err := strconv.Atoi(c.Query("page", "1")); err == nil && p > 0 {
		page = p
	}
	if ps, err := strconv.Atoi(c.Query("page_size", "10")); err == nil && ps > 0 {
		pageSize = ps
	}

	result, err := h.analyticsUC.GetScheduledRunExecutions(scheduledRunID, page, pageSize)
	if err != nil {
		return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(result)
}
