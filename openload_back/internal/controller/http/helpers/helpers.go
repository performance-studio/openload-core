package helpers

import (
	"errors"
	"net/http"

	"openload-backend/internal/entity"

	"github.com/gofiber/fiber/v3"
)

func WriteError(c fiber.Ctx, err error) error {
	var validationErr entity.ValidationError
	if errors.As(err, &validationErr) {
		return c.Status(http.StatusBadRequest).JSON(
			fiber.Map{"detail": validationErr.Detail},
		)
	}

	if errors.Is(err, entity.ErrRunNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Run not found"})
	}

	if errors.Is(err, entity.ErrProjectNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Project not found"})
	}

	if errors.Is(err, entity.ErrServiceNotFound) {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"detail": "Service not found"})
	}

	return c.Status(http.StatusInternalServerError).JSON(fiber.Map{"detail": err.Error()})
}
