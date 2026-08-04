package http

import (
	nethttp "net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPprofServer_ServesProfileEndpoints(t *testing.T) {
	t.Parallel()

	srv := NewPprofServer(":0")
	require.NotNil(t, srv.Handler)

	// goroutine at debug=1 is the cheapest profile that still exercises the
	// Index handler's named-profile routing.
	for _, path := range []string{
		"/debug/pprof/",
		"/debug/pprof/goroutine?debug=1",
		"/debug/pprof/heap?debug=1",
		"/debug/pprof/cmdline",
	} {
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, path, nil))
		assert.Equal(t, nethttp.StatusOK, rec.Code, "GET %s", path)
		assert.NotEmpty(t, rec.Body.String(), "GET %s returned an empty body", path)
	}
}

func TestNewPprofServer_UnknownPathIsNotFound(t *testing.T) {
	t.Parallel()

	srv := NewPprofServer(":0")
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, httptest.NewRequest(nethttp.MethodGet, "/api/v1/runs", nil))
	assert.Equal(t, nethttp.StatusNotFound, rec.Code,
		"the profiling listener must not serve anything but /debug/pprof")
}

func TestNewPprofServer_HasReadHeaderTimeoutButNoWriteTimeout(t *testing.T) {
	t.Parallel()

	srv := NewPprofServer(":6060")
	assert.Equal(t, ":6060", srv.Addr)
	assert.Equal(t, 10*time.Second, srv.ReadHeaderTimeout)
	// /profile and /trace stream for the caller's requested duration; a write
	// timeout would cut long captures short.
	assert.Zero(t, srv.WriteTimeout)
}
