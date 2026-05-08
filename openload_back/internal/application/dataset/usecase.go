package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"

	domdataset "openload-backend/internal/domain/dataset"
	domproj "openload-backend/internal/domain/project"
)

const maxExecutionDuration = 10 * time.Minute
const maxResponseBodyBytes = 10 * 1024 * 1024 // 10 MB per response
const maxConcurrentExecutions = 5
const maxRoutesPerDataset = 200
const maxExtractorsPerDataset = 100
const maxRegexCacheSize = 1000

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
// A second check occurs at dial time inside newSafeHTTPClient to close the TOCTOU window.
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

// boundedRegexCache is a mutex-protected regexp cache capped at maxRegexCacheSize entries.
// When full, new patterns are compiled on demand but not stored — preventing unbounded
// memory growth from datasets with many unique regex extractors.
type boundedRegexCache struct {
	mu      sync.Mutex
	entries map[string]*regexp.Regexp
}

func newBoundedRegexCache() *boundedRegexCache {
	return &boundedRegexCache{entries: make(map[string]*regexp.Regexp, maxRegexCacheSize)}
}

func (c *boundedRegexCache) load(pattern string) (*regexp.Regexp, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.entries[pattern]
	return v, ok
}

func (c *boundedRegexCache) store(pattern string, re *regexp.Regexp) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxRegexCacheSize {
		return // cache full — compile on demand; patterns bounded by dataset config
	}
	c.entries[pattern] = re
}

// newSafeHTTPClient builds an HTTP client whose DialContext re-validates resolved IPs
// against the private range blocklist at actual connect time. This eliminates the
// TOCTOU window between the pre-flight isSafeURL() check and the TCP dial (DNS rebinding).
func newSafeHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("invalid address %q: %w", addr, err)
			}
			addrs, err := net.DefaultResolver.LookupHost(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("DNS lookup failed for %q: %w", host, err)
			}
			for _, resolved := range addrs {
				ip := net.ParseIP(resolved)
				if ip != nil && isPrivateIP(ip) {
					return nil, fmt.Errorf("blocked connection to private/loopback address %s", resolved)
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(addrs[0], port))
		},
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{Timeout: 30 * time.Second, Transport: transport}
}

type UseCase struct {
	repo         domdataset.Repository
	projectRepo  domproj.Repository
	httpClient   *http.Client
	regexCache   *boundedRegexCache
	executionSem chan struct{} // limits concurrent dataset executions
}

func NewUseCase(repo domdataset.Repository, projectRepo domproj.Repository) *UseCase {
	return &UseCase{
		repo:         repo,
		projectRepo:  projectRepo,
		httpClient:   newSafeHTTPClient(),
		regexCache:   newBoundedRegexCache(),
		executionSem: make(chan struct{}, maxConcurrentExecutions),
	}
}

func (uc *UseCase) CreateDataset(ctx context.Context, req *CreateDatasetRequest) (*DatasetResponse, error) {
	if req.Name == "" {
		return nil, domdataset.ErrInvalidName
	}
	if len(req.Routes) == 0 {
		return nil, domdataset.ErrInvalidRoutes
	}
	if len(req.Routes) > maxRoutesPerDataset {
		return nil, domdataset.ErrTooManyRoutes
	}
	if len(req.Extractors) == 0 {
		return nil, domdataset.ErrInvalidExtractors
	}
	if len(req.Extractors) > maxExtractorsPerDataset {
		return nil, domdataset.ErrTooManyExtractors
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
		Status:         domdataset.StatusDraft,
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

	return uc.entityToResponse(ds)
}

func (uc *UseCase) GetDataset(ctx context.Context, datasetID string) (*DatasetResponse, error) {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return nil, err
	}
	return uc.entityToResponse(ds)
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
	if len(req.Routes) > maxRoutesPerDataset {
		return nil, domdataset.ErrTooManyRoutes
	}
	if len(req.Extractors) == 0 {
		return nil, domdataset.ErrInvalidExtractors
	}
	if len(req.Extractors) > maxExtractorsPerDataset {
		return nil, domdataset.ErrTooManyExtractors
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
	ds.Status = domdataset.StatusDraft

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

	return uc.entityToResponse(ds)
}

func (uc *UseCase) DeleteDataset(ctx context.Context, datasetID string) error {
	ds, err := uc.repo.GetByDatasetID(ctx, datasetID)
	if err != nil {
		return err
	}
	return uc.repo.Delete(ctx, ds.ID)
}
