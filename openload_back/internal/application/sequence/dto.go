package sequence

import (
	"openload-backend/internal/domain/sequence"
)

// CreateSequenceRequest is the request payload for creating a sequence.
type CreateSequenceRequest struct {
	Name           string             `json:"name"`
	Steps          []sequence.Step    `json:"steps"`
	ProjectIID     string             `json:"project_iid,omitempty"`
	ServiceIID     string             `json:"service_iid,omitempty"`
}

// UpdateSequenceRequest is the request payload for updating a sequence.
type UpdateSequenceRequest struct {
	Name           string             `json:"name"`
	Steps          []sequence.Step    `json:"steps"`
	ProjectIID     string             `json:"project_iid,omitempty"`
	ServiceIID     string             `json:"service_iid,omitempty"`
}

// ListSequencesRequest captures filter parameters for listing sequences.
type ListSequencesRequest struct {
	ProjectIID string `query:"project_iid,omitempty"`
	ServiceIID string `query:"service_iid,omitempty"`
	Limit      int    `query:"limit" default:"50"`
	Offset     int    `query:"offset" default:"0"`
}

// SequenceResponse is the response format for a sequence.
type SequenceResponse struct {
	SequenceID string          `json:"sequence_id"`
	Name       string          `json:"name"`
	Steps      []sequence.Step `json:"steps"`
	ProjectIID string          `json:"project_iid,omitempty"`
	ServiceIID string          `json:"service_iid,omitempty"`
	CreatedAt  string          `json:"created_at"`
	UpdatedAt  string          `json:"updated_at"`
}
