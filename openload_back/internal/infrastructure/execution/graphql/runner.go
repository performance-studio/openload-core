package graphql

import (
	"context"
	"errors"

	domexec "openload-backend/internal/domain/execution"
)

// Runner implements domain/execution.Runner for GraphQL load tests (stub).
type Runner struct{}

func New() *Runner {
	return &Runner{}
}

func (r *Runner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	return domexec.Result{}, errors.New("GraphQL protocol not yet implemented - scheduled for Phase 2")
}
