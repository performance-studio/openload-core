package openapi

import (
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
)

func TestRegister_DoesNotPanic(t *testing.T) {
	app := fiber.New()
	assert.NotPanics(t, func() {
		Register(app)
	})
}
