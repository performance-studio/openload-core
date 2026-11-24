package mcp

import (
	"net/http"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	appanalytics "openload-backend/app/analytics"
	appproj "openload-backend/app/project"
)

func NewServer(address, token string, readOnly bool, sessionTimeout time.Duration, analytics *appanalytics.Usecase, projects *appproj.Usecase) *http.Server {
	protocolServer := newProtocolServer(analytics, projects, readOnly, "v0.1.0")
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return protocolServer
	}, &sdk.StreamableHTTPOptions{
		SessionTimeout:               sessionTimeout,
		MaxRequestBodyBytes:          1 << 20,
		PropagateRequestCancellation: true,
	})
	protection := http.NewCrossOriginProtection()
	mux := http.NewServeMux()
	mux.Handle("GET /health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"healthy"}`))
	}))
	mux.Handle("/mcp", bearerAuth(token, protection.Handler(handler)))
	return &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}
