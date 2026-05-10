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
	Method              string
	Path                string
	ScenarioRole        string // "pre", "post", or "" (main)
	Requests            int
	Failures            int
	ResponseTimesMS     []float64 // all requests
	PassResponseTimesMS []float64 // successful requests only
	FailResponseTimesMS []float64 // failed requests only
	ContentSizeBytes    int64
	SLA                 RouteSLA
}

// HistoryPoint is one time-series bucket (1-second of execution).
type HistoryPoint struct {
	Timestamp           int // seconds offset from run start
	UserCount           int
	Requests            int
	Failures            int
	ResponseTimesMS     []float64
	PassResponseTimesMS []float64 // successful requests only
	FailResponseTimesMS []float64 // failed requests only
}

// ErrorEvent captures a single failed request.
type ErrorEvent struct {
	Timestamp      float64 `json:"timestamp"`
	Method         string  `json:"route_method"`
	Path           string  `json:"route_path"`
	StatusCode     int     `json:"status_code"`
	ResponseTimeMS float64 `json:"response_time_ms"`
	RequestHeaders string  `json:"request_headers"`
	QueryParams    string  `json:"query_params"`
	RequestBody    string  `json:"request_body"`
}
