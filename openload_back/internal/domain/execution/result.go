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
	Method               string
	Path                 string
	ScenarioRole         string // "pre", "post", or "" (main)
	Requests             int
	Failures             int
	HandshakeCount       int // actual handshake events; 0 for non-WS protocols
	MessageCount         int // actual message events; 0 for non-WS protocols
	ResponseTimesMS      []float64 // all requests
	PassResponseTimesMS  []float64 // successful requests only
	FailResponseTimesMS  []float64 // failed requests only
	HandshakeTimesMS     []float64 // websocket connect/reconnect latency
	PassHandshakeTimesMS []float64 // successful websocket connect/reconnect latency
	FailHandshakeTimesMS []float64 // failed websocket connect/reconnect latency
	MessageTimesMS       []float64 // application message/request latency
	PassMessageTimesMS   []float64 // successful application message/request latency
	FailMessageTimesMS   []float64 // failed application message/request latency
	ContentSizeBytes     int64
	SLA                  RouteSLA
}

// HistoryPoint is one time-series bucket (1-second of execution).
type HistoryPoint struct {
	Timestamp            int // seconds offset from run start
	UserCount            int
	Requests             int
	Failures             int
	ResponseTimesMS      []float64
	PassResponseTimesMS  []float64 // successful requests only
	FailResponseTimesMS  []float64 // failed requests only
	HandshakeTimesMS     []float64
	PassHandshakeTimesMS []float64
	FailHandshakeTimesMS []float64
	MessageTimesMS       []float64
	PassMessageTimesMS   []float64
	FailMessageTimesMS   []float64
}

// ErrorEvent captures a single failed request.
type ErrorEvent struct {
	Timestamp       float64 `json:"timestamp"`
	Method          string  `json:"route_method"`
	Path            string  `json:"route_path"`
	StatusCode      int     `json:"status_code"`
	ResponseTimeMS  float64 `json:"response_time_ms"`
	RequestHeaders  string  `json:"request_headers"`
	QueryParams     string  `json:"query_params"`
	RequestBody     string  `json:"request_body"`
	ResponseBody    string  `json:"response_body"`
	ResponseHeaders string  `json:"response_headers"`
}
