package execution

// Result holds aggregated metrics produced by a Runner after executing a Plan.
type Result struct {
	Status    string // RunStatusCompleted | RunStatusFailed
	SLAPassed int
	SLAFailed int
	Routes    []RouteResult
	History   []HistoryPoint
}

// RouteResult contains per-route metrics collected during the run.
type RouteResult struct {
	Method           string
	Path             string
	Requests         int
	Failures         int
	ResponseTimesMS  []float64
	ContentSizeBytes int64
	SLA              RouteSLA
}

// HistoryPoint is one time-series bucket (one second of execution).
type HistoryPoint struct {
	Second          int
	UserCount       int
	Requests        int
	Failures        int
	ResponseTimesMS []float64
}
