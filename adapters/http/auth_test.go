package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequireBearerToken(t *testing.T) {
	app := fiber.New()
	app.Use(RequireBearerToken("secret"))
	app.Get("/api/v1/projects", func(c fiber.Ctx) error { return c.SendString("ok") })
	app.Options("/api/v1/projects", func(c fiber.Ctx) error { return c.SendString("ok") })
	app.Get("/health", func(c fiber.Ctx) error { return c.SendString("ok") })

	tests := []struct {
		name       string
		method     string
		path       string
		auth       string
		wantStatus int
	}{
		{name: "missing", method: http.MethodGet, path: "/api/v1/projects", wantStatus: 401},
		{name: "wrong", method: http.MethodGet, path: "/api/v1/projects", auth: "Bearer wrong", wantStatus: 401},
		{name: "valid", method: http.MethodGet, path: "/api/v1/projects", auth: "Bearer secret", wantStatus: 200},
		{name: "case insensitive scheme", method: http.MethodGet, path: "/api/v1/projects", auth: "bearer secret", wantStatus: 200},
		{name: "health remains public", method: http.MethodGet, path: "/health", wantStatus: 200},
		{name: "preflight remains public", method: http.MethodOptions, path: "/api/v1/projects", wantStatus: 200},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(test.method, test.path, nil)
			if test.auth != "" {
				req.Header.Set("Authorization", test.auth)
			}
			resp, err := app.Test(req)
			require.NoError(t, err)
			assert.Equal(t, test.wantStatus, resp.StatusCode)
		})
	}
}
