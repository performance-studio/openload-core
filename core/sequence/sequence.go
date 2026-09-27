package sequence

import (
	"fmt"
	"time"
)

// Sequence represents an ordered workflow of HTTP steps.
type Sequence struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	SequenceID  string     `gorm:"uniqueIndex;not null" json:"sequence_id"`
	Name        string     `gorm:"not null" json:"name"`
	StepsJSON   string     `gorm:"type:text" json:"steps_json,omitempty"`
	ProjectID   *uint      `gorm:"index" json:"-"`
	ServiceID   *uint      `gorm:"index" json:"-"`
	ProjectIID  string     `gorm:"-" json:"project_iid,omitempty"`
	ServiceIID  string     `gorm:"-" json:"service_iid,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `gorm:"softDelete" json:"-"`
}

func (Sequence) TableName() string { return "sequences" }

// GenerateSequenceID creates a unique sequence ID.
func GenerateSequenceID() string {
	return fmt.Sprintf("seq_%d_%d", time.Now().Unix(), time.Now().Nanosecond())
}

// Step represents one HTTP request within a sequence.
type Step struct {
	Order       int                 `json:"order"`
	Name        string              `json:"name"`
	Role        string              `json:"role"` // "setup" | "measure" | "teardown"
	Method      string              `json:"method"`
	Path        string              `json:"path"`
	Headers     map[string]any      `json:"headers"`
	Body        map[string]any      `json:"body"`
	Extractors  []Extractor         `json:"extractors"`
	Injections  []Injection         `json:"injections"`
	SLA         map[string]any      `json:"sla"`
}

// Extractor pulls a value from a response and stores it in a variable.
type Extractor struct {
	Source  string `json:"source"`  // "body" | "header" | "status"
	Rule    string `json:"rule"`    // JSONPath or regex
	VarName string `json:"var_name"`
}

// Injection injects a variable value into a request.
type Injection struct {
	Into    string `json:"into"`     // "path" | "header" | "body"
	Key     string `json:"key"`      // header name, body key, or path placeholder
	VarName string `json:"var_name"`
}
