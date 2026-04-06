package websocket

import (
	"context"
	"errors"

	domexec "openload-backend/internal/domain/execution"
)

// Runner implements domain/execution.Runner for WebSocket load tests (stub).
type Runner struct{}

func New() *Runner {
	return &Runner{}
}

func (r *Runner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	return domexec.Result{}, errors.New("WebSocket protocol not yet implemented - scheduled for Phase 2")
}
