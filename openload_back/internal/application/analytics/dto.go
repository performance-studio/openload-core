package analytics

import (
	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
)

// Request/response DTOs for the analytics application use case.

type CreateRunRequest struct {
	Name                       string                   `json:"name"`
	Description                string                   `json:"description,omitempty"`
	Kind                       string                   `json:"kind"`
	TargetURL                  string                   `json:"target_url"`
	LoadProfile                string                   `json:"load_profile"`
	LoadMode                   string                   `json:"load_mode"`
	LoadShape                  LoadShapeRequest         `json:"load_shape"`
	Routes                     []RouteDefinitionRequest `json:"routes"`
	Scenarios                  []ScenarioRequest        `json:"scenarios,omitempty"`
	ProjectIID                 string                   `json:"project_iid,omitempty"`
	ServiceIID                 string                   `json:"service_iid,omitempty"`
	WebSocketFailurePercentage int                      `json:"ws_failure_percentage,omitempty"`
	DatasetID                  string                   `json:"dataset_id,omitempty"`
	RunType                    string                   `json:"run_type,omitempty"`
	CronExpression             string                   `json:"cron_expression,omitempty"`
	ProjectID                  *uint                    `json:"-"`
	ServiceID                  *uint                    `json:"-"`

	// Global hooks — one-shot setup/teardown for the entire run.
	GlobalPreHook  *GlobalHookRequest  `json:"global_pre_hook,omitempty"`
	GlobalPostHook *GlobalHookRequest  `json:"global_post_hook,omitempty"`

	// Composite run — multiple sub-runs.
	SubRuns []SubRunRequest `json:"sub_runs,omitempty"`
}

type LoadShapeRequest struct {
	LoadValue          int `json:"load_value"`
	MaxConcurrency     int `json:"max_concurrency,omitempty"`
	RampUpSeconds      int `json:"ramp_up_seconds"`
	DurationSeconds    int `json:"duration_seconds"`
	WarmupDurationSec  int `json:"warmup_duration_seconds,omitempty"`
	WarmupRPS          int `json:"warmup_rps,omitempty"`
	WarmupWorkers      int `json:"warmup_workers,omitempty"`
}

type RouteDefinitionRequest struct {
	Method            string                      `json:"method"`
	Path              string                      `json:"path"`
	Scheme            *string                     `json:"scheme,omitempty"`
	HTTPVersion       *string                     `json:"http_version,omitempty"`
	Headers           map[string]any              `json:"headers,omitempty"`
	QueryParams       map[string]any              `json:"query_params,omitempty"`
	PathParams        map[string]any              `json:"path_params,omitempty"`
	BodyPayload       map[string]any              `json:"body_payload,omitempty"`
	BodyTemplate      string                      `json:"body_template,omitempty"`
	BodyParams        []BodyParamRequest          `json:"body_params,omitempty"`
	Weight            int                         `json:"weight"`
	Encoding          string                      `json:"encoding,omitempty"`
	MessageIntervalMS int                         `json:"message_interval_ms,omitempty"`
	ReadTimeoutMS     int                         `json:"read_timeout_ms,omitempty"`
	TimeoutMS         int                         `json:"timeout_ms,omitempty"`
	RotateOnReconnect bool                        `json:"rotate_on_reconnect,omitempty"`
	CloseCode         int                         `json:"close_code,omitempty"`
	CloseReason       string                      `json:"close_reason,omitempty"`
	HoldConnection    bool                        `json:"hold_connection,omitempty"`
	SuccessCriteria   RouteSuccessCriteriaRequest `json:"success_criteria"`
	Extractors        []ExtractorRequest          `json:"extractors,omitempty"`
	Injections        []InjectionRequest          `json:"injections,omitempty"`
	Validators        []ValidatorRequest          `json:"validators,omitempty"`
}

type BodyParamRequest struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

type RouteSuccessCriteriaRequest struct {
	ExpectedStatusCode int `json:"expected_status_code"`
	P99LatencyMS       int `json:"p99_latency_ms"`
}

type ExtractorRequest struct {
	Source  string `json:"source"`
	Rule    string `json:"rule"`
	VarName string `json:"var_name"`
}

type InjectionRequest struct {
	Into    string `json:"into"`
	Key     string `json:"key"`
	VarName string `json:"var_name"`
}

type ValidatorRequest struct {
	Type string `json:"type"`
	Rule string `json:"rule"`
}

type ScenarioRequest struct {
	Role      string                   `json:"role"`
	Label     string                   `json:"label"`
	Order     int                      `json:"order"`
	TargetURL string                   `json:"target_url"`
	Routes    []RouteDefinitionRequest `json:"routes"`
}

// GlobalHookRequest is the DTO for a one-shot setup or teardown phase.
type GlobalHookRequest struct {
	Kind           string                   `json:"kind"`
	TargetURL      string                   `json:"target_url"`
	TimeoutSeconds int                      `json:"timeout_seconds,omitempty"`
	RetryCount     int                      `json:"retry_count,omitempty"`
	AbortOnFailure bool                     `json:"abort_on_failure,omitempty"`
	Routes         []RouteDefinitionRequest `json:"routes"`
}

// SubRunRequest is the DTO for one arm of a composite load test.
type SubRunRequest struct {
	Name              string                   `json:"name"`
	Kind              string                   `json:"kind"`
	TargetURL         string                   `json:"target_url"`
	LoadMode          string                   `json:"load_mode"`
	LoadShape         LoadShapeRequest         `json:"load_shape"`
	WebSocketFailurePercentage int             `json:"ws_failure_percentage,omitempty"`
	StartAfterSeconds int                      `json:"start_after_seconds,omitempty"`
	Routes            []RouteDefinitionRequest `json:"routes"`
	Scenarios         []ScenarioRequest        `json:"scenarios,omitempty"`
}

// ExecutionsPaginatedResponse is the response DTO for the paginated execution history endpoint.
type ExecutionsPaginatedResponse struct {
	Runs     []domanalytics.Run `json:"runs"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"page_size"`
}

// RunProgressResponse is the response DTO for the live progress endpoint.
type RunProgressResponse struct {
	RunID         string                         `json:"run_id"`
	Status        string                         `json:"status"`
	ElapsedSec    int                            `json:"elapsed_sec"`
	DurationSec   int                            `json:"duration_sec"`
	TotalRequests int                            `json:"total_requests"`
	TotalFailures int                            `json:"total_failures"`
	History       []domexec.HistorySnapshotPoint `json:"history"`
	Routes        []domexec.RouteSnapshotStat    `json:"routes"`
	ErrorEvents   []domexec.ErrorEvent           `json:"error_events,omitempty"`

	// Composite runs: per-sub-run progress breakdown.
	SubRunProgress []SubRunProgressItem `json:"sub_run_progress,omitempty"`
}

// SubRunProgressItem holds live progress for a single sub-run arm.
type SubRunProgressItem struct {
	Name          string                         `json:"name"`
	RunID         string                         `json:"run_id"`
	Status        string                         `json:"status"`
	ElapsedSec    int                            `json:"elapsed_sec"`
	DurationSec   int                            `json:"duration_sec"`
	TotalRequests int                            `json:"total_requests"`
	TotalFailures int                            `json:"total_failures"`
	History       []domexec.HistorySnapshotPoint `json:"history,omitempty"`
	Routes        []domexec.RouteSnapshotStat    `json:"routes,omitempty"`
	ErrorEvents   []domexec.ErrorEvent           `json:"error_events,omitempty"`
}
