package execution

// Protocol kind constants
const (
	KindHTTP      = "http"
	KindGRPC      = "grpc"
	KindWebSocket = "websocket"
	KindComposite = "composite"
)

// Load mode constants
const (
	LoadModeWorkers = "workers"
	LoadModeRPS     = "rps"
)

// MaxRPSWorkers bounds the auto-sized RPS worker pool. Only an explicit
// Plan.MaxConcurrency may exceed it.
const MaxRPSWorkers = 4000

// ResolveRPSWorkers sizes the worker pool for RPS mode.
//
// RPS mode is closed-loop: every worker runs limiter.Wait() and then a blocking
// request, so the achievable rate is bounded by workers/latency no matter what
// the rate limiter allows. A pool of N workers can only sustain the target rate
// while latency stays below N/targetRPS seconds — past that the run silently
// lands under its target instead of reporting that it could not keep up.
//
// Default is one worker per unit of target RPS, i.e. a 1s per-request latency
// budget. Idle workers are cheap (parked on the limiter, which still enforces
// the rate ceiling), so over-provisioning costs a goroutine, whereas
// under-provisioning invalidates the run.
func ResolveRPSWorkers(targetRPS, maxConcurrency int) int {
	if maxConcurrency > 0 {
		return maxConcurrency
	}
	workers := targetRPS
	if workers < 1 {
		workers = 1
	}
	if workers > MaxRPSWorkers {
		workers = MaxRPSWorkers
	}
	return workers
}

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

// PreHookResult holds variables extracted during GlobalPreHook execution.
// Values may be scalars (string/float64/bool) or arrays ([]interface{}).
// Scalar values are converted to string for {{var}} template substitution;
// array values are used for round-robin path_params via from: "pre_hook".
type PreHookResult map[string]any

// GlobalHook describes a one-shot setup or teardown phase that runs once per
// entire load test — not per-VU. Routes may be HTTP, WebSocket, or gRPC.
type GlobalHook struct {
	Kind           string // "http", "websocket", or "grpc"
	TargetURL      string // may differ from plan.TargetURL
	TimeoutSeconds int    // per-route timeout; 0 = default (30s)
	RetryCount     int    // retries on failure; 0 = no retry
	AbortOnFailure bool   // pre-hook: abort entire run on failure
	Routes         []RouteDefinition
}

// SubRun describes one arm of a composite load test.
type SubRun struct {
	Name                       string
	Kind                       string
	TargetURL                  string
	LoadMode                   string
	LoadValue                  int
	MaxConcurrency             int
	RampUpSeconds              int
	DurationSeconds            int
	WarmupDurationSec          int
	WarmupRPS                  int
	WarmupWorkers              int
	WebSocketFailurePercentage int
	StartAfterSeconds          int // delay from composite-run start
	Routes                     []RouteDefinition
	Scenarios                  []Scenario // per-VU pre/post within this sub-run
}

// Plan is the protocol-agnostic description of a load test to execute.
type Plan struct {
	RunID                      string // Populated by usecase before Execute(); used for progress registration
	Kind                       string
	TargetURL                  string
	LoadProfile                string
	LoadMode                   string // LoadModeWorkers or LoadModeRPS
	LoadValue                  int    // concurrency count (workers mode) or target RPS (rps mode)
	MaxConcurrency             int    // RPS mode: requested worker-pool ceiling (in-flight cap). 0 = auto, see ResolveRPSWorkers. The live ceiling adapts downward under load-generator resource pressure (see package autoscale) and back up when it clears.
	RampUpSeconds              int
	DurationSeconds            int
	Routes                     []RouteDefinition
	Scenarios                  []Scenario          // pre/post scenarios; main routes live in Routes
	WarmupDurationSec          int                 // Duration of warmup phase in seconds (0 = no warmup)
	WarmupRPS                  int                 // Requests per second during warmup (0 = auto: min 2 or 10% of LoadValue)
	WarmupWorkers              int                 // Workers (concurrency) during warmup (0 = auto: min 2 or 10% of LoadValue)
	WebSocketFailurePercentage int                 // WebSocket: failure threshold (default 5); test fails if failures > threshold
	DatasetRows                []map[string]string // Pre-loaded dataset rows; VU-N gets rows[N % len] at startup

	// Global hooks — execute once per entire run, not per-VU.
	GlobalPreHook  *GlobalHook   // one-shot setup before any VU starts; abort on failure
	GlobalPostHook *GlobalHook   // one-shot cleanup after all VUs finish; non-fatal
	PreHookVars    PreHookResult // variables extracted by GlobalPreHook, available to all VUs

	// Composite run — multiple sub-runs orchestrated together.
	SubRuns []SubRun // when Kind == KindComposite

	// Shard is the slice of a distributed run this plan represents. The zero
	// value means "the whole run on one process" — the behaviour of every plan
	// before the worker fleet existed. See shard.go.
	Shard Shard
}

// CalculateMaxRouteTimeoutSec returns the longest route timeout, including scenario routes.
// It returns the default request timeout of 10 seconds when no route sets an explicit timeout.
func CalculateMaxRouteTimeoutSec(plan Plan) int {
	maxTimeoutMS := 0
	for _, route := range plan.Routes {
		timeoutMS := max(route.TimeoutMS, route.ReadTimeoutMS)
		if timeoutMS > maxTimeoutMS {
			maxTimeoutMS = timeoutMS
		}
	}
	for _, scenario := range plan.Scenarios {
		for _, route := range scenario.Routes {
			timeoutMS := max(route.TimeoutMS, route.ReadTimeoutMS)
			if timeoutMS > maxTimeoutMS {
				maxTimeoutMS = timeoutMS
			}
		}
	}
	if maxTimeoutMS == 0 {
		return 10
	}
	return (maxTimeoutMS + 999) / 1000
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
	MessageIntervalMS int         // WebSocket: delay between message iterations (ms); 0 = no delay
	ReadTimeoutMS     int         // WebSocket: timeout waiting for server response (ms); 0 = 5000
	TimeoutMS         int         // HTTP/gRPC: request timeout in milliseconds; 0 = use default (10s)
	RotateOnReconnect bool        // WebSocket: re-resolve round-robin params on every reconnect (token rotation)
	CloseCode         int         // WebSocket: close frame status code (0 = 1000 Normal Closure)
	CloseReason       string      // WebSocket: close frame reason text (max 123 bytes)
	HoldConnection    bool        // WebSocket: hold a passive connection open until the run ends instead of reconnecting on idle read-timeout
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
	ValidatorTypeRegex    = "regex"
	ValidatorTypeJSONPath = "jsonpath"
	ValidatorTypeExact    = "exact"
)

type Scenario struct {
	Role      string // "pre" | "post"
	Label     string
	Order     int
	TargetURL string // overrides plan.TargetURL when non-empty
	Routes    []RouteDefinition
}
