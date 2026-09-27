package scheduled

import (
	"fmt"
	"time"
)

// ScheduledRun represents a scheduled load test that runs on a cron schedule.
type ScheduledRun struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	ScheduledRunID  string     `gorm:"uniqueIndex;not null" json:"scheduled_run_id"`
	Name            string     `gorm:"not null" json:"name"`
	Kind            string     `json:"kind,omitempty"`
	TargetURL       string     `json:"target_url,omitempty"`
	LoadProfile     string     `json:"load_profile,omitempty"`
	LoadMode        string     `json:"load_mode,omitempty"`
	LoadValue       int        `gorm:"column:workers" json:"load_value,omitempty"`
	RampUpSeconds   int        `json:"ramp_up_seconds,omitempty"`
	DurationSeconds int        `json:"duration_seconds,omitempty"`
	ConfigJSON      string     `gorm:"type:text" json:"config_json,omitempty"`
	CronExpression  string     `gorm:"not null" json:"cron_expression"`
	IsActive        bool       `gorm:"not null;default:true" json:"is_active"`
	ProjectID       *uint      `gorm:"index" json:"-"`
	ServiceID       *uint      `gorm:"index" json:"-"`
	ProjectIID      string     `gorm:"-" json:"project_iid,omitempty"`
	ServiceIID      string     `gorm:"-" json:"service_iid,omitempty"`
	LastRunAt       *time.Time `json:"last_run_at,omitempty"`
	NextRunAt       *time.Time `json:"next_run_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `gorm:"softDelete" json:"-"`
}

func (ScheduledRun) TableName() string { return "scheduled_runs" }

// GenerateScheduledRunID creates a unique scheduled run ID.
func GenerateScheduledRunID() string {
	return fmt.Sprintf("sched_%d_%d", time.Now().Unix(), time.Now().Nanosecond())
}
