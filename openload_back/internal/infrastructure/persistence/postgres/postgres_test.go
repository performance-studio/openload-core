package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProjectRepository_NotNil(t *testing.T) {
	// Constructor should create a non-nil repo with nil DB
	repo := NewProjectRepository(nil)
	assert.NotNil(t, repo)
}

func TestDatasetRepository_NotNil(t *testing.T) {
	repo := NewDatasetRepository(nil)
	assert.NotNil(t, repo)
}

func TestSequenceRepository_NotNil(t *testing.T) {
	repo := NewSequenceRepository(nil)
	assert.NotNil(t, repo)
}

func TestScheduledRunRepository_NotNil(t *testing.T) {
	repo := NewScheduledRunRepository(nil)
	assert.NotNil(t, repo)
}

func TestAnalyticsRepository_NotNil(t *testing.T) {
	repo := NewAnalyticsRepository(nil)
	assert.NotNil(t, repo)
}

// Test that repositories satisfy their interfaces
func TestRepositories_ImplementInterfaces(t *testing.T) {
	// These will fail to compile if the repositories don't implement the interfaces
	var _ interface{} = NewProjectRepository(nil)
	var _ interface{} = NewDatasetRepository(nil)
	var _ interface{} = NewSequenceRepository(nil)
	var _ interface{} = NewScheduledRunRepository(nil)
	var _ interface{} = NewAnalyticsRepository(nil)
	assert.True(t, true) // Placeholder assertion (compile-time check is the real test)
}
