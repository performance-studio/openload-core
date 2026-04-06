package execution

// Plan is the protocol-agnostic description of a load test to execute.
type Plan struct {
	Kind            string
	TargetURL       string
	LoadProfile     string
	Workers         int
	RampUpSeconds   int
	DurationSeconds int
	Routes          []RouteDefinition
}

type RouteDefinition struct {
	Method      string
	Path        string
	Scheme      *string
	HTTPVersion *string
	Headers     map[string]any
	QueryParams map[string]any
	PathParams  map[string]any
	BodyPayload map[string]any
	Weight      int
	SLA         RouteSLA
}

type RouteSLA struct {
	ExpectedStatusCode int
	P95LatencyMS       int
}
