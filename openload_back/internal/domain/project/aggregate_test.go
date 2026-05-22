package project

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProject_TableName(t *testing.T) {
	p := Project{}
	assert.Equal(t, "projects", p.TableName())
}

func TestProject_Fields(t *testing.T) {
	now := time.Now()
	p := Project{
		ID:          1,
		IID:         "proj1",
		Name:        "My Project",
		Description: "A test project",
		MetaJSON:    `{"env":"test"}`,
		Meta:        map[string]string{"env": "test"},
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	assert.Equal(t, uint(1), p.ID)
	assert.Equal(t, "proj1", p.IID)
	assert.Equal(t, "My Project", p.Name)
	assert.Equal(t, "A test project", p.Description)
	assert.NotEmpty(t, p.MetaJSON)
}

func TestProject_WithServices(t *testing.T) {
	p := Project{
		ID:   1,
		IID:  "proj1",
		Name: "P1",
		Services: []Service{
			{ID: 10, IID: "svc1", Name: "Service 1"},
			{ID: 11, IID: "svc2", Name: "Service 2"},
		},
	}

	assert.Len(t, p.Services, 2)
	assert.Equal(t, "svc1", p.Services[0].IID)
}

func TestService_TableName(t *testing.T) {
	s := Service{}
	assert.Equal(t, "services", s.TableName())
}

func TestService_Fields(t *testing.T) {
	now := time.Now()
	s := Service{
		ID:              1,
		ProjectID:       10,
		IID:             "svc1",
		Name:            "My Service",
		Description:     "A test service",
		Protocol:        "http",
		HTTPBaseURL:     "http://localhost:8080",
		GRPCBaseURL:     "localhost:50051",
		HTTPURLsJSON:    `[{"method":"GET","path":"/"}]`,
		GRPCMethodsJSON: `[]`,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	assert.Equal(t, uint(1), s.ID)
	assert.Equal(t, uint(10), s.ProjectID)
	assert.Equal(t, "svc1", s.IID)
	assert.Equal(t, "http", s.Protocol)
}

func TestService_WithHTTPURLs(t *testing.T) {
	urls := []any{
		map[string]string{"method": "GET", "path": "/health"},
		map[string]string{"method": "POST", "path": "/data"},
	}
	s := Service{
		IID:      "svc1",
		HTTPURLs: urls,
	}

	assert.Len(t, s.HTTPURLs, 2)
}

func TestService_WithGRPCMethods(t *testing.T) {
	methods := []any{
		map[string]string{"name": "GetUser", "description": "Get user"},
	}
	s := Service{
		IID:         "svc1",
		GRPCMethods: methods,
	}

	assert.Len(t, s.GRPCMethods, 1)
}

func TestValidationError_Implements_Error_Interface(t *testing.T) {
	var _ error = ValidationError{Detail: "test"}
}

func TestValidationError_NilError(t *testing.T) {
	var ve *ValidationError
	assert.Nil(t, ve)
}

func TestProject_EmptyMeta(t *testing.T) {
	p := Project{ID: 1, IID: "p1", Name: "P1"}
	assert.Nil(t, p.Meta)
	assert.Empty(t, p.MetaJSON)
}

func TestService_EmptyURLs(t *testing.T) {
	s := Service{ID: 1, IID: "s1", Name: "S1"}
	assert.Nil(t, s.HTTPURLs)
	assert.Nil(t, s.GRPCMethods)
}
