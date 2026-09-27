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

	// Composite runs: per-sub-run snapshots for live progress breakdown.
	SubRunSnapshots []SubRunSnapshot // populated only by composite runner
}

// SubRunSnapshot is the live progress of a single sub-run arm within a composite run.
type SubRunSnapshot struct {
	Name          string
	ElapsedSec    int
	DurationSec   int
	TotalRequests int
	TotalFailures int
	History       []HistorySnapshotPoint
	Routes        []RouteSnapshotStat
	RecentErrors  []ErrorEvent
}

// HistorySnapshotPoint represents metrics for a 1-second bucket.
type HistorySnapshotPoint struct {
	Timestamp        int     `json:"timestamp"`
	UserCount        int     `json:"user_count"`
	ReqPerSec        float64 `json:"req_per_sec"`
	FailuresPerSec   float64 `json:"failures_per_sec"`
	P50              float64 `json:"p50"`
	P75              float64 `json:"p75"`
	P95              float64 `json:"p95"`
	P99              float64 `json:"p99"`
	PassP50          float64 `json:"pass_p50"`
	PassP75          float64 `json:"pass_p75"`
	PassP95          float64 `json:"pass_p95"`
	PassP99          float64 `json:"pass_p99"`
	FailP50          float64 `json:"fail_p50"`
	FailP75          float64 `json:"fail_p75"`
	FailP95          float64 `json:"fail_p95"`
	FailP99          float64 `json:"fail_p99"`
	HandshakeP50     float64 `json:"handshake_p50"`
	HandshakeP75     float64 `json:"handshake_p75"`
	HandshakeP95     float64 `json:"handshake_p95"`
	HandshakeP99     float64 `json:"handshake_p99"`
	HandshakePassP50 float64 `json:"handshake_pass_p50"`
	HandshakePassP75 float64 `json:"handshake_pass_p75"`
	HandshakePassP95 float64 `json:"handshake_pass_p95"`
	HandshakePassP99 float64 `json:"handshake_pass_p99"`
	HandshakeFailP50 float64 `json:"handshake_fail_p50"`
	HandshakeFailP75 float64 `json:"handshake_fail_p75"`
	HandshakeFailP95 float64 `json:"handshake_fail_p95"`
	HandshakeFailP99 float64 `json:"handshake_fail_p99"`
	MessageP50       float64 `json:"message_p50"`
	MessageP75       float64 `json:"message_p75"`
	MessageP95       float64 `json:"message_p95"`
	MessageP99       float64 `json:"message_p99"`
	MessagePassP50   float64 `json:"message_pass_p50"`
	MessagePassP75   float64 `json:"message_pass_p75"`
	MessagePassP95   float64 `json:"message_pass_p95"`
	MessagePassP99   float64 `json:"message_pass_p99"`
	MessageFailP50   float64 `json:"message_fail_p50"`
	MessageFailP75   float64 `json:"message_fail_p75"`
	MessageFailP95   float64 `json:"message_fail_p95"`
	MessageFailP99   float64 `json:"message_fail_p99"`
}

// RouteSnapshotStat represents current aggregate stats for a single route.
type RouteSnapshotStat struct {
	Method         string  `json:"method"`
	Path           string  `json:"path"`
	Requests       int     `json:"requests"`
	Failures       int     `json:"failures"`
	P99            float64 `json:"p99"`
	HandshakeCount int     `json:"handshake_count"`
	HandshakeP99   float64 `json:"handshake_p99"`
	MessageCount   int     `json:"message_count"`
	MessageP99     float64 `json:"message_p99"`
}
