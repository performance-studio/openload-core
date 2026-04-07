package execution

// Protocol kind constants
const (
	KindHTTP      = "http"
	KindGRPC      = "grpc"
	KindGraphQL   = "graphql"
	KindSOAP      = "soap"
	KindWebSocket = "websocket"
)

// Load mode constants
const (
	LoadModeWorkers = "workers"
	LoadModeRPS     = "rps"
)

// Plan is the protocol-agnostic description of a load test to execute.
type Plan struct {
	Kind              string
	TargetURL         string
	LoadProfile       string
	LoadMode          string // LoadModeWorkers or LoadModeRPS
	LoadValue         int    // concurrency count (workers mode) or target RPS (rps mode)
	RampUpSeconds     int
	DurationSeconds   int
	Routes            []RouteDefinition
	WarmupDurationSec int // Duration of warmup phase in seconds (0 = no warmup)
	WarmupRPS         int // Requests per second during warmup (0 = auto: min 2 or 10% of LoadValue)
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
	P99LatencyMS       int
}
