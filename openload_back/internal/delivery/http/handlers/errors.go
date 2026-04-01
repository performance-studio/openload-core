package handlers

import (
	"errors"
	"net/http"

	domanalytics "openload-backend/internal/domain/analytics"
	domproj "openload-backend/internal/domain/project"
	"github.com/gofiber/fiber/v3"
)

func WriteError(c fiber.Ctx, err error) error {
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

	return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
}
