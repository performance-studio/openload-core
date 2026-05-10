package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	domdataset "openload-backend/internal/domain/dataset"
)

// maxRowsJSONBytes caps the size of the rows blob we will unmarshal into memory.
// Rows are stored as a single JSON column; 100 MB is generous but prevents OOM on
// corrupted or maliciously crafted payloads.
const maxRowsJSONBytes = 100 * 1024 * 1024

func (uc *UseCase) GetRows(ctx context.Context, datasetID string, req *RowsRequest) (*RowsResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	if len(ds.RowsJSON) > maxRowsJSONBytes {
		return nil, fmt.Errorf("dataset rows blob exceeds maximum size (%d MB)", maxRowsJSONBytes/1024/1024)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(ds.RowsJSON), &rows); err != nil {
		return nil, fmt.Errorf("dataset rows data is corrupt: %w", err)
	}

	total := len(rows)
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 100
	}

	page := req.Page
	if page < 1 {
		page = 1
	}

	start := (page - 1) * pageSize
	end := start + pageSize
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}

	return &RowsResponse{
		DatasetID: ds.DatasetID,
		Rows:      rows[start:end],
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
	}, nil
}

// unmarshalRoutes returns mainRoutes, preRoutes, postRoutes, extractors from a dataset entity.
// Returns ErrCorruptData if the mandatory routes or extractors JSON cannot be parsed.
func (uc *UseCase) unmarshalRoutes(ds *domdataset.Dataset) (main, pre, post []map[string]interface{}, extractors []DatasetExtractorRequest, err error) {
	if err = json.Unmarshal([]byte(ds.RoutesJSON), &main); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("%w: routes: %v", domdataset.ErrCorruptData, err)
	}
	if err = json.Unmarshal([]byte(ds.ExtractorsJSON), &extractors); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("%w: extractors: %v", domdataset.ErrCorruptData, err)
	}
	if ds.PreRoutesJSON != "" && ds.PreRoutesJSON != "null" {
		if err = json.Unmarshal([]byte(ds.PreRoutesJSON), &pre); err != nil {
			log.Printf("dataset %s: failed to unmarshal pre-routes (non-fatal): %v", ds.DatasetID, err)
			pre = nil
		}
	}
	if ds.PostRoutesJSON != "" && ds.PostRoutesJSON != "null" {
		if err = json.Unmarshal([]byte(ds.PostRoutesJSON), &post); err != nil {
			log.Printf("dataset %s: failed to unmarshal post-routes (non-fatal): %v", ds.DatasetID, err)
			post = nil
		}
	}
	if main == nil {
		main = []map[string]interface{}{}
	}
	if pre == nil {
		pre = []map[string]interface{}{}
	}
	if post == nil {
		post = []map[string]interface{}{}
	}
	return main, pre, post, extractors, nil
}

// runPreRoutes executes pre-routes once, accumulating extracted values into a session vars map.
func (uc *UseCase) runPreRoutes(ctx context.Context, targetURL string, preRoutes []map[string]interface{}) (map[string]string, error) {
	sessionVars := map[string]string{}
	for _, raw := range preRoutes {
		route := toDatasetRoute(raw)
		body, err := uc.makeHTTPRequest(ctx, uc.httpClient, targetURL, route, sessionVars)
		if err != nil {
			return nil, fmt.Errorf("pre-route failed: %w", err)
		}
		for k, v := range uc.extractRouteVars(body, route) {
			sessionVars[k] = v
		}
	}
	return sessionVars, nil
}

func (uc *UseCase) executeRepeatMode(ctx context.Context, targetURL string, preRoutes, mainRoutes, postRoutes []map[string]interface{}, extractors []DatasetExtractorRequest, count int) ([]map[string]any, error) {
	sessionVars, err := uc.runPreRoutes(ctx, targetURL, preRoutes)
	if err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, count)
	for i := 0; i < count; i++ {
		iterVars := make(map[string]string, len(sessionVars))
		for k, v := range sessionVars {
			iterVars[k] = v
		}

		row := map[string]any{}
		for _, raw := range mainRoutes {
			route := toDatasetRoute(raw)
			body, err := uc.makeHTTPRequest(ctx, uc.httpClient, targetURL, route, iterVars)
			if err != nil {
				return nil, err
			}
			for k, v := range uc.extractRouteVars(body, route) {
				iterVars[k] = v
			}
			for _, ext := range extractors {
				row[ext.Column] = uc.extract(body, ext)
			}
		}
		rows = append(rows, row)

		// Post-routes run per iteration; errors are intentionally non-fatal.
		for _, raw := range postRoutes {
			route := toDatasetRoute(raw)
			if _, err := uc.makeHTTPRequest(ctx, uc.httpClient, targetURL, route, iterVars); err != nil {
				log.Printf("post-route failed (non-fatal): %v", err)
			}
		}
	}

	return rows, nil
}

func (uc *UseCase) executeBatchMode(ctx context.Context, targetURL string, preRoutes, mainRoutes, postRoutes []map[string]interface{}, extractors []DatasetExtractorRequest, arrayPath string) ([]map[string]any, error) {
	if len(mainRoutes) == 0 {
		return nil, fmt.Errorf("no routes configured")
	}

	sessionVars, err := uc.runPreRoutes(ctx, targetURL, preRoutes)
	if err != nil {
		return nil, err
	}

	// Execute all main routes sequentially; the last response is the array source.
	var body string
	for _, raw := range mainRoutes {
		route := toDatasetRoute(raw)
		body, err = uc.makeHTTPRequest(ctx, uc.httpClient, targetURL, route, sessionVars)
		if err != nil {
			return nil, err
		}
		for k, v := range uc.extractRouteVars(body, route) {
			sessionVars[k] = v
		}
	}

	var data interface{}
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return nil, err
	}

	arrayData := uc.getJSONPathArray(data, arrayPath)
	if len(arrayData) == 0 {
		snippet := body
		if len(snippet) > 200 {
			snippet = snippet[:200] + "..."
		}
		log.Printf("batch mode: array path %q returned 0 items; response snippet: %s", arrayPath, snippet)
	}
	rows := make([]map[string]any, 0, len(arrayData))

	for _, item := range arrayData {
		if itemMap, ok := item.(map[string]interface{}); ok {
			row := map[string]any{}
			itemBody, err := json.Marshal(itemMap)
			if err != nil {
				continue
			}
			for _, ext := range extractors {
				row[ext.Column] = uc.extract(string(itemBody), ext)
			}
			rows = append(rows, row)
		}
	}

	return rows, nil
}
