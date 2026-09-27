package project

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidationError_Error_ReturnsDetail(t *testing.T) {
	err := ValidationError{Detail: "iid is required"}
	assert.Equal(t, "iid is required", err.Error())
}

func TestValidationError_EmptyDetail(t *testing.T) {
	err := ValidationError{}
	assert.Equal(t, "", err.Error())
}

func TestErrNotFound_Message(t *testing.T) {
	assert.EqualError(t, ErrNotFound, "project not found")
}

func TestErrServiceNotFound_Message(t *testing.T) {
	assert.EqualError(t, ErrServiceNotFound, "service not found")
}

func TestSentinelErrors_AreDistinct(t *testing.T) {
	assert.NotEqual(t, ErrNotFound, ErrServiceNotFound)
}
