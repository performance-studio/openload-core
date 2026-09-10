package http

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServer_ReturnsNonNilApp(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)
	assert.NotNil(t, app)
}

func TestNewServer_HealthNotFound_WithNilHandlers(t *testing.T) {
	// With nil handlers registered via router, /health route exists but the
	// handler will panic when called. We only verify the app was created and
	// that unknown routes return 404.
	app := NewServer(nil, nil, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/no-such-path-xyz", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 404, resp.StatusCode)
}

func TestNewServer_MonitorRoute(t *testing.T) {
	t.Setenv("ENABLE_MONITOR", "true")
	app := NewServer(nil, nil, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/monitor", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 200, resp.StatusCode)
}

func TestNewServer_MonitorRoute_OffByDefault(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/monitor", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, 404, resp.StatusCode)
}

func TestNewServer_WithMiddlewareOption(t *testing.T) {
	called := false
	opt := WithMiddleware(func(c fiber.Ctx) error {
		called = true
		return c.Next()
	})

	app := NewServer(nil, nil, nil, nil, nil, nil, opt)

	req := httptest.NewRequest("GET", "/no-such-path-xyz", nil)
	_, err := app.Test(req)
	require.NoError(t, err)
	assert.True(t, called, "middleware added via WithMiddleware should run")
}
