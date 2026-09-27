package execution

import "context"

// Runner executes a load-test Plan and returns aggregated metrics.
// Each protocol (HTTP, gRPC, GraphQL …) provides its own implementation.
// Register implementations via infrastructure/execution.Registry at boot time.
type Runner interface {
	Execute(ctx context.Context, plan Plan) (Result, error)
}
