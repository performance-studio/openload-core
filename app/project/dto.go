package project

// Request/response DTOs for the project application use case.
// These are decoupled from domain entities and HTTP concerns.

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
