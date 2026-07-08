package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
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
const safeHostCacheTTL = 30 * time.Second // re-validate DNS after 30s to limit DNS rebinding window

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

// parseSSRFCIDRs parses a comma-separated ENV string into CIDR blocks and a hostname set.
// Items that parse as CIDR or exact IP go into nets; everything else is treated as a hostname.
func parseSSRFCIDRs(env string) ([]*net.IPNet, map[string]bool) {
	if env == "" {
		return nil, nil
	}
	var nets []*net.IPNet
	hosts := make(map[string]bool)
	for _, item := range strings.Split(env, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		// Try CIDR first
		_, cidr, err := net.ParseCIDR(item)
		if err == nil {
			nets = append(nets, cidr)
			continue
		}
		// Try exact IP → convert to /32 or /128
		ip := net.ParseIP(item)
		if ip != nil {
			if ip.To4() != nil {
				_, cidr, _ = net.ParseCIDR(item + "/32")
			} else {
				_, cidr, _ = net.ParseCIDR(item + "/128")
			}
			nets = append(nets, cidr)
			continue
		}
		// Otherwise treat as hostname
		hosts[item] = true
	}
	return nets, hosts
}

// isAllowedIP checks whether the IP is covered by the SSRF allowlist CIDR blocks.
func (uc *UseCase) isAllowedIP(ip net.IP) bool {
	for _, block := range uc.ssrfAllowNets {
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

// isBlockedIP checks whether the IP falls inside standard private ranges
// or the user-supplied blocklist. Allowlist is checked separately (and has priority).
func (uc *UseCase) isBlockedIP(ip net.IP) bool {
	if isPrivateIP(ip) {
		return true
	}
	for _, block := range uc.ssrfBlockNets {
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

// isSafeURL resolves the target host and rejects private/loopback addresses (SSRF mitigation).
// Allowlist has priority: if a hostname or IP/CIDR is in ALLOWLIST, the URL is allowed even
// if it falls into private ranges. A second check occurs at dial time inside newSafeHTTPClient
// to close the TOCTOU window.
func (uc *UseCase) isSafeURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	host := u.Hostname()

	// Allowlist by hostname — skip all remaining checks.
	if uc.ssrfAllowHosts[host] {
		return nil
	}

	addrs, err := net.LookupHost(host)
	if err != nil {
		return fmt.Errorf("DNS lookup failed for %q: %w", host, err)
	}
	for _, addr := range addrs {
		ip := net.ParseIP(addr)
		if ip == nil {
			continue
		}
		// Allowlist by IP/CIDR — skip blocklist check for this address.
		if uc.isAllowedIP(ip) {
			continue
		}
		if uc.isBlockedIP(ip) {
			return fmt.Errorf("blocked request to %s: requests to private/loopback addresses are not allowed", rawURL)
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
// against the SSRF blocklist at actual connect time, respecting the allowlist.
// This eliminates the TOCTOU window between the pre-flight isSafeURL() check and the
// TCP dial (DNS rebinding).
func (uc *UseCase) newSafeHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("invalid address %q: %w", addr, err)
			}

			// Allowlist by hostname — skip all remaining checks.
			if uc.ssrfAllowHosts[host] {
				return dialer.DialContext(ctx, network, net.JoinHostPort(host, port))
			}

			addrs, err := net.DefaultResolver.LookupHost(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("DNS lookup failed for %q: %w", host, err)
			}
			for _, resolved := range addrs {
				ip := net.ParseIP(resolved)
				if ip == nil {
					continue
				}
				// Allowlist by IP/CIDR — skip blocklist check.
				if uc.isAllowedIP(ip) {
					continue
				}
				if uc.isBlockedIP(ip) {
					return nil, fmt.Errorf("blocked connection to private/loopback address %s", resolved)
				}
			}
			// Try each validated address so multi-A-record hosts fall back gracefully.
			var lastErr error
			for _, resolved := range addrs {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved, port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{Timeout: 30 * time.Second, Transport: transport}
}

// safeHostEntry caches a successful SSRF pre-flight check with a TTL so that
// DNS rebinding attacks cannot exploit a stale "already-checked" entry indefinitely.
type safeHostEntry struct {
	expiresAt time.Time
}

type UseCase struct {
	repo          domdataset.Repository
	projectRepo   domproj.Repository
	httpClient    *http.Client
	regexCache    *boundedRegexCache
	executionSem  chan struct{} // limits concurrent dataset executions
	safeHostCache sync.Map     // host → safeHostEntry (TTL-bounded)

	// SSRF configuration
	ssrfAllowNets  []*net.IPNet
	ssrfBlockNets  []*net.IPNet
	ssrfAllowHosts map[string]bool
	ssrfBlockHosts map[string]bool
}

func NewUseCase(repo domdataset.Repository, projectRepo domproj.Repository) *UseCase {
	allowNets, allowHosts := parseSSRFCIDRs(os.Getenv("OPENLOAD_SSRF_ALLOWLIST"))
	blockNets, blockHosts := parseSSRFCIDRs(os.Getenv("OPENLOAD_SSRF_BLOCKLIST"))

	uc := &UseCase{
		repo:           repo,
		projectRepo:    projectRepo,
		regexCache:     newBoundedRegexCache(),
		executionSem:   make(chan struct{}, maxConcurrentExecutions),
		ssrfAllowNets:  allowNets,
		ssrfBlockNets:  blockNets,
		ssrfAllowHosts: allowHosts,
		ssrfBlockHosts: blockHosts,
	}
	uc.httpClient = uc.newSafeHTTPClient()
	return uc
}

// checkSafeHost wraps isSafeURL with a host-level TTL cache to avoid redundant DNS
// lookups when the same hostname appears across many routes or repeat iterations.
// Entries expire after safeHostCacheTTL so a DNS rebinding attack cannot exploit a
// stale cache entry for more than 30s. DialContext still re-validates at connect time.
func (uc *UseCase) checkSafeHost(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return uc.isSafeURL(rawURL)
	}
	host := u.Hostname()
	if v, cached := uc.safeHostCache.Load(host); cached {
		if time.Now().Before(v.(safeHostEntry).expiresAt) {
			return nil
		}
		// Entry expired — fall through to re-validate.
	}
	if err := uc.isSafeURL(rawURL); err != nil {
		return err
	}
	uc.safeHostCache.Store(host, safeHostEntry{expiresAt: time.Now().Add(safeHostCacheTTL)})
	return nil
}

// applyDatasetConfigDefaults fills in missing optional fields with their defaults
// and returns an error if any required field is invalid. It mutates the config in
// place so Create and Update share identical normalisation and validation paths.
func applyDatasetConfigDefaults(cfg *DatasetConfig) error {
	if cfg.Name == "" {
		return domdataset.ErrInvalidName
	}
	if len(cfg.Routes) == 0 {
		return domdataset.ErrInvalidRoutes
	}
	if len(cfg.Routes) > maxRoutesPerDataset {
		return domdataset.ErrTooManyRoutes
	}
	if len(cfg.Extractors) == 0 {
		return domdataset.ErrInvalidExtractors
	}
	if len(cfg.Extractors) > maxExtractorsPerDataset {
		return domdataset.ErrTooManyExtractors
	}
	if cfg.TargetURL != "" && !isValidTargetURL(cfg.TargetURL) {
		return domdataset.ErrInvalidTargetURL
	}
	if cfg.CollectMode == "" {
		cfg.CollectMode = "repeat"
	}
	if cfg.CollectMode == "batch" {
		if cfg.BatchArrayPath == "" {
			return domdataset.ErrInvalidBatchArrayPath
		}
	} else {
		if cfg.RepeatCount < 1 || cfg.RepeatCount > 1000 {
			return domdataset.ErrRepeatCountOutOfRange
		}
	}
	if err := validateExtractors(cfg.Extractors); err != nil {
		return err
	}
	if cfg.RetentionDays < 0 {
		return domdataset.ErrInvalidRetentionDays
	}
	if cfg.Scope == "" {
		cfg.Scope = "global"
	}
	if cfg.Visibility == "" {
		cfg.Visibility = "owner"
	}
	return nil
}

func (uc *UseCase) CreateDataset(ctx context.Context, req *CreateDatasetRequest) (*DatasetResponse, error) {
	if err := applyDatasetConfigDefaults(&req.DatasetConfig); err != nil {
		return nil, err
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

	if err := applyDatasetConfigDefaults(&req.DatasetConfig); err != nil {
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
	// Config change resets to draft and clears rows — they no longer reflect
	// the current config. Version tracks successful collection runs, not edits.
	ds.Status = domdataset.StatusDraft
	ds.ColumnsJSON = "[]"
	ds.RowsJSON = "[]"
	ds.RowCount = 0
	ds.ErrorMessage = ""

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
