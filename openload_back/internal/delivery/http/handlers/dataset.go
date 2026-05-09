package handlers

import (
	"github.com/gofiber/fiber/v3"

	appds "openload-backend/internal/application/dataset"
	domdataset "openload-backend/internal/domain/dataset"
)

type DatasetHandler struct {
	usecase *appds.UseCase
}

func NewDatasetHandler(usecase *appds.UseCase) *DatasetHandler {
	return &DatasetHandler{usecase: usecase}
}

func (h *DatasetHandler) CreateDataset(c fiber.Ctx) error {
	var req appds.CreateDatasetRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request"})
	}

	resp, err := h.usecase.CreateDataset(c.Context(), &req)
	if err != nil {
		return WriteError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(resp)
}

func (h *DatasetHandler) ListDatasets(c fiber.Ctx) error {
	var req appds.ListDatasetsRequest
	if err := c.Bind().Query(&req); err != nil {
		req.Limit = 50
		req.Offset = 0
	}
	if req.Limit <= 0 {
		req.Limit = 50
	}
	if req.Limit > 1000 {
		req.Limit = 1000
	}
	if req.Offset < 0 {
		req.Offset = 0
	}
	validStatuses := map[string]bool{
		domdataset.StatusDraft:     true,
		domdataset.StatusRunning:   true,
		domdataset.StatusCompleted: true,
		domdataset.StatusFailed:    true,
	}
	if req.Status != "" && !validStatuses[req.Status] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "status must be one of: draft, running, completed, failed"})
	}

	resp, err := h.usecase.ListDatasets(c.Context(), &req)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}

func (h *DatasetHandler) GetDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	resp, err := h.usecase.GetDataset(c.Context(), datasetID)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}

func (h *DatasetHandler) UpdateDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	var req appds.UpdateDatasetRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request"})
	}

	resp, err := h.usecase.UpdateDataset(c.Context(), datasetID, &req)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}

func (h *DatasetHandler) DeleteDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	if err := h.usecase.DeleteDataset(c.Context(), datasetID); err != nil {
		return WriteError(c, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func (h *DatasetHandler) ExecuteDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	resp, err := h.usecase.ExecuteDataset(c.Context(), datasetID)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}

func (h *DatasetHandler) PreviewDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	resp, err := h.usecase.PreviewDataset(c.Context(), datasetID)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}

func (h *DatasetHandler) RegenerateDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	resp, err := h.usecase.RegenerateDataset(c.Context(), datasetID)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}

func (h *DatasetHandler) CloneDataset(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	resp, err := h.usecase.CloneDataset(c.Context(), datasetID)
	if err != nil {
		return WriteError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(resp)
}

func (h *DatasetHandler) GetRows(c fiber.Ctx) error {
	datasetID := c.Params("dataset_id")
	if datasetID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "dataset_id required"})
	}

	var req appds.RowsRequest
	if err := c.Bind().Query(&req); err != nil {
		req.Page = 1
		req.PageSize = 100
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 100
	}
	if req.PageSize > 1000 {
		req.PageSize = 1000
	}

	resp, err := h.usecase.GetRows(c.Context(), datasetID, &req)
	if err != nil {
		return WriteError(c, err)
	}

	return c.JSON(resp)
}
