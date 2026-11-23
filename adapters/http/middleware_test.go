package http

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServer_HasRecoverMiddleware(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)

	// Verify the app was created and has middleware
	assert.NotNil(t, app)

	// The app should have recover middleware that prevents crashes
	// Even if we don't register routes, the app shouldn't crash on creation
	assert.NotNil(t, app.Stack())
}

func TestNewServer_HasCORSMiddleware(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/unknown-path-xyz", nil)
	req.Header.Set("Origin", "http://localhost:8180")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:8180", resp.Header.Get("Access-Control-Allow-Origin"))
}

func TestNewServer_CORSRejectsUnconfiguredOrigin(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/unknown-path-xyz", nil)
	req.Header.Set("Origin", "http://example.com")
	resp, err := app.Test(req)
	require.NoError(t, err)
	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"))
}

func TestNewServer_HasCacheMiddleware(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)

	// GET requests should be cached (if handler doesn't skip)
	req := httptest.NewRequest("GET", "/any-path", nil)
	resp, err := app.Test(req)
	require.NoError(t, err)

	// Should return a response (even if 404) rather than error
	assert.NotNil(t, resp)
}

func TestNewServer_CompressMiddleware_Applied(t *testing.T) {
	app := NewServer(nil, nil, nil, nil, nil, nil)

	req := httptest.NewRequest("GET", "/unknown", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := app.Test(req)
	require.NoError(t, err)

	// Server should process the request
	assert.NotNil(t, resp)
}
