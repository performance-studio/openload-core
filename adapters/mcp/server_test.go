package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

type bearerRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (t bearerRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(clone)
}

func connectClient(t *testing.T, endpoint, token string) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test-agent", Version: "v1"}, nil)
	session, err := client.Connect(context.Background(), &sdk.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           &http.Client{Transport: bearerRoundTripper{token: token, base: http.DefaultTransport}},
		DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestAuthenticationAndToolDiscovery(t *testing.T) {
	server := httptest.NewServer(NewServer(":0", "secret", true, time.Minute, nil, nil).Handler)
	defer server.Close()

	response, err := http.Post(server.URL+"/mcp", "application/json", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, response.StatusCode)
	require.NoError(t, response.Body.Close())

	session := connectClient(t, server.URL+"/mcp", "secret")
	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 7)
	for _, tool := range tools.Tools {
		require.NotEqual(t, "start_run", tool.Name)
		require.NotEqual(t, "cancel_run", tool.Name)
		require.NotNil(t, tool.InputSchema)
	}
}

func TestWriteToolsAndConcurrentClients(t *testing.T) {
	server := httptest.NewServer(NewServer(":0", "secret", false, time.Minute, nil, nil).Handler)
	defer server.Close()

	first := connectClient(t, server.URL+"/mcp", "secret")
	second := connectClient(t, server.URL+"/mcp", "secret")
	for _, session := range []*sdk.ClientSession{first, second} {
		tools, err := session.ListTools(context.Background(), nil)
		require.NoError(t, err)
		require.Len(t, tools.Tools, 9)
	}
}
