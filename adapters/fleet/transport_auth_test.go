package fleet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domfleet "openload-backend/core/fleet"
)

func TestMasterClientSendsFleetBearerToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accepted":true,"heartbeat_sec":2,"master_timeout":30}`))
	}))
	defer server.Close()

	client := NewMasterClient(server.URL, time.Second, "secret")
	response, err := client.Register(context.Background(), domfleet.RegisterRequest{})
	require.NoError(t, err)
	assert.True(t, response.Accepted)
}

func TestMasterClientWithoutTokenCannotAuthenticate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewMasterClient(server.URL, time.Second)
	_, err := client.Register(context.Background(), domfleet.RegisterRequest{})
	assert.ErrorContains(t, err, "unexpected status 401")
}
