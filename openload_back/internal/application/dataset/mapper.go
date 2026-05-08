package dataset

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"time"

	domdataset "openload-backend/internal/domain/dataset"
)

// entityToResponse maps a Dataset entity to its API response DTO.
// Mandatory JSON fields (routes, extractors, columns, rows) are required to be valid — a
// corrupt record returns ErrCorruptData so callers can surface a 422 instead of a silent
// zero-value response.  Pre/post routes are optional and tolerate unmarshal errors.
func (uc *UseCase) entityToResponse(ds *domdataset.Dataset) (*DatasetResponse, error) {
	var mainRoutes, preRoutes, postRoutes []map[string]interface{}
	var extractors []DatasetExtractorRequest
	var columns []string
	var rows []map[string]any

	if err := json.Unmarshal([]byte(ds.RoutesJSON), &mainRoutes); err != nil {
		return nil, fmt.Errorf("%w: %s routes: %v", domdataset.ErrCorruptData, ds.DatasetID, err)
	}
	if err := json.Unmarshal([]byte(ds.ExtractorsJSON), &extractors); err != nil {
		return nil, fmt.Errorf("%w: %s extractors: %v", domdataset.ErrCorruptData, ds.DatasetID, err)
	}
	if err := json.Unmarshal([]byte(ds.ColumnsJSON), &columns); err != nil {
		return nil, fmt.Errorf("%w: %s columns: %v", domdataset.ErrCorruptData, ds.DatasetID, err)
	}
	if err := json.Unmarshal([]byte(ds.RowsJSON), &rows); err != nil {
		return nil, fmt.Errorf("%w: %s rows: %v", domdataset.ErrCorruptData, ds.DatasetID, err)
	}
	// Pre/post routes are optional — log failures but continue.
	if ds.PreRoutesJSON != "" && ds.PreRoutesJSON != "null" {
		if err := json.Unmarshal([]byte(ds.PreRoutesJSON), &preRoutes); err != nil {
			log.Printf("dataset %s: entityToResponse: failed to unmarshal pre-routes (non-fatal): %v", ds.DatasetID, err)
			preRoutes = nil
		}
	}
	if ds.PostRoutesJSON != "" && ds.PostRoutesJSON != "null" {
		if err := json.Unmarshal([]byte(ds.PostRoutesJSON), &postRoutes); err != nil {
			log.Printf("dataset %s: entityToResponse: failed to unmarshal post-routes (non-fatal): %v", ds.DatasetID, err)
			postRoutes = nil
		}
	}

	if mainRoutes == nil {
		mainRoutes = []map[string]interface{}{}
	}
	if preRoutes == nil {
		preRoutes = []map[string]interface{}{}
	}
	if postRoutes == nil {
		postRoutes = []map[string]interface{}{}
	}
	if extractors == nil {
		extractors = []DatasetExtractorRequest{}
	}
	if columns == nil {
		columns = []string{}
	}

	sampleRows := rows
	if len(rows) > 5 {
		sampleRows = rows[:5]
	}
	if sampleRows == nil {
		sampleRows = []map[string]interface{}{}
	}

	return &DatasetResponse{
		DatasetID:      ds.DatasetID,
		Name:           ds.Name,
		Description:    ds.Description,
		TargetURL:      ds.TargetURL,
		Routes:         mainRoutes,
		PreRoutes:      preRoutes,
		PostRoutes:     postRoutes,
		Extractors:     extractors,
		CollectMode:    ds.CollectMode,
		RepeatCount:    ds.RepeatCount,
		BatchArrayPath: ds.BatchArrayPath,
		Columns:        columns,
		SampleRows:     sampleRows,
		RowCount:       ds.RowCount,
		Status:         ds.Status,
		ErrorMessage:   ds.ErrorMessage,
		Version:        ds.Version,
		Scope:          ds.Scope,
		Visibility:     ds.Visibility,
		RetentionDays:  ds.RetentionDays,
		ProjectIID:     ds.ProjectIID,
		ServiceIID:     ds.ServiceIID,
		CreatedAt:      ds.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      ds.UpdatedAt.Format(time.RFC3339),
	}, nil
}

// generateUUID returns a random UUID-shaped identifier for use as synthetic test data.
// math/rand is intentional — these values are not security tokens; use crypto/rand if
// you need cryptographic randomness.
func generateUUID() string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%08x%04x",
		rand.Uint32(),
		rand.Uint32()>>16,
		rand.Uint32()>>16,
		rand.Uint32()>>16,
		rand.Uint32(),
		rand.Uint32()>>16,
	)
}

func randomAlphaString(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}
