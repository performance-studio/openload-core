package scheduled

import (
	"encoding/json"
	"time"
)

// CreateScheduledRunRequest is the request to create a scheduled run.
// Routes and Scenarios are kept as raw JSON so no route fields (extractors,
// validators, WS-specific fields, etc.) are lost during round-trip.
type CreateScheduledRunRequest struct {
	Name                       string          `json:"name"`
	Description                string          `json:"description,omitempty"`
	Kind                       string          `json:"kind"`
	TargetURL                  string          `json:"target_url"`
	LoadProfile                string          `json:"load_profile"`
	LoadMode                   string          `json:"load_mode"`
	LoadShape                  LoadShapeRequest `json:"load_shape"`
	Routes                     json.RawMessage `json:"routes,omitempty"`
	Scenarios                  json.RawMessage `json:"scenarios,omitempty"`
	GlobalPreHook              json.RawMessage `json:"global_pre_hook,omitempty"`
	GlobalPostHook             json.RawMessage `json:"global_post_hook,omitempty"`
	SubRuns                    json.RawMessage `json:"sub_runs,omitempty"`
	WebSocketFailurePercentage int             `json:"ws_failure_percentage,omitempty"`
	CronExpression             string          `json:"cron_expression"`
	ProjectIID                 string          `json:"project_iid,omitempty"`
	ServiceIID                 string          `json:"service_iid,omitempty"`
	DatasetID                  string          `json:"dataset_id,omitempty"`
	ProjectID                  *uint           `json:"-"`
	ServiceID                  *uint           `json:"-"`
}

type LoadShapeRequest struct {
	LoadValue             int `json:"load_value"`
	RampUpSeconds         int `json:"ramp_up_seconds"`
	DurationSeconds       int `json:"duration_seconds"`
	WarmupDurationSeconds int `json:"warmup_duration_seconds,omitempty"`
	WarmupRPS             int `json:"warmup_rps,omitempty"`
	WarmupWorkers         int `json:"warmup_workers,omitempty"`
}

// ScheduledRunResponse is the response for a scheduled run.
type ScheduledRunResponse struct {
	ID                         uint                     `json:"id"`
	ScheduledRunID             string                   `json:"scheduled_run_id"`
	Name                       string                   `json:"name"`
	Description                string                   `json:"description,omitempty"`
	Kind                       string                   `json:"kind"`
	TargetURL                  string                   `json:"target_url"`
	LoadProfile                string                   `json:"load_profile"`
	LoadMode                   string                   `json:"load_mode"`
	LoadValue                  int                      `json:"load_value"`
	LoadShape                  map[string]interface{}   `json:"load_shape,omitempty"`
	RampUpSeconds              int                      `json:"ramp_up_seconds"`
	DurationSeconds            int                      `json:"duration_seconds"`
	CronExpression             string                   `json:"cron_expression"`
	IsActive                   bool                     `json:"is_active"`
	ProjectIID                 string                   `json:"project_iid,omitempty"`
	ServiceIID                 string                   `json:"service_iid,omitempty"`
	DatasetID                  string                   `json:"dataset_id,omitempty"`
	Routes                     []map[string]interface{} `json:"routes,omitempty"`
	Scenarios                  []map[string]interface{} `json:"scenarios,omitempty"`
	GlobalPreHook              map[string]interface{}   `json:"global_pre_hook,omitempty"`
	GlobalPostHook             map[string]interface{}   `json:"global_post_hook,omitempty"`
	SubRuns                    []map[string]interface{} `json:"sub_runs,omitempty"`
	WebSocketFailurePercentage int                      `json:"ws_failure_percentage,omitempty"`
	LastRunAt                  *time.Time               `json:"last_run_at,omitempty"`
	NextRunAt                  *time.Time               `json:"next_run_at,omitempty"`
	CreatedAt                  time.Time                `json:"created_at"`
	UpdatedAt                  time.Time                `json:"updated_at"`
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
	Name                       string          `json:"name"`
	Description                string          `json:"description,omitempty"`
	CronExpression             string          `json:"cron_expression"`
	TargetURL                  string          `json:"target_url"`
	LoadProfile                string          `json:"load_profile"`
	LoadMode                   string          `json:"load_mode"`
	LoadShape                  LoadShapeRequest `json:"load_shape"`
	Routes                     json.RawMessage `json:"routes,omitempty"`
	Scenarios                  json.RawMessage `json:"scenarios,omitempty"`
	GlobalPreHook              json.RawMessage `json:"global_pre_hook,omitempty"`
	GlobalPostHook             json.RawMessage `json:"global_post_hook,omitempty"`
	SubRuns                    json.RawMessage `json:"sub_runs,omitempty"`
	WebSocketFailurePercentage int             `json:"ws_failure_percentage,omitempty"`
	ProjectIID                 string          `json:"project_iid,omitempty"`
	ServiceIID                 string          `json:"service_iid,omitempty"`
	DatasetID                  string          `json:"dataset_id,omitempty"`
	ProjectID                  *uint           `json:"-"`
	ServiceID                  *uint           `json:"-"`
}
