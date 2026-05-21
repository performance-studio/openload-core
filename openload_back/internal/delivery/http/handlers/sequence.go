package handlers

import (
	"log/slog"

	appseq "openload-backend/internal/application/sequence"
	domanalytics "openload-backend/internal/domain/analytics"
	"github.com/gofiber/fiber/v3"
)

// SequenceHandler handles HTTP requests for sequences.
type SequenceHandler struct {
	usecase *appseq.UseCase
}

// NewSequenceHandler creates a new SequenceHandler.
func NewSequenceHandler(usecase *appseq.UseCase) *SequenceHandler {
	return &SequenceHandler{usecase: usecase}
}

// CreateSequence handles POST /sequences
func (h *SequenceHandler) CreateSequence(c fiber.Ctx) error {
	var req appseq.CreateSequenceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "invalid request body"})
	}

	resp, err := h.usecase.CreateSequence(c.Context(), &req)
	if err != nil {
		slog.Error("create sequence", "error", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.Status(fiber.StatusCreated).JSON(resp)
}

// ListSequences handles GET /sequences
func (h *SequenceHandler) ListSequences(c fiber.Ctx) error {
	var req appseq.ListSequencesRequest
	if err := c.Bind().Query(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "invalid query parameters"})
	}

	// Set defaults
	if req.Limit == 0 {
		req.Limit = 50
	}

	resps, err := h.usecase.ListSequences(c.Context(), &req)
	if err != nil {
		slog.Error("list sequences", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"detail": "failed to list sequences"})
	}

	return c.JSON(resps)
}

// GetSequence handles GET /sequences/:sequence_id
func (h *SequenceHandler) GetSequence(c fiber.Ctx) error {
	sequenceID := c.Params("sequence_id")
	if sequenceID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "sequence_id is required"})
	}

	resp, err := h.usecase.GetSequence(c.Context(), sequenceID)
	if err != nil {
		slog.Error("get sequence", "error", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"detail": "sequence not found"})
	}

	return c.JSON(resp)
}

// UpdateSequence handles PUT /sequences/:sequence_id
func (h *SequenceHandler) UpdateSequence(c fiber.Ctx) error {
	sequenceID := c.Params("sequence_id")
	if sequenceID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "sequence_id is required"})
	}

	var req appseq.UpdateSequenceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "invalid request body"})
	}

	resp, err := h.usecase.UpdateSequence(c.Context(), sequenceID, &req)
	if err != nil {
		slog.Error("update sequence", "error", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.JSON(resp)
}

// DeleteSequence handles DELETE /sequences/:sequence_id
func (h *SequenceHandler) DeleteSequence(c fiber.Ctx) error {
	sequenceID := c.Params("sequence_id")
	if sequenceID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "sequence_id is required"})
	}

	if err := h.usecase.DeleteSequence(c.Context(), sequenceID); err != nil {
		slog.Error("delete sequence", "error", err)
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"detail": "sequence not found"})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// RunSequence handles POST /sequences/:sequence_id/run
func (h *SequenceHandler) RunSequence(c fiber.Ctx) error {
	sequenceID := c.Params("sequence_id")
	if sequenceID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "sequence_id is required"})
	}

	var req struct {
		Name           string `json:"name"`
		LoadProfile    string `json:"load_profile"`
		LoadMode       string `json:"load_mode"`
		LoadValue      int    `json:"load_value"`
		RampUpSeconds  int    `json:"ramp_up_seconds"`
		DurationSeconds int   `json:"duration_seconds"`
		ProjectIID     string `json:"project_iid,omitempty"`
		ServiceIID     string `json:"service_iid,omitempty"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"detail": "invalid request body"})
	}

	// For MVP: just return success placeholder
	// Full implementation would call AnalyticsUseCase to create and execute a run
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"run_id": "run_" + sequenceID,
		"status": domanalytics.RunStatusQueued,
	})
}
