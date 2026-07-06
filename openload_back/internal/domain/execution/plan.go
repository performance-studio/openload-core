package execution

// Protocol kind constants
const (
	KindHTTP      = "http"
	KindGRPC      = "grpc"
	KindWebSocket = "websocket"
)

// Load mode constants
const (
	LoadModeWorkers = "workers"
	LoadModeRPS     = "rps"
)

// Scenario role constants
const (
	RolePre  = "pre"
	RolePost = "post"
	RoleMain = "main"
)

// gRPC encoding mode constants
const (
	GRPCEncodingJSON     = "json"     // JSON codec — for grpc-gateway / Envoy / custom JSON codec servers
	GRPCEncodingProtobuf = "protobuf" // native protobuf via server reflection — for standard gRPC services
)

// Extractor source constants
const (
	ExtractorSourceBody   = "body"
	ExtractorSourceHeader = "header"
	ExtractorSourceStatus = "status"
)

// Injection target constants
const (
	InjectionIntoPath   = "path"
	InjectionIntoQuery  = "query"
	InjectionIntoHeader = "header"
	InjectionIntoBody   = "body"
)

// Plan is the protocol-agnostic description of a load test to execute.
type Plan struct {
	RunID                       string // Populated by usecase before Execute(); used for progress registration
	Kind                        string
	TargetURL                   string
	LoadProfile                 string
	LoadMode                    string // LoadModeWorkers or LoadModeRPS
	LoadValue                   int    // concurrency count (workers mode) or target RPS (rps mode)
	RampUpSeconds               int
	DurationSeconds             int
	Routes                      []RouteDefinition
	Scenarios                   []Scenario // pre/post scenarios; main routes live in Routes
	WarmupDurationSec           int        // Duration of warmup phase in seconds (0 = no warmup)
	WarmupRPS                   int        // Requests per second during warmup (0 = auto: min 2 or 10% of LoadValue)
	WarmupWorkers               int        // Workers (concurrency) during warmup (0 = auto: min 2 or 10% of LoadValue)
	WebSocketFailurePercentage  int        // WebSocket: failure threshold (default 5); test fails if failures > threshold
	DatasetRows                 []map[string]string // Pre-loaded dataset rows; VU-N gets rows[N % len] at startup
}

type RouteDefinition struct {
	Method            string
	Path              string
	Scheme            *string
	HTTPVersion       *string
	Headers           map[string]any
	QueryParams       map[string]any
	PathParams        map[string]any
	BodyPayload       map[string]any
	BodyTemplate      string      // Raw body text with $varname placeholders; used when BodyParams is non-empty
	BodyParams        []BodyParam // Per-VU round-robin substitution values
	Weight            int
	Encoding          string // gRPC: GRPCEncodingJSON | GRPCEncodingProtobuf; empty = json default
	SLA               RouteSLA
	Extractors        []Extractor
	Injections        []Injection
	Validators        []Validator // WebSocket/HTTP: validate response matches criteria
	MessageIntervalMS  int         // WebSocket: delay between message iterations (ms); 0 = no delay
	ReadTimeoutMS      int         // WebSocket: timeout waiting for server response (ms); 0 = 5000
	TimeoutMS          int         // HTTP/gRPC: request timeout in milliseconds; 0 = use default (10s)
	RotateOnReconnect  bool        // WebSocket: re-resolve round-robin params on every reconnect (token rotation)
	CloseCode          int         // WebSocket: close frame status code (0 = 1000 Normal Closure)
	CloseReason        string      // WebSocket: close frame reason text (max 123 bytes)
	HoldConnection     bool        // WebSocket: hold a passive connection open until the run ends instead of reconnecting on idle read-timeout
}

type BodyParam struct {
	Name   string
	Values []string
}

type RouteSLA struct {
	ExpectedStatusCode int
	P99LatencyMS       int
}

type Extractor struct {
	Source  string // "body" | "header" | "status"
	Rule    string // JSONPath expression or regex pattern
	VarName string // variable name to store extracted value
}

type Injection struct {
	Into    string // "path" | "query" | "header" | "body"
	Key     string // path placeholder name, query param name, header name, or body field key
	VarName string // variable name to read value from
}

type Validator struct {
	Type string // "regex" | "jsonpath" | "exact"
	Rule string // regex pattern, jsonpath, or exact string to match
}

const (
	ValidatorTypeRegex   = "regex"
	ValidatorTypeJSONPath = "jsonpath"
	ValidatorTypeExact   = "exact"
)

type Scenario struct {
	Role      string // "pre" | "post"
	Label     string
	Order     int
	TargetURL string // overrides plan.TargetURL when non-empty
	Routes    []RouteDefinition
}
