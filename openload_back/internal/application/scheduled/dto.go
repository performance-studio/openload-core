package scheduled

import "time"

// CreateScheduledRunRequest is the request to create a scheduled run.
type CreateScheduledRunRequest struct {
	Name            string                   `json:"name"`
	Kind            string                   `json:"kind"`
	TargetURL       string                   `json:"target_url"`
	LoadProfile     string                   `json:"load_profile"`
	LoadMode        string                   `json:"load_mode"`
	LoadShape       LoadShapeRequest         `json:"load_shape"`
	Routes          []RouteDefinitionRequest `json:"routes"`
	CronExpression  string                   `json:"cron_expression"`
	ProjectIID      string                   `json:"project_iid,omitempty"`
	ServiceIID      string                   `json:"service_iid,omitempty"`
	ProjectID       *uint                    `json:"-"`
	ServiceID       *uint                    `json:"-"`
}

type LoadShapeRequest struct {
	LoadValue       int `json:"load_value"`
	RampUpSeconds   int `json:"ramp_up_seconds"`
	DurationSeconds int `json:"duration_seconds"`
}

type RouteDefinitionRequest struct {
	Method          string         `json:"method"`
	Path            string         `json:"path"`
	Scheme          *string        `json:"scheme,omitempty"`
	HTTPVersion     *string        `json:"http_version,omitempty"`
	Headers         map[string]any `json:"headers,omitempty"`
	QueryParams     map[string]any `json:"query_params,omitempty"`
	PathParams      map[string]any `json:"path_params,omitempty"`
	BodyPayload     map[string]any `json:"body_payload,omitempty"`
	Weight          int            `json:"weight"`
	SuccessCriteria RouteSuccessCriteriaRequest `json:"success_criteria"`
}

type RouteSuccessCriteriaRequest struct {
	ExpectedStatusCode int `json:"expected_status_code"`
	P99LatencyMS       int `json:"p99_latency_ms"`
}

// ScheduledRunResponse is the response for a scheduled run.
type ScheduledRunResponse struct {
	ID              uint                     `json:"id"`
	ScheduledRunID  string                   `json:"scheduled_run_id"`
	Name            string                   `json:"name"`
	Kind            string                   `json:"kind"`
	TargetURL       string                   `json:"target_url"`
	LoadProfile     string                   `json:"load_profile"`
	LoadMode        string                   `json:"load_mode"`
	LoadValue       int                      `json:"load_value"`
	RampUpSeconds   int                      `json:"ramp_up_seconds"`
	DurationSeconds int                      `json:"duration_seconds"`
	CronExpression  string                   `json:"cron_expression"`
	IsActive        bool                     `json:"is_active"`
	ProjectIID      string                   `json:"project_iid,omitempty"`
	ServiceIID      string                   `json:"service_iid,omitempty"`
	Routes          []map[string]interface{} `json:"routes,omitempty"`
	LastRunAt       *time.Time               `json:"last_run_at,omitempty"`
	NextRunAt       *time.Time               `json:"next_run_at,omitempty"`
	CreatedAt       time.Time                `json:"created_at"`
	UpdatedAt       time.Time                `json:"updated_at"`
}

// ListScheduledRunsRequest is the request to list scheduled runs.
type ListScheduledRunsRequest struct {
	ProjectIID string `query:"project_iid"`
	ServiceIID string `query:"service_iid"`
	IsActive   *bool  `query:"is_active"`
	Limit      int    `query:"limit" default:"50"`
	Offset     int    `query:"offset" default:"0"`
}

// ToggleScheduledRunRequest is the request to toggle a scheduled run.
type ToggleScheduledRunRequest struct {
	IsActive bool `json:"is_active"`
}

// UpdateScheduledRunRequest is the request to update a scheduled run.
type UpdateScheduledRunRequest struct {
	Name           string                    `json:"name"`
	CronExpression string                    `json:"cron_expression"`
	TargetURL      string                    `json:"target_url"`
	LoadProfile    string                    `json:"load_profile"`
	LoadMode       string                    `json:"load_mode"`
	LoadShape      LoadShapeRequest          `json:"load_shape"`
	Routes         []RouteDefinitionRequest  `json:"routes"`
	ProjectIID     string                    `json:"project_iid,omitempty"`
	ServiceIID     string                    `json:"service_iid,omitempty"`
	ProjectID      *uint                     `json:"-"`
	ServiceID      *uint                     `json:"-"`
}
