package analytics

import (
	"math"
	"time"
)

const (
	RunStatusQueued              = "QUEUED"
	RunStatusRunning             = "RUNNING"
	RunStatusFailed              = "FAILED"
	RunStatusCompleted           = "COMPLETED"
	RunStatusStopped             = "STOPPED"
	RunStatusCompletedWithErrors = "COMPLETED_WITH_ERRORS"
)

// MaxDescriptionLength bounds the optional run description field (characters).
const MaxDescriptionLength = 512

type Run struct {
	ID              uint          `gorm:"primaryKey" json:"id"`
	RunID           string        `gorm:"uniqueIndex;not null" json:"run_id"`
	Name            string        `gorm:"not null" json:"name"`
	Description     string        `gorm:"type:text" json:"description,omitempty"`
	Status          string        `gorm:"not null;default:QUEUED" json:"status"`
	Kind            string        `json:"kind,omitempty"`
	TargetURL       string        `json:"target_url,omitempty"`
	LoadProfile     string        `json:"load_profile,omitempty"`
	LoadMode        string        `json:"load_mode,omitempty"`
	LoadValue       int           `gorm:"column:workers" json:"load_value,omitempty"`
	RampUpSeconds   int           `json:"ramp_up_seconds,omitempty"`
	DurationSeconds int           `json:"duration_seconds,omitempty"`
	ConfigJSON      string        `gorm:"type:text" json:"config_json,omitempty"`
	TotalRequests   int           `json:"total_requests"`
	Failures        int           `json:"failures"`
	MedianTime      float64       `json:"median_time"`
	AvgTime         float64       `json:"avg_time"`
	MinTime         float64       `json:"min_time"`
	MaxTime         float64       `json:"max_time"`
	CreatedAt       time.Time     `json:"created_at"`
	StartedAt       *time.Time    `json:"started_at,omitempty"`
	EndedAt         *time.Time    `json:"ended_at,omitempty"`
	ProjectID       *uint         `gorm:"index;constraint:OnDelete:CASCADE" json:"-"`
	ServiceID       *uint         `gorm:"index;constraint:OnDelete:CASCADE" json:"-"`
	ProjectIID      string        `gorm:"-" json:"project_iid,omitempty"`
	ServiceIID      string        `gorm:"-" json:"service_iid,omitempty"`
	ScheduledRunID  *string       `gorm:"index" json:"scheduled_run_id,omitempty"`
	ClientRequestID *string       `gorm:"uniqueIndex" json:"client_request_id,omitempty"`
	RequestStats    []RequestStat `json:"request_stats,omitempty"`
	History         []HistoryData `json:"history,omitempty"`
	HasReport       bool          `gorm:"-" json:"has_report"`
	SLAPassed       int           `json:"sla_passed"`
	SLAFailed       int           `json:"sla_failed"`
	ArchivedAt      *time.Time    `json:"archived_at,omitempty"`
}

func (Run) TableName() string { return "runs" }

// RoundTimeValues rounds all time values to 2 decimal places
func (r *Run) RoundTimeValues() {
	r.MedianTime = math.Round(r.MedianTime*100) / 100
	r.AvgTime = math.Round(r.AvgTime*100) / 100
	r.MinTime = math.Round(r.MinTime*100) / 100
	r.MaxTime = math.Round(r.MaxTime*100) / 100
}

type RequestStat struct {
	ID             uint    `gorm:"primaryKey" json:"id"`
	RunID          uint    `gorm:"index;not null" json:"run_id"`
	Type           string  `json:"type"`
	Name           string  `json:"name"`
	ScenarioRole   string  `gorm:"default:''" json:"scenario_role"`
	Requests       int     `json:"requests"`
	Failures       int     `json:"failures"`
	HandshakeCount int     `json:"handshake_count"`
	MessageCount   int     `json:"message_count"`
	Median         float64 `json:"median"`
	Avg            float64 `json:"avg"`
	Min            float64 `json:"min"`
	Max            float64 `json:"max"`
	ContentSize    float64 `json:"content_size"`
	ReqPerSec      float64 `json:"req_per_sec"`
	FailPerSec     float64 `json:"fail_per_sec"`
	P50            float64 `json:"p50"`
	P66            float64 `json:"p66"`
	P75            float64 `json:"p75"`
	P80            float64 `json:"p80"`
	P90            float64 `json:"p90"`
	P95            float64 `json:"p95"`
	P98            float64 `json:"p98"`
	P99            float64 `json:"p99"`
	P999           float64 `json:"p999"`
	P9999          float64 `json:"p9999"`
	P100           float64 `json:"p100"`
	// Separate pass (successful) and fail (failed) percentiles
	PassP50          float64 `json:"pass_p50"`
	PassP75          float64 `json:"pass_p75"`
	PassP95          float64 `json:"pass_p95"`
	PassP99          float64 `json:"pass_p99"`
	FailP50          float64 `json:"fail_p50"`
	FailP75          float64 `json:"fail_p75"`
	FailP95          float64 `json:"fail_p95"`
	FailP99          float64 `json:"fail_p99"`
	HandshakeAvg     float64 `json:"handshake_avg"`
	HandshakeP50     float64 `json:"handshake_p50"`
	HandshakeP75     float64 `json:"handshake_p75"`
	HandshakeP95     float64 `json:"handshake_p95"`
	HandshakeP99     float64 `json:"handshake_p99"`
	HandshakePassP50 float64 `json:"handshake_pass_p50"`
	HandshakePassP75 float64 `json:"handshake_pass_p75"`
	HandshakePassP95 float64 `json:"handshake_pass_p95"`
	HandshakePassP99 float64 `json:"handshake_pass_p99"`
	HandshakeFailP50 float64 `json:"handshake_fail_p50"`
	HandshakeFailP75 float64 `json:"handshake_fail_p75"`
	HandshakeFailP95 float64 `json:"handshake_fail_p95"`
	HandshakeFailP99 float64 `json:"handshake_fail_p99"`
	MessageAvg       float64 `json:"message_avg"`
	MessageP50       float64 `json:"message_p50"`
	MessageP75       float64 `json:"message_p75"`
	MessageP95       float64 `json:"message_p95"`
	MessageP99       float64 `json:"message_p99"`
	MessagePassP50   float64 `json:"message_pass_p50"`
	MessagePassP75   float64 `json:"message_pass_p75"`
	MessagePassP95   float64 `json:"message_pass_p95"`
	MessagePassP99   float64 `json:"message_pass_p99"`
	MessageFailP50   float64 `json:"message_fail_p50"`
	MessageFailP75   float64 `json:"message_fail_p75"`
	MessageFailP95   float64 `json:"message_fail_p95"`
	MessageFailP99   float64 `json:"message_fail_p99"`
}

func (RequestStat) TableName() string { return "request_stats" }

type HistoryData struct {
	ID               uint    `gorm:"primaryKey" json:"id"`
	RunID            uint    `gorm:"index;not null" json:"run_id"`
	Timestamp        int     `gorm:"index;not null" json:"timestamp"`
	UserCount        int     `json:"user_count"`
	ReqPerSec        float64 `json:"req_per_sec"`
	FailuresPerSec   float64 `json:"failures_per_sec"`
	Median           float64 `json:"median"`
	Avg              float64 `json:"avg"`
	Min              float64 `json:"min"`
	Max              float64 `json:"max"`
	P50              float64 `json:"p50"`
	P75              float64 `json:"p75"`
	P95              float64 `json:"p95"`
	P99              float64 `json:"p99"`
	PassP50          float64 `json:"pass_p50"`
	PassP75          float64 `json:"pass_p75"`
	PassP95          float64 `json:"pass_p95"`
	PassP99          float64 `json:"pass_p99"`
	FailP50          float64 `json:"fail_p50"`
	FailP75          float64 `json:"fail_p75"`
	FailP95          float64 `json:"fail_p95"`
	FailP99          float64 `json:"fail_p99"`
	HandshakeP50     float64 `json:"handshake_p50"`
	HandshakeP75     float64 `json:"handshake_p75"`
	HandshakeP95     float64 `json:"handshake_p95"`
	HandshakeP99     float64 `json:"handshake_p99"`
	HandshakePassP50 float64 `json:"handshake_pass_p50"`
	HandshakePassP75 float64 `json:"handshake_pass_p75"`
	HandshakePassP95 float64 `json:"handshake_pass_p95"`
	HandshakePassP99 float64 `json:"handshake_pass_p99"`
	HandshakeFailP50 float64 `json:"handshake_fail_p50"`
	HandshakeFailP75 float64 `json:"handshake_fail_p75"`
	HandshakeFailP95 float64 `json:"handshake_fail_p95"`
	HandshakeFailP99 float64 `json:"handshake_fail_p99"`
	MessageP50       float64 `json:"message_p50"`
	MessageP75       float64 `json:"message_p75"`
	MessageP95       float64 `json:"message_p95"`
	MessageP99       float64 `json:"message_p99"`
	MessagePassP50   float64 `json:"message_pass_p50"`
	MessagePassP75   float64 `json:"message_pass_p75"`
	MessagePassP95   float64 `json:"message_pass_p95"`
	MessagePassP99   float64 `json:"message_pass_p99"`
	MessageFailP50   float64 `json:"message_fail_p50"`
	MessageFailP75   float64 `json:"message_fail_p75"`
	MessageFailP95   float64 `json:"message_fail_p95"`
	MessageFailP99   float64 `json:"message_fail_p99"`
	ScheduledRunID   *string `json:"scheduled_run_id,omitempty"`
}

func (HistoryData) TableName() string { return "history_data" }

// ErrorEvent captures a single failed request, stored in ClickHouse.
type ErrorEvent struct {
	RunID           string  `json:"run_id"`
	Timestamp       float64 `json:"timestamp"`
	RouteMethod     string  `json:"route_method"`
	RoutePath       string  `json:"route_path"`
	StatusCode      int     `json:"status_code"`
	ResponseTimeMS  float64 `json:"response_time_ms"`
	RequestHeaders  string  `json:"request_headers,omitempty"`
	QueryParams     string  `json:"query_params,omitempty"`
	RequestBody     string  `json:"request_body,omitempty"`
	ResponseBody    string  `json:"response_body,omitempty"`
	ResponseHeaders string  `json:"response_headers,omitempty"`
}
