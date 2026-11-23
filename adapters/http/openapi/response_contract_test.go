package openapi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/require"

	appanalytics "openload-backend/app/analytics"
	appds "openload-backend/app/dataset"
	appscheduled "openload-backend/app/scheduled"
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"
)

func assertDTOConforms(t *testing.T, schemaName string, dto any) {
	t.Helper()
	document, err := openapi3.NewLoader().LoadFromFile("spec/openapi.yaml")
	require.NoError(t, err)
	schemaRef, ok := document.Components.Schemas[schemaName]
	require.True(t, ok, "missing schema %s", schemaName)

	data, err := json.Marshal(dto)
	require.NoError(t, err)
	var value any
	require.NoError(t, json.Unmarshal(data, &value))
	require.NoError(t, schemaRef.Value.VisitJSON(value), "%s does not conform: %s", schemaName, data)
}

func TestRunResponseConformsToContract(t *testing.T) {
	assertDTOConforms(t, "Run", domanalytics.Run{
		Status:       domanalytics.RunStatusQueued,
		RequestStats: []domanalytics.RequestStat{{}},
		History:      []domanalytics.HistoryData{{}},
	})
}

func TestRunProgressResponseConformsToContract(t *testing.T) {
	assertDTOConforms(t, "RunProgressResponse", appanalytics.RunProgressResponse{
		History:     []domexec.HistorySnapshotPoint{{}},
		Routes:      []domexec.RouteSnapshotStat{{}},
		ErrorEvents: []domexec.ErrorEvent{{}},
		SubRunProgress: []appanalytics.SubRunProgressItem{{
			History:     []domexec.HistorySnapshotPoint{{}},
			Routes:      []domexec.RouteSnapshotStat{{}},
			ErrorEvents: []domexec.ErrorEvent{{}},
		}},
	})
}

func TestScheduledRunResponseConformsToContract(t *testing.T) {
	assertDTOConforms(t, "ScheduledRun", appscheduled.ScheduledRunResponse{})
}

func TestDatasetResponseConformsToContract(t *testing.T) {
	assertDTOConforms(t, "Dataset", appds.DatasetResponse{
		Routes:      []map[string]any{{"method": "GET", "path": "/health"}},
		PreRoutes:   []map[string]any{},
		PostRoutes:  []map[string]any{},
		Extractors:  []appds.DatasetExtractorRequest{},
		Columns:     []string{},
		SampleRows:  []map[string]any{},
		RepeatCount: 1,
		Status:      "completed",
		Version:     1,
		CreatedAt:   "2026-01-01T00:00:00Z",
		UpdatedAt:   "2026-01-01T00:00:00Z",
	})
}

func TestErrorResponseConformsToContract(t *testing.T) {
	assertDTOConforms(t, "ErrorResponse", map[string]string{"detail": "Run not found"})
}

func TestContractDocumentIsValid(t *testing.T) {
	document, err := openapi3.NewLoader().LoadFromFile("spec/openapi.yaml")
	require.NoError(t, err)
	require.NoError(t, document.Validate(context.Background()))
}
