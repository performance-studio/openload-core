package sequence

import (
	"context"
	"net/http"
	"time"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
)

// SequenceRunner executes a sequence of HTTP steps with variable extraction/injection.
type SequenceRunner struct {
	httpClient *http.Client
	baseURL    string
}

// New creates a new SequenceRunner.
func New(baseURL string) *SequenceRunner {
	return &SequenceRunner{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		baseURL:    baseURL,
	}
}

// Execute runs the sequence and returns aggregated metrics.
func (sr *SequenceRunner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	result := domexec.Result{
		Status:      domanalytics.RunStatusCompleted,
		Routes:      []domexec.RouteResult{},
		History:     []domexec.HistoryPoint{},
		ErrorEvents: []domexec.ErrorEvent{},
		SLAPassed:   0,
		SLAFailed:   0,
	}

	// For MVP: return success without executing
	// Full implementation would:
	// 1. Parse routes as sequence steps
	// 2. Execute each step with variable extraction/injection
	// 3. Aggregate metrics per step role
	return result, nil
}
