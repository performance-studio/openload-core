package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"

	domanalytics "openload-backend/internal/domain/analytics"
	domdataset "openload-backend/internal/domain/dataset"
	domproj "openload-backend/internal/domain/project"
	domscheduled "openload-backend/internal/domain/scheduled"
	domseq "openload-backend/internal/domain/sequence"
)

// Compile-time interface checks: the assignments below fail to build if any
// concrete repository no longer satisfies its domain interface.
var (
	_ domproj.Repository      = (*ProjectRepository)(nil)
	_ domdataset.Repository   = NewDatasetRepository(nil)
	_ domseq.Repository       = NewSequenceRepository(nil)
	_ domscheduled.Repository = (*ScheduledRunRepository)(nil)
	_ domanalytics.Repository = (*AnalyticsRepository)(nil)
)

func TestProjectRepository_NotNil(t *testing.T) {
	assert.NotNil(t, NewProjectRepository(nil))
}

func TestDatasetRepository_NotNil(t *testing.T) {
	assert.NotNil(t, NewDatasetRepository(nil))
}

func TestSequenceRepository_NotNil(t *testing.T) {
	assert.NotNil(t, NewSequenceRepository(nil))
}

func TestScheduledRunRepository_NotNil(t *testing.T) {
	assert.NotNil(t, NewScheduledRunRepository(nil))
}

func TestAnalyticsRepository_NotNil(t *testing.T) {
	assert.NotNil(t, NewAnalyticsRepository(nil))
}
