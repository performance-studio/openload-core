package http

import (
	"net/http/httptest"
	"testing"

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
