package openapi

import (
	"embed"
	"fmt"

	"github.com/gofiber/contrib/v3/swaggerui"
	"github.com/gofiber/fiber/v3"
)

//go:embed spec/openapi.yaml
var assets embed.FS

func Register(app *fiber.App) {
	spec, err := assets.ReadFile("spec/openapi.yaml")
	if err != nil {
		panic(fmt.Errorf("openapi: failed to load embedded spec: %w", err))
	}

	app.Use(swaggerui.New(swaggerui.Config{
		BasePath:    "/",
		Path:        "swagger",
		FilePath:    "openapi.yaml",
		FileContent: spec,
		Title:       "OpenLoad Backend API",
	}))
}
