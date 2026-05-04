package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	domdataset "openload-backend/internal/domain/dataset"
	domproj "openload-backend/internal/domain/project"
)

const maxExecutionDuration = 10 * time.Minute
const maxResponseBodyBytes = 10 * 1024 * 1024 // 10 MB per response
const maxConcurrentExecutions = 5

// templateRegex compiled once; reused across all resolveTemplates calls.
var templateRegex = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// privateRanges lists CIDR blocks that must not be reachable from user-supplied URLs.
var privateRanges = func() []*net.IPNet {
	blocks := []string{
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
		"127.0.0.0/8", "169.254.0.0/16", "::1/128", "fc00::/7",
	}
	nets := make([]*net.IPNet, 0, len(blocks))
	for _, b := range blocks {
		_, n, _ := net.ParseCIDR(b)
		nets = append(nets, n)
	}
	return nets
}()

func isPrivateIP(ip net.IP) bool {
	for _, block := range privateRanges {
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

// isSafeURL resolves the target host and rejects private/loopback addresses (SSRF mitigation).
func isSafeURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	host := u.Hostname()
	addrs, err := net.LookupHost(host)
	if err != nil {
		return fmt.Errorf("DNS lookup failed for %q: %w", host, err)
	}
	for _, addr := range addrs {
		ip := net.ParseIP(addr)
		if ip == nil {
			continue
		}
		if isPrivateIP(ip) {
			return fmt.Errorf("requests to private/loopback addresses are not allowed")
		}
	}
	return nil
}

type UseCase struct {
	repo         domdataset.Repository
	projectRepo  domproj.Repository
	httpClient   *http.Client
	regexCache   sync.Map     // map[string]*regexp.Regexp — caches compiled extractor regexes
	executionSem chan struct{} // limits concurrent dataset executions
}

func NewUseCase(repo domdataset.Repository, projectRepo domproj.Repository) *UseCase {
	return &UseCase{
		repo:         repo,
		projectRepo:  projectRepo,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		executionSem: make(chan struct{}, maxConcurrentExecutions),
	}
}

func isValidTargetURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	// Reject userinfo (e.g. https://evil.com@internal) and require explicit host.
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

func validateExtractors(extractors []DatasetExtractorRequest) error {
	for _, ext := range extractors {
		if ext.ExtractorType == "regex" {
			if _, err := regexp.Compile(ext.Path); err != nil {
				return fmt.Errorf("%w: column %q: %v", domdataset.ErrInvalidRegex, ext.Column, err)
			}
		}
	}
	return nil
}

func (uc *UseCase) CreateDataset(ctx context.Context, req *CreateDatasetRequest) (*DatasetResponse, error) {
	if req.Name == "" {
		return nil, domdataset.ErrInvalidName
	}
	if len(req.Routes) == 0 {
		return nil, domdataset.ErrInvalidRoutes
	}
	if len(req.Extractors) == 0 {
		return nil, domdataset.ErrInvalidExtractors
	}
	if req.TargetURL != "" && !isValidTargetURL(req.TargetURL) {
		return nil, domdataset.ErrInvalidTargetURL
	}
	if req.CollectMode == "" {
		req.CollectMode = "repeat"
	}
	if req.CollectMode == "batch" {
		if req.BatchArrayPath == "" {
			return nil, domdataset.ErrInvalidBatchArrayPath
		}
	} else {
		if req.RepeatCount < 1 || req.RepeatCount > 1000 {
			return nil, domdataset.ErrRepeatCountOutOfRange
		}
	}
	if err := validateExtractors(req.Extractors); err != nil {
		return nil, err
	}

	if req.Scope == "" {
		req.Scope = "global"
	}
	if req.Visibility == "" {
		req.Visibility = "owner"
	}

	routesJSON, err := json.Marshal(req.Routes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal routes: %w", err)
	}
	extractorsJSON, err := json.Marshal(req.Extractors)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal extractors: %w", err)
	}
	preRoutesJSON, err := json.Marshal(req.PreRoutes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pre-routes: %w", err)
	}
	postRoutesJSON, err := json.Marshal(req.PostRoutes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal post-routes: %w", err)
	}

	ds := &domdataset.Dataset{
		DatasetID:      domdataset.GenerateDatasetID(),
		Name:           req.Name,
		Description:    req.Description,
		TargetURL:      req.TargetURL,
		RoutesJSON:     string(routesJSON),
		ExtractorsJSON: string(extractorsJSON),
		PreRoutesJSON:  string(preRoutesJSON),
		PostRoutesJSON: string(postRoutesJSON),
		CollectMode:    req.CollectMode,
		RepeatCount:    req.RepeatCount,
		BatchArrayPath: req.BatchArrayPath,
		Status:         "draft",
		Scope:          req.Scope,
		Visibility:     req.Visibility,
		RetentionDays:  req.RetentionDays,
		ColumnsJSON:    "[]",
		RowsJSON:       "[]",
	}

	if req.ProjectIID != "" {
		proj, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err == nil && proj != nil {
			ds.ProjectID = &proj.ID
			ds.ProjectIID = proj.IID
		}
	}

	if req.ServiceIID != "" && ds.ProjectID != nil {
		svc, err := uc.projectRepo.GetService(*ds.ProjectID, req.ServiceIID)
		if err == nil && svc != nil {
			ds.ServiceID = &svc.ID
			ds.ServiceIID = svc.IID
		}
	}

	if err := uc.repo.Create(ctx, ds); err != nil {
		return nil, err
	}

	return uc.entityToResponse(ds), nil
}

func (uc *UseCase) GetDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	return uc.entityToResponse(ds), nil
}

func (uc *UseCase) ListDatasets(ctx context.Context, req *ListDatasetsRequest) ([]DatasetListItem, error) {
	filter := &domdataset.ListFilter{
		Scope:      req.Scope,
		Visibility: req.Visibility,
		Status:     req.Status,
		Search:     req.Search,
		Limit:      req.Limit,
		Offset:     req.Offset,
	}
	if req.ProjectIID != "" {
		proj, err := uc.projectRepo.GetProject(req.ProjectIID)
		if err == nil && proj != nil {
			filter.ProjectID = &proj.ID
		}
	}
	if req.ServiceIID != "" && filter.ProjectID != nil {
		svc, err := uc.projectRepo.GetService(*filter.ProjectID, req.ServiceIID)
		if err == nil && svc != nil {
			filter.ServiceID = &svc.ID
		}
	}

	datasets, err := uc.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	items := make([]DatasetListItem, len(datasets))
	for i, ds := range datasets {
		var columns []string
		if err := json.Unmarshal([]byte(ds.ColumnsJSON), &columns); err != nil {
			columns = []string{}
		}
		items[i] = DatasetListItem{
			DatasetID:   ds.DatasetID,
			Name:        ds.Name,
			Description: ds.Description,
			CollectMode: ds.CollectMode,
			Columns:     columns,
			Scope:       ds.Scope,
			Visibility:  ds.Visibility,
			RowCount:    ds.RowCount,
			Version:     ds.Version,
			Status:      ds.Status,
			ProjectIID:  ds.ProjectIID,
			ServiceIID:  ds.ServiceIID,
			CreatedAt:   ds.CreatedAt.Format(time.RFC3339),
			UpdatedAt:   ds.UpdatedAt.Format(time.RFC3339),
		}
	}
	return items, nil
}

func (uc *UseCase) UpdateDataset(ctx context.Context, datasetID string, req *UpdateDatasetRequest) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	if req.Name == "" {
		return nil, domdataset.ErrInvalidName
	}
	if len(req.Routes) == 0 {
		return nil, domdataset.ErrInvalidRoutes
	}
	if len(req.Extractors) == 0 {
		return nil, domdataset.ErrInvalidExtractors
	}
	if req.TargetURL != "" && !isValidTargetURL(req.TargetURL) {
		return nil, domdataset.ErrInvalidTargetURL
	}
	if req.CollectMode == "" {
		req.CollectMode = "repeat"
	}
	if req.CollectMode == "batch" {
		if req.BatchArrayPath == "" {
			return nil, domdataset.ErrInvalidBatchArrayPath
		}
	} else {
		if req.RepeatCount < 1 || req.RepeatCount > 1000 {
			return nil, domdataset.ErrRepeatCountOutOfRange
		}
	}
	if req.Scope == "" {
		req.Scope = "global"
	}
	if req.Visibility == "" {
		req.Visibility = "owner"
	}
	if err := validateExtractors(req.Extractors); err != nil {
		return nil, err
	}

	ds.Name = req.Name
	ds.Description = req.Description
	ds.TargetURL = req.TargetURL
	ds.CollectMode = req.CollectMode
	ds.RepeatCount = req.RepeatCount
	ds.BatchArrayPath = req.BatchArrayPath
	ds.Scope = req.Scope
	ds.Visibility = req.Visibility
	ds.RetentionDays = req.RetentionDays
	// Version is intentionally not incremented here — it tracks successful
	// collection runs (Execute/Regenerate), not config edits.
	ds.Status = "draft"

	routesJSON, err := json.Marshal(req.Routes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal routes: %w", err)
	}
	extractorsJSON, err := json.Marshal(req.Extractors)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal extractors: %w", err)
	}
	preRoutesJSON, err := json.Marshal(req.PreRoutes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pre-routes: %w", err)
	}
	postRoutesJSON, err := json.Marshal(req.PostRoutes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal post-routes: %w", err)
	}
	ds.RoutesJSON = string(routesJSON)
	ds.ExtractorsJSON = string(extractorsJSON)
	ds.PreRoutesJSON = string(preRoutesJSON)
	ds.PostRoutesJSON = string(postRoutesJSON)

	if err := uc.repo.Update(ctx, ds); err != nil {
		return nil, err
	}

	return uc.entityToResponse(ds), nil
}

func (uc *UseCase) DeleteDataset(ctx context.Context, datasetID string) error {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return err
	}
	return uc.repo.Delete(ctx, ds.ID)
}

// runExecution executes a dataset's routes and persists the result.
// incrementVersion=true is used by Regenerate; false by first Execute.
func (uc *UseCase) runExecution(ctx context.Context, ds *domdataset.Dataset, incrementVersion bool) (*DatasetResponse, error) {
	// Acquire execution slot; reject immediately if at capacity.
	select {
	case uc.executionSem <- struct{}{}:
		defer func() { <-uc.executionSem }()
	default:
		return nil, fmt.Errorf("too many concurrent executions — try again shortly")
	}

	mainRoutes, preRoutes, postRoutes, extractors, err := uc.unmarshalRoutes(ds)
	if err != nil {
		return nil, err
	}

	ds.Status = "running"
	if err := uc.repo.Update(ctx, ds); err != nil {
		log.Printf("dataset %s: failed to set status=running: %v", ds.DatasetID, err)
	}

	execCtx, cancel := context.WithTimeout(ctx, maxExecutionDuration)
	defer cancel()

	var rows []map[string]any
	var execErr error

	if ds.CollectMode == "batch" {
		rows, execErr = uc.executeBatchMode(execCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, ds.BatchArrayPath)
	} else {
		rows, execErr = uc.executeRepeatMode(execCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, ds.RepeatCount)
	}

	if execErr != nil {
		ds.Status = "failed"
		ds.ErrorMessage = execErr.Error()
		if updateErr := uc.repo.Update(ctx, ds); updateErr != nil {
			log.Printf("dataset %s: failed to set status=failed: %v", ds.DatasetID, updateErr)
		}
		return nil, execErr
	}

	columns := make([]string, len(extractors))
	for i, ext := range extractors {
		columns[i] = ext.Column
	}
	columnsJSON, err := json.Marshal(columns)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal columns: %w", err)
	}
	rowsJSON, err := json.Marshal(rows)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal rows: %w", err)
	}
	ds.ColumnsJSON = string(columnsJSON)
	ds.RowsJSON = string(rowsJSON)
	ds.RowCount = len(rows)
	ds.Status = "completed"
	ds.ErrorMessage = ""
	if incrementVersion {
		ds.Version++
	}

	if err := uc.repo.Update(ctx, ds); err != nil {
		return nil, err
	}

	return uc.entityToResponse(ds), nil
}

func (uc *UseCase) ExecuteDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if ds.Status == "running" {
		return nil, domdataset.ErrDatasetNotReady
	}
	return uc.runExecution(ctx, ds, false)
}

func (uc *UseCase) PreviewDataset(ctx context.Context, datasetID string) (*PreviewResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	mainRoutes, preRoutes, postRoutes, extractors, err := uc.unmarshalRoutes(ds)
	if err != nil {
		return nil, err
	}

	// Preview is one iteration; cap at 2 minutes to prevent hanging.
	previewCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	var rows []map[string]any
	var previewErr error

	if ds.CollectMode == "batch" {
		rows, previewErr = uc.executeBatchMode(previewCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, ds.BatchArrayPath)
	} else {
		rows, previewErr = uc.executeRepeatMode(previewCtx, ds.TargetURL, preRoutes, mainRoutes, postRoutes, extractors, 1)
	}

	if previewErr != nil {
		return &PreviewResponse{
			Rows:  []map[string]any{},
			Error: previewErr.Error(),
		}, nil
	}

	return &PreviewResponse{
		Rows:  rows,
		Error: "",
	}, nil
}

func (uc *UseCase) RegenerateDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	if ds.Status == "running" {
		return nil, domdataset.ErrDatasetNotReady
	}
	return uc.runExecution(ctx, ds, true)
}

func (uc *UseCase) CloneDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	source, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}

	// Copies rows only if the source is completed; otherwise start fresh as a draft.
	cloneStatus := "draft"
	cloneColumnsJSON := "[]"
	cloneRowsJSON := "[]"
	cloneRowCount := 0
	if source.Status == "completed" {
		cloneStatus = "completed"
		cloneColumnsJSON = source.ColumnsJSON
		cloneRowsJSON = source.RowsJSON
		cloneRowCount = source.RowCount
	}

	clone := &domdataset.Dataset{
		DatasetID:      domdataset.GenerateDatasetID(),
		Name:           source.Name + " (copy)",
		Description:    source.Description,
		TargetURL:      source.TargetURL,
		RoutesJSON:     source.RoutesJSON,
		ExtractorsJSON: source.ExtractorsJSON,
		PreRoutesJSON:  source.PreRoutesJSON,
		PostRoutesJSON: source.PostRoutesJSON,
		CollectMode:    source.CollectMode,
		RepeatCount:    source.RepeatCount,
		BatchArrayPath: source.BatchArrayPath,
		ColumnsJSON:    cloneColumnsJSON,
		RowsJSON:       cloneRowsJSON,
		RowCount:       cloneRowCount,
		Status:         cloneStatus,
		Version:        1,
		Scope:          source.Scope,
		Visibility:     source.Visibility,
		RetentionDays:  source.RetentionDays,
		ProjectID:      source.ProjectID,
		ServiceID:      source.ServiceID,
		ProjectIID:     source.ProjectIID,
		ServiceIID:     source.ServiceIID,
	}

	if err := uc.repo.Create(ctx, clone); err != nil {
		return nil, err
	}

	return uc.entityToResponse(clone), nil
}

func (uc *UseCase) GetRows(ctx context.Context, datasetID string, req *RowsRequest) (*RowsResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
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
	for _, route := range preRoutes {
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
		for _, route := range mainRoutes {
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

		// Post-routes run per iteration; errors are intentionally non-fatal
		for _, route := range postRoutes {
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
	for _, route := range mainRoutes {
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

func (uc *UseCase) makeHTTPRequest(ctx context.Context, client *http.Client, targetURL string, route map[string]interface{}, vars map[string]string) (string, error) {
	method, _ := route["method"].(string)
	if method == "" {
		method = "GET"
	}

	path, _ := route["path"].(string)
	if path == "" {
		path = "/"
	}

	// Get target URL from route or use the global one
	routeTargetURL, _ := route["target_url"].(string)
	if routeTargetURL != "" {
		targetURL = routeTargetURL
	}

	// Build the full URL
	var fullURL string
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		fullURL = path
	} else if targetURL != "" {
		fullURL = strings.TrimRight(targetURL, "/") + path
	} else {
		return "", fmt.Errorf("route has no target URL and no global target URL is set (path: %s)", path)
	}

	fullURL = uc.resolveTemplates(fullURL, vars)

	// SSRF guard: reject requests that resolve to private/loopback addresses.
	if err := isSafeURL(fullURL); err != nil {
		return "", fmt.Errorf("blocked request to %s: %w", fullURL, err)
	}

	// Build request body
	var bodyReader io.Reader
	var contentType string
	if bodyPayload, ok := route["body_payload"].(map[string]interface{}); ok {
		contentType, _ = bodyPayload["content_type"].(string)
		if contentType != "" && contentType != "none" {
			textBody, _ := bodyPayload["text_body"].(string)
			textBody = uc.resolveTemplates(textBody, vars)
			bodyReader = strings.NewReader(textBody)
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return "", err
	}

	// Set Content-Type from body payload
	switch contentType {
	case "json":
		req.Header.Set("Content-Type", "application/json")
	case "text":
		req.Header.Set("Content-Type", "text/plain")
	case "urlencoded":
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	// Set headers
	if headers, ok := route["headers"].([]interface{}); ok {
		for _, h := range headers {
			if hm, ok := h.(map[string]interface{}); ok {
				key, _ := hm["key"].(string)
				value, _ := hm["value"].(string)
				if key != "" {
					req.Header.Set(key, uc.resolveTemplates(value, vars))
				}
			}
		}
	}

	// Set query params
	if queryParams, ok := route["query_params"].([]interface{}); ok {
		q := req.URL.Query()
		for _, p := range queryParams {
			if pm, ok := p.(map[string]interface{}); ok {
				key, _ := pm["key"].(string)
				value, _ := pm["value"].(string)
				if key != "" {
					q.Set(key, uc.resolveTemplates(value, vars))
				}
			}
		}
		req.URL.RawQuery = q.Encode()
	}

	// Per-route timeout override (timeout_ms field in route dict)
	if timeoutRaw, ok := route["timeout_ms"]; ok {
		var ms float64
		switch v := timeoutRaw.(type) {
		case float64:
			ms = v
		case string:
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				ms = n
			}
		}
		if ms > 0 {
			var routeCancel context.CancelFunc
			ctx, routeCancel = context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
			defer routeCancel()
			req = req.WithContext(ctx)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return "", err
	}

	// Enforce expected_status_code (default 200).
	expectedStatus := 200
	if v, ok := route["expected_status_code"]; ok {
		switch s := v.(type) {
		case float64:
			expectedStatus = int(s)
		case int:
			expectedStatus = s
		case string:
			if parsed, err := strconv.Atoi(s); err == nil {
				expectedStatus = parsed
			}
		}
	}
	if resp.StatusCode != expectedStatus {
		return "", fmt.Errorf("unexpected status %d (expected %d): %s", resp.StatusCode, expectedStatus, string(bodyBytes))
	}

	return string(bodyBytes), nil
}

// extractRouteVars reads the route's "vars" array and extracts values from the response body.
// Format: [{"name": "token", "jsonpath": "$.access_token"}, {"name": "id", "regex": "\"id\":(\\d+)"}]
func (uc *UseCase) extractRouteVars(body string, route map[string]interface{}) map[string]string {
	result := map[string]string{}
	varsRaw, ok := route["vars"].([]interface{})
	if !ok {
		return result
	}
	for _, v := range varsRaw {
		vm, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := vm["name"].(string)
		if name == "" {
			continue
		}
		if jp, ok := vm["jsonpath"].(string); ok && jp != "" {
			var data interface{}
			if json.Unmarshal([]byte(body), &data) == nil {
				if val := uc.getJSONPath(data, jp); val != nil {
					result[name] = fmt.Sprintf("%v", val)
				}
			}
		} else if re, ok := vm["regex"].(string); ok && re != "" {
			if compiled, err := uc.getCompiledRegex(re); err == nil {
				if matches := compiled.FindStringSubmatch(body); len(matches) > 1 {
					result[name] = matches[1]
				}
			}
		}
	}
	return result
}

// getCompiledRegex returns a cached *regexp.Regexp for the given pattern.
func (uc *UseCase) getCompiledRegex(pattern string) (*regexp.Regexp, error) {
	if cached, ok := uc.regexCache.Load(pattern); ok {
		if re, ok := cached.(*regexp.Regexp); ok {
			return re, nil
		}
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	uc.regexCache.Store(pattern, re)
	return re, nil
}

// resolveTemplates replaces {{variable}} placeholders with RNG values or user-defined vars.
// Supported: {{uuid}}, {{timestamp}}, {{iso_date}}, {{random_int:min:max}}, {{random_string:n}},
// {{random_email}}, {{varname}} (user var lookup).
// NOTE: math/rand is used intentionally — values are synthetic test data, not security tokens.
func (uc *UseCase) resolveTemplates(s string, vars map[string]string) string {
	return templateRegex.ReplaceAllStringFunc(s, func(match string) string {
		inner := strings.TrimSpace(templateRegex.FindStringSubmatch(match)[1])
		parts := strings.Split(inner, ":")
		switch parts[0] {
		case "uuid":
			return generateUUID()
		case "timestamp":
			return strconv.FormatInt(time.Now().Unix(), 10)
		case "iso_date":
			return time.Now().Format("2006-01-02")
		case "random_int":
			minVal, maxVal := 0, 100
			if len(parts) >= 3 {
				fmt.Sscanf(parts[1], "%d", &minVal)
				fmt.Sscanf(parts[2], "%d", &maxVal)
			}
			if maxVal <= minVal {
				maxVal = minVal + 1
			}
			return strconv.Itoa(minVal + rand.Intn(maxVal-minVal))
		case "random_string":
			n := 8
			if len(parts) >= 2 {
				fmt.Sscanf(parts[1], "%d", &n)
				if n < 1 || n > 256 {
					n = 8
				}
			}
			return randomAlphaString(n)
		case "random_email":
			return randomAlphaString(8) + "@example.com"
		default:
			if v, ok := vars[parts[0]]; ok {
				return v
			}
			return match
		}
	})
}

func (uc *UseCase) extract(body string, ext DatasetExtractorRequest) any {
	if ext.ExtractorType == "regex" {
		re, err := uc.getCompiledRegex(ext.Path)
		if err != nil {
			return nil
		}
		matches := re.FindStringSubmatch(body)
		if len(matches) > 1 {
			return matches[1]
		}
		return nil
	}

	var data interface{}
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return nil
	}

	return uc.getJSONPath(data, ext.Path)
}

func (uc *UseCase) getJSONPath(data interface{}, path string) interface{} {
	path = strings.TrimPrefix(path, "$.")
	path = strings.TrimPrefix(path, "$")
	if path == "" {
		return data
	}
	current := data
	for _, part := range strings.Split(path, ".") {
		current = uc.traverseJSONPart(current, part)
		if current == nil {
			return nil
		}
	}
	return current
}

func (uc *UseCase) getJSONPathArray(data interface{}, path string) []interface{} {
	result := uc.getJSONPath(data, path)
	if result == nil {
		return []interface{}{}
	}
	if arr, ok := result.([]interface{}); ok {
		return arr
	}
	return []interface{}{}
}

// traverseJSONPart handles a single path segment which may contain an array index.
// Supported: "field", "[N]", "field[N]".
func (uc *UseCase) traverseJSONPart(current interface{}, part string) interface{} {
	bracketIdx := strings.Index(part, "[")
	if bracketIdx < 0 {
		// Plain field access
		if m, ok := current.(map[string]interface{}); ok {
			return m[part]
		}
		return nil
	}

	// Navigate into the field before the bracket (if any)
	if bracketIdx > 0 {
		key := part[:bracketIdx]
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil
		}
		current = m[key]
	}

	// Apply each "[N]" accessor in sequence (handles "field[0][1]")
	remaining := part[bracketIdx:]
	for len(remaining) > 0 && remaining[0] == '[' {
		end := strings.Index(remaining, "]")
		if end < 0 {
			return nil
		}
		n, err := strconv.Atoi(remaining[1:end])
		if err != nil {
			return nil
		}
		arr, ok := current.([]interface{})
		if !ok || n < 0 || n >= len(arr) {
			return nil
		}
		current = arr[n]
		remaining = remaining[end+1:]
	}
	return current
}

func (uc *UseCase) entityToResponse(ds *domdataset.Dataset) *DatasetResponse {
	var mainRoutes, preRoutes, postRoutes []map[string]interface{}
	var extractors []DatasetExtractorRequest
	var columns []string
	var rows []map[string]any

	if err := json.Unmarshal([]byte(ds.RoutesJSON), &mainRoutes); err != nil {
		log.Printf("dataset %s: entityToResponse: failed to unmarshal routes: %v", ds.DatasetID, err)
	}
	if err := json.Unmarshal([]byte(ds.ExtractorsJSON), &extractors); err != nil {
		log.Printf("dataset %s: entityToResponse: failed to unmarshal extractors: %v", ds.DatasetID, err)
	}
	if err := json.Unmarshal([]byte(ds.ColumnsJSON), &columns); err != nil {
		log.Printf("dataset %s: entityToResponse: failed to unmarshal columns: %v", ds.DatasetID, err)
	}
	if err := json.Unmarshal([]byte(ds.RowsJSON), &rows); err != nil {
		log.Printf("dataset %s: entityToResponse: failed to unmarshal rows: %v", ds.DatasetID, err)
	}
	if ds.PreRoutesJSON != "" && ds.PreRoutesJSON != "null" {
		if err := json.Unmarshal([]byte(ds.PreRoutesJSON), &preRoutes); err != nil {
			log.Printf("dataset %s: entityToResponse: failed to unmarshal pre-routes: %v", ds.DatasetID, err)
		}
	}
	if ds.PostRoutesJSON != "" && ds.PostRoutesJSON != "null" {
		if err := json.Unmarshal([]byte(ds.PostRoutesJSON), &postRoutes); err != nil {
			log.Printf("dataset %s: entityToResponse: failed to unmarshal post-routes: %v", ds.DatasetID, err)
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
	}
}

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
