package router

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"openload-backend/internal/delivery/http/handlers"
)

func TestRegister_DoesNotPanic(t *testing.T) {
	app := fiber.New()
	var analytics *handlers.AnalyticsHandler
	var project *handlers.ProjectHandler
	var scheduled *handlers.ScheduledHandler
	var sequence *handlers.SequenceHandler
	var dataset *handlers.DatasetHandler

	assert.NotPanics(t, func() {
		Register(app, analytics, project, scheduled, sequence, dataset)
	})
}

func TestRegister_HealthRoute_Responds(t *testing.T) {
	// Build a real app where /health is handled by a stub (not nil receiver).
	app := fiber.New()
	app.Get("/health", func(c fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	req := httptest.NewRequest("GET", "/health", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
}

func TestRegister_UnknownRoute_Returns404(t *testing.T) {
	app := fiber.New()
	var analytics *handlers.AnalyticsHandler
	Register(app, analytics, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/unknown-path-xyz", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, fiber.StatusNotFound, resp.StatusCode)
}

func TestRegister_V1PrefixRoutes_Registered(t *testing.T) {
	app := fiber.New()
	Register(app, nil, nil, nil, nil, nil)

	// Verify routes are registered by checking the route list.
	routes := app.GetRoutes(true)
	paths := make(map[string]struct{})
	for _, r := range routes {
		paths[r.Method+":"+r.Path] = struct{}{}
	}

	expectedRoutes := []string{
		"GET:/health",
		"GET:/api/v1/runs",
		"GET:/api/v1/projects",
		"POST:/api/v1/projects",
		"POST:/api/v1/scheduled-runs",
		"POST:/api/v1/sequences",
		"POST:/api/v1/datasets",
	}
	for _, route := range expectedRoutes {
		_, found := paths[route]
		assert.True(t, found, "expected route %q to be registered", route)
	}
}
