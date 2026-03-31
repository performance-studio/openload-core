package entity

import "time"

type Project struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	IID         string    `gorm:"column:iid;uniqueIndex;not null" json:"iid"`
	Name        string    `gorm:"not null" json:"name"`
	Description string    `json:"description,omitempty"`
	MetaJSON    string    `gorm:"type:text" json:"-"`
	Meta        any       `gorm:"-" json:"meta,omitempty"`
	Services    []Service `gorm:"foreignKey:ProjectID;constraint:OnDelete:CASCADE" json:"services,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Project) TableName() string { return "projects" }

type Service struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ProjectID       uint      `gorm:"column:project_id;not null;index" json:"project_id"`
	IID             string    `gorm:"column:iid;not null" json:"iid"`
	Name            string    `gorm:"not null" json:"name"`
	Description     string    `json:"description,omitempty"`
	Protocol        string    `gorm:"not null;default:'http'" json:"protocol"`
	HTTPBaseURL     string    `gorm:"column:http_base_url" json:"http_base_url,omitempty"`
	GRPCBaseURL     string    `gorm:"column:grpc_base_url" json:"grpc_base_url,omitempty"`
	HTTPURLsJSON    string    `gorm:"column:http_urls_json;type:text" json:"-"`
	GRPCMethodsJSON string    `gorm:"column:grpc_methods_json;type:text" json:"-"`
	HTTPURLs        any       `gorm:"-" json:"http_urls,omitempty"`
	GRPCMethods     any       `gorm:"-" json:"grpc_methods,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (Service) TableName() string { return "services" }

type CreateProjectRequest struct {
	IID         string `json:"iid"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Meta        any    `json:"meta,omitempty"`
}

type UpdateProjectRequest struct {
	IID         string `json:"iid,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Meta        any    `json:"meta,omitempty"`
}

type CreateServiceRequest struct {
	IID         string               `json:"iid"`
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	Protocol    string               `json:"protocol"`
	HTTPBaseURL string               `json:"http_base_url,omitempty"`
	GRPCBaseURL string               `json:"grpc_base_url,omitempty"`
	HTTPURLs    []HTTPURLDefinition  `json:"http_urls,omitempty"`
	GRPCMethods []GRPCMethodDef      `json:"grpc_methods,omitempty"`
}

type UpdateServiceRequest struct {
	IID         string              `json:"iid,omitempty"`
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Protocol    string              `json:"protocol"`
	HTTPBaseURL string              `json:"http_base_url,omitempty"`
	GRPCBaseURL string              `json:"grpc_base_url,omitempty"`
	HTTPURLs    []HTTPURLDefinition `json:"http_urls,omitempty"`
	GRPCMethods []GRPCMethodDef     `json:"grpc_methods,omitempty"`
}

type HTTPURLDefinition struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Description string `json:"description,omitempty"`
}

type GRPCMethodDef struct {
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	RequestType  string `json:"request_type,omitempty"`
	ResponseType string `json:"response_type,omitempty"`
}
