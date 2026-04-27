package execution

// Result holds aggregated metrics produced by a Runner after executing a Plan.
type Result struct {
	Status      string // RunStatusCompleted | RunStatusFailed
	SLAPassed   int
	SLAFailed   int
	Routes      []RouteResult
	History     []HistoryPoint
	ErrorEvents []ErrorEvent
}

// RouteResult contains per-route metrics collected during the run.
type RouteResult struct {
	Method           string
	Path             string
	ScenarioRole     string // "pre", "post", or "" (main)
	Requests         int
	Failures         int
	ResponseTimesMS  []float64
	ContentSizeBytes int64
	SLA              RouteSLA
}

// HistoryPoint is one time-series bucket (1-second of execution).
type HistoryPoint struct {
	Timestamp       int // seconds offset from run start
	UserCount       int
	Requests        int
	Failures        int
	ResponseTimesMS []float64
}

// ErrorEvent captures a single failed request.
type ErrorEvent struct {
	Timestamp      float64 // seconds offset from run start
	Method         string
	Path           string
	StatusCode     int     // 0 = network/timeout error
	ResponseTimeMS float64
	RequestHeaders string // JSON-encoded map of request headers
	QueryParams    string // JSON-encoded map of query params
	RequestBody    string // Request body (text or JSON-encoded)
}
