package entity

import "time"

const (
	RunStatusQueued    = "queued"
	RunStatusRunning   = "running"
	RunStatusFailed    = "failed"
	RunStatusCompleted = "completed"
)

type Run struct {
	ID              uint          `gorm:"primaryKey" json:"id"`
	RunID           string        `gorm:"uniqueIndex;not null" json:"run_id"`
	Name            string        `gorm:"not null" json:"name"`
	Status          string        `gorm:"not null;default:completed" json:"status"`
	Kind            string        `json:"kind,omitempty"`
	TargetURL       string        `json:"target_url,omitempty"`
	LoadProfile     string        `json:"load_profile,omitempty"`
	Workers         int           `json:"workers,omitempty"`
	RampUpSeconds   int           `json:"ramp_up_seconds,omitempty"`
	DurationSeconds int           `json:"duration_seconds,omitempty"`
	ConfigJSON      string        `gorm:"type:text" json:"config_json,omitempty"`
	TotalRequests   int           `json:"total_requests"`
	Failures        int           `json:"failures"`
	MedianTime      float64       `json:"median_time"`
	AvgTime         float64       `json:"avg_time"`
	MinTime         float64       `json:"min_time"`
	MaxTime         float64       `json:"max_time"`
	CreatedAt       time.Time     `json:"-"`
	RequestStats    []RequestStat `json:"request_stats,omitempty"`
	History         []HistoryData `json:"history,omitempty"`
	HasReport       bool          `gorm:"-" json:"has_report"`
	SLAPassed       int           `json:"sla_passed"`
	SLAFailed       int           `json:"sla_failed"`
}

func (Run) TableName() string {
	return "runs"
}

type CreateRunRequest struct {
	Name        string                   `json:"name"`
	Kind        string                   `json:"kind"`
	TargetURL   string                   `json:"target_url"`
	LoadProfile string                   `json:"load_profile"`
	LoadShape   LoadShapeRequest         `json:"load_shape"`
	Routes      []RouteDefinitionRequest `json:"routes"`
}

type LoadShapeRequest struct {
	Workers         int `json:"workers"`
	RampUpSeconds   int `json:"ramp_up_seconds"`
	DurationSeconds int `json:"duration_seconds"`
}

type RouteDefinitionRequest struct {
	Method          string                      `json:"method"`
	Path            string                      `json:"path"`
	Scheme          *string                     `json:"scheme,omitempty"`
	HTTPVersion     *string                     `json:"http_version,omitempty"`
	Headers         map[string]any              `json:"headers,omitempty"`
	QueryParams     map[string]any              `json:"query_params,omitempty"`
	BodyPayload     map[string]any              `json:"body_payload,omitempty"`
	Weight          int                         `json:"weight"`
	SuccessCriteria RouteSuccessCriteriaRequest `json:"success_criteria"`
}

type RouteSuccessCriteriaRequest struct {
	ExpectedStatusCode int `json:"expected_status_code"`
	P95LatencyMS       int `json:"p95_latency_ms"`
}

type RequestStat struct {
	ID          uint    `gorm:"primaryKey" json:"id"`
	RunID       uint    `gorm:"index;not null" json:"run_id"`
	Type        string  `json:"type"`
	Name        string  `json:"name"`
	Requests    int     `json:"requests"`
	Failures    int     `json:"failures"`
	Median      float64 `json:"median"`
	Avg         float64 `json:"avg"`
	Min         float64 `json:"min"`
	Max         float64 `json:"max"`
	ContentSize float64 `json:"content_size"`
	ReqPerSec   float64 `json:"req_per_sec"`
	FailPerSec  float64 `json:"fail_per_sec"`
	P50         float64 `json:"p50"`
	P66         float64 `json:"p66"`
	P75         float64 `json:"p75"`
	P80         float64 `json:"p80"`
	P90         float64 `json:"p90"`
	P95         float64 `json:"p95"`
	P98         float64 `json:"p98"`
	P99         float64 `json:"p99"`
	P999        float64 `json:"p999"`
	P9999       float64 `json:"p9999"`
	P100        float64 `json:"p100"`
}

func (RequestStat) TableName() string {
	return "request_stats"
}

type HistoryData struct {
	ID             uint    `gorm:"primaryKey" json:"id"`
	RunID          uint    `gorm:"index;not null" json:"run_id"`
	Timestamp      int     `gorm:"index;not null" json:"timestamp"`
	UserCount      int     `json:"user_count"`
	ReqPerSec      float64 `json:"req_per_sec"`
	FailuresPerSec float64 `json:"failures_per_sec"`
	Median         float64 `json:"median"`
	Avg            float64 `json:"avg"`
	Min            float64 `json:"min"`
	Max            float64 `json:"max"`
	P50            float64 `json:"p50"`
	P75            float64 `json:"p75"`
	P95            float64 `json:"p95"`
	P99            float64 `json:"p99"`
}

func (HistoryData) TableName() string {
	return "history_data"
}
