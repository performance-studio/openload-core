package dataset

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDatasetStatusConstants(t *testing.T) {
	assert.Equal(t, "draft", StatusDraft)
	assert.Equal(t, "running", StatusRunning)
	assert.Equal(t, "completed", StatusCompleted)
	assert.Equal(t, "failed", StatusFailed)
}

func TestDatasetSentinelErrors_NotNilAndHaveMessage(t *testing.T) {
	errs := []error{
		ErrDatasetNotFound,
		ErrInvalidName,
		ErrInvalidRoutes,
		ErrTooManyRoutes,
		ErrInvalidExtractors,
		ErrTooManyExtractors,
		ErrInvalidTargetURL,
		ErrInvalidRegex,
		ErrRepeatCountOutOfRange,
		ErrInvalidBatchArrayPath,
		ErrDatasetNotReady,
		ErrDuplicateID,
		ErrCorruptData,
		ErrInvalidRetentionDays,
	}
	for _, err := range errs {
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Error())
	}
}

func TestGenerateDatasetID_HasPrefix(t *testing.T) {
	id := GenerateDatasetID()
	assert.True(t, strings.HasPrefix(id, "ds_"), "expected ds_ prefix, got %q", id)
}

func TestGenerateDatasetID_IsUnique(t *testing.T) {
	ids := make(map[string]struct{})
	for i := 0; i < 10; i++ {
		id := GenerateDatasetID()
		ids[id] = struct{}{}
	}
	assert.Greater(t, len(ids), 1, "expected unique IDs across calls")
}

func TestGenerateDatasetID_ReasonableLength(t *testing.T) {
	id := GenerateDatasetID()
	assert.Greater(t, len(id), 5)
}
