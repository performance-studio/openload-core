package execution

// SnapshotProvider is implemented by runners that can report live progress.
// Stub runners (gRPC, GraphQL, SOAP) do not need to implement this.
type SnapshotProvider interface {
	Snapshot() RunSnapshot
}

// RunSnapshot carries the current in-memory state of an active run.
type RunSnapshot struct {
	ElapsedSec    int
	DurationSec   int
	TotalRequests int
	TotalFailures int
	History       []HistorySnapshotPoint
	Routes        []RouteSnapshotStat
	RecentErrors  []ErrorEvent // Last N error events, for live progress display
}

// HistorySnapshotPoint represents metrics for a 1-second bucket.
type HistorySnapshotPoint struct {
	Timestamp      int     `json:"timestamp"`
	UserCount      int     `json:"user_count"`
	ReqPerSec      float64 `json:"req_per_sec"`
	FailuresPerSec float64 `json:"failures_per_sec"`
	P50            float64 `json:"p50"`
	P75            float64 `json:"p75"`
	P95            float64 `json:"p95"`
	P99            float64 `json:"p99"`
	PassP50        float64 `json:"pass_p50"`
	PassP75        float64 `json:"pass_p75"`
	PassP95        float64 `json:"pass_p95"`
	PassP99        float64 `json:"pass_p99"`
	FailP50        float64 `json:"fail_p50"`
	FailP75        float64 `json:"fail_p75"`
	FailP95        float64 `json:"fail_p95"`
	FailP99        float64 `json:"fail_p99"`
}

// RouteSnapshotStat represents current aggregate stats for a single route.
type RouteSnapshotStat struct {
	Method   string  `json:"method"`
	Path     string  `json:"path"`
	Requests int     `json:"requests"`
	Failures int     `json:"failures"`
	P99      float64 `json:"p99"`
}
