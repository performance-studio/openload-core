package handlers

import (
	"errors"
	"net/http"

	"github.com/gofiber/fiber/v3"
	appanalytics "openload-backend/app/analytics"
	domanalytics "openload-backend/core/analytics"
	domdataset "openload-backend/core/dataset"
	domproj "openload-backend/core/project"
)

func WriteError(c fiber.Ctx, err error) error {
	var runValErr appanalytics.RunValidationError
	if errors.As(err, &runValErr) {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": runValErr.Error()})
	}

	var projValidationErr domproj.ValidationError
	if errors.As(err, &projValidationErr) {
		return c.Status(http.StatusBadRequest).JSON(
			fiber.Map{"detail": projValidationErr.Detail},
		)
	}

	if errors.Is(err, domproj.ErrNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Project not found"})
	}

	if errors.Is(err, domproj.ErrServiceNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Service not found"})
	}

	if errors.Is(err, domanalytics.ErrRunNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Run not found"})
	}

	if errors.Is(err, domdataset.ErrDatasetNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Dataset not found"})
	}

	if errors.Is(err, domdataset.ErrInvalidName) ||
		errors.Is(err, domdataset.ErrInvalidRoutes) ||
		errors.Is(err, domdataset.ErrInvalidExtractors) ||
		errors.Is(err, domdataset.ErrInvalidTargetURL) ||
		errors.Is(err, domdataset.ErrInvalidRegex) ||
		errors.Is(err, domdataset.ErrRepeatCountOutOfRange) ||
		errors.Is(err, domdataset.ErrInvalidBatchArrayPath) {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": err.Error()})
	}

	if errors.Is(err, domdataset.ErrCorruptData) {
		return c.Status(http.StatusUnprocessableEntity).JSON(fiber.Map{"detail": err.Error()})
	}

	if errors.Is(err, domdataset.ErrDatasetNotReady) {
		return c.Status(http.StatusConflict).JSON(fiber.Map{"detail": err.Error()})
	}

	if errors.Is(err, domanalytics.ErrRunNotRunning) ||
		errors.Is(err, domanalytics.ErrRunCancellationFailed) {
		return c.Status(http.StatusBadRequest).JSON(fiber.Map{"detail": err.Error()})
	}

	if errors.Is(err, domanalytics.ErrArchiverNotConfigured) {
		return c.Status(http.StatusServiceUnavailable).JSON(fiber.Map{"detail": err.Error()})
	}

	if errors.Is(err, domanalytics.ErrRunAlreadyArchived) ||
		errors.Is(err, domanalytics.ErrRunNotArchived) ||
		errors.Is(err, domanalytics.ErrRunNotTerminal) {
		return c.Status(http.StatusConflict).JSON(fiber.Map{"detail": err.Error()})
	}

	return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
}
