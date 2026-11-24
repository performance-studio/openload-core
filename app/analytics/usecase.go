package analytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3/log"

	domanalytics "openload-backend/core/analytics"
	domdataset "openload-backend/core/dataset"
	domexec "openload-backend/core/execution"
	domfleet "openload-backend/core/fleet"
)

func setHasReport(run *domanalytics.Run, hasHistory bool) {
	run.HasReport = hasHistory || run.ArchivedAt != nil
}

// errorPageCache is a TTL cache for paginated error-event query results.
// Keyed by "runID:offset:limit"; entries expire after cacheTTL.
// Expired entries are evicted lazily on the next access for the same key.
type errorPageCache struct {
	mu      sync.Mutex
	entries map[string]*errorPageEntry
}

type errorPageEntry struct {
	result    map[string]interface{}
	expiresAt time.Time
}

const errorPageCacheTTL = 30 * time.Second

func newErrorPageCache() *errorPageCache {
	return &errorPageCache{entries: make(map[string]*errorPageEntry)}
}

func (c *errorPageCache) get(key string) (map[string]interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(e.expiresAt) {
		delete(c.entries, key)
		return nil, false
	}
	return e.result, true
}

func (c *errorPageCache) set(key string, result map[string]interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = &errorPageEntry{result: result, expiresAt: time.Now().Add(errorPageCacheTTL)}
}

type Usecase struct {
	repo             domanalytics.Repository
	tsRepo           domanalytics.TimeSeriesRepository
	runners          domexec.RunnerLookup
	contextManager   domexec.RunController
	progressRegistry domexec.ProgressSource
	datasetRepo      domdataset.Repository
	archiver         domanalytics.RunArchiver
	errorPageCache   *errorPageCache

	// coordinator spreads runs across the worker fleet. Nil on a plain
	// single-pod deployment, in which case every run takes the original
	// in-process path untouched.
	coordinator domfleet.Coordinator
}

func New(repo domanalytics.Repository, tsRepo domanalytics.TimeSeriesRepository, runners domexec.RunnerLookup, contextManager domexec.RunController, progressRegistry domexec.ProgressSource, datasetRepo domdataset.Repository, archiver domanalytics.RunArchiver) *Usecase {
	return &Usecase{
		repo:             repo,
		tsRepo:           tsRepo,
		runners:          runners,
		contextManager:   contextManager,
		progressRegistry: progressRegistry,
		datasetRepo:      datasetRepo,
		archiver:         archiver,
		errorPageCache:   newErrorPageCache(),
	}
}

// WithCoordinator enables distributed execution. Wired at boot on the master
// when a fleet is configured.
//
// Kept out of New so every existing caller — and every existing test —
// continues to construct a non-distributed use case with no changes.
func (u *Usecase) WithCoordinator(c domfleet.Coordinator) *Usecase {
	u.coordinator = c
	return u
}

// ReapOrphanedFleetRuns marks runs abandoned by a previous master process as
// failed and drops their partial time-series data. Called once at boot.
//
// The run row is marked FAILED rather than deleted: someone launched it and
// deserves to see that it died, not to find it silently missing. The ClickHouse
// data goes, because a partial history from a run that never finished is worse
// than none — it looks like a complete run that simply stopped early.
func (u *Usecase) ReapOrphanedFleetRuns() {
	if u.coordinator == nil {
		return
	}

	u.coordinator.ReapOrphanedRuns(func(runID string) error {
		run, err := u.repo.GetRun(runID)
		if err != nil {
			return err
		}
		// Anything already terminal was finished by someone else; leave it be.
		if run.Status != domanalytics.RunStatusRunning && run.Status != domanalytics.RunStatusQueued {
			return nil
		}

		if err := u.tsRepo.DeleteRunData(runID); err != nil {
			log.Warnw("reap: could not delete time-series data", "run_id", runID, "error", err)
		}
		u.updateRunStatus(run, domanalytics.RunStatusFailed)
		log.Warnw("reap: run marked failed after master restart", "run_id", runID)
		return nil
	})
}

// GetRunShards returns the per-shard breakdown of a distributed run.
// Returns ErrRunNotDistributed for a run that executed in a single process.
func (u *Usecase) GetRunShards(runID string) ([]domfleet.ShardRecord, error) {
	if u.coordinator == nil {
		return nil, domfleet.ErrRunNotDistributed
	}
	return u.coordinator.ShardsForRun(runID)
}

// CancelOnFleet propagates a stop to any workers running this run.
//
// Cancelling the master's context alone would only stop the master's own
// shard; the workers would keep generating against a run nobody is recording
// until their deadline.
func (u *Usecase) CancelOnFleet(runID string) {
	if u.coordinator != nil {
		u.coordinator.Cancel(runID)
	}
}

func (u *Usecase) ListRuns() ([]domanalytics.Run, error) {
	runs, err := u.repo.ListRuns()
	if err != nil {
		return nil, err
	}

	// Batch check history for all runs instead of N+1 queries
	runIDs := make([]string, len(runs))
	for i := range runs {
		runIDs[i] = runs[i].RunID
	}

	hasHistoryMap, historyErr := u.tsRepo.HasHistoryBatch(runIDs)
	if historyErr != nil {
		return nil, historyErr
	}

	for index := range runs {
		setHasReport(&runs[index], hasHistoryMap[runs[index].RunID])
		normalizeRunStatus(&runs[index])
		runs[index].RoundTimeValues()
	}

	return runs, nil
}

func (u *Usecase) GetRun(runID string) (*domanalytics.Run, error) {
	run, err := u.repo.GetRun(runID)
	if err != nil {
		return nil, err
	}

	hasHistory, err := u.tsRepo.HasHistory(runID)
	if err != nil {
		return nil, err
	}
	setHasReport(run, hasHistory)
	normalizeRunStatus(run)
	run.RoundTimeValues()
	return run, nil
}

// subRunProgressItems maps merged per-sub-run snapshots into the progress
// response. Used by both the in-process and the distributed path of
// GetRunProgress so the two cannot drift apart.
func subRunProgressItems(subs []domexec.SubRunSnapshot) []SubRunProgressItem {
	items := make([]SubRunProgressItem, 0, len(subs))
	for _, ss := range subs {
		items = append(items, SubRunProgressItem{
			Name:          ss.Name,
			RunID:         "", // sub-run run IDs are internal; omit from response
			Status:        domanalytics.RunStatusRunning,
			ElapsedSec:    ss.ElapsedSec,
			DurationSec:   ss.DurationSec,
			TotalRequests: ss.TotalRequests,
			TotalFailures: ss.TotalFailures,
			History:       downsampleHistory(ss.History, 120),
			Routes:        ss.Routes,
			ErrorEvents:   ss.RecentErrors,
		})
	}
	return items
}

func (u *Usecase) GetRunProgress(runID string) (*RunProgressResponse, error) {
	// Distributed runs report merged progress across every shard. Checked
	// first: the master's local registry holds only its own slice, so falling
	// through to it would under-report the run by the workers' whole share.
	if u.coordinator != nil {
		if merged, ok := u.coordinator.SnapshotFor(runID); ok {
			return &RunProgressResponse{
				RunID:         runID,
				Status:        domanalytics.RunStatusRunning,
				ElapsedSec:    merged.ElapsedSec,
				DurationSec:   merged.DurationSec,
				TotalRequests: merged.TotalRequests,
				TotalFailures: merged.TotalFailures,
				History:       downsampleHistory(merged.History, 300),
				Routes:        merged.Routes,
				ErrorEvents:   merged.RecentErrors,
				// The merged snapshot carries the composite per-sub-run
				// breakdown just like the in-process path below.
				SubRunProgress: subRunProgressItems(merged.SubRunSnapshots),
			}, nil
		}
	}

	// Try to get live snapshot from active run (uses cache if within TTL).
	// This works for streaming runners (HTTP, WebSocket).
	// Runners that don't register a SnapshotProvider won't appear here.
	if snapshot, ok := u.progressRegistry.GetSnapshot(runID); ok {
		resp := &RunProgressResponse{
			RunID:         runID,
			Status:        domanalytics.RunStatusRunning,
			ElapsedSec:    snapshot.ElapsedSec,
			DurationSec:   snapshot.DurationSec,
			TotalRequests: snapshot.TotalRequests,
			TotalFailures: snapshot.TotalFailures,
			History:       downsampleHistory(snapshot.History, 300),
			Routes:        snapshot.Routes,
			ErrorEvents:   snapshot.RecentErrors,
		}
		resp.SubRunProgress = subRunProgressItems(snapshot.SubRunSnapshots)
		return resp, nil
	}

	// Run is not in active registry; fetch from Postgres/ClickHouse.
	// This path handles:
	//   1. Runners that don't register a SnapshotProvider
	//   2. Completed runs (already removed from registry)
	//   3. Race condition where run finishes between checks
	run, err := u.repo.GetRun(runID)
	if err != nil {
		return nil, err
	}

	// For stub runners or still-active runs without a SnapshotProvider,
	// return minimal progress based on Postgres state.
	if run.Status == domanalytics.RunStatusRunning {
		elapsedSec := 0
		// StartedAt may be nil if the run never started successfully.
		if run.StartedAt != nil {
			elapsedSec = int(time.Since(*run.StartedAt).Seconds())
		}
		return &RunProgressResponse{
			RunID:         runID,
			Status:        domanalytics.RunStatusRunning,
			ElapsedSec:    elapsedSec,
			DurationSec:   run.DurationSeconds,
			TotalRequests: 0,
			TotalFailures: 0,
			History:       []domexec.HistorySnapshotPoint{},
			Routes:        []domexec.RouteSnapshotStat{},
		}, nil
	}

	// Run is complete; fetch full history from ClickHouse
	history, err := u.tsRepo.GetRunHistory(runID)
	if err != nil {
		history = []domanalytics.HistoryData{}
	}

	historySnapshots := make([]domexec.HistorySnapshotPoint, 0, len(history))
	for _, h := range history {
		historySnapshots = append(historySnapshots, domexec.HistorySnapshotPoint{
			Timestamp:        h.Timestamp,
			UserCount:        h.UserCount,
			ReqPerSec:        h.ReqPerSec,
			FailuresPerSec:   h.FailuresPerSec,
			P50:              h.P50,
			P75:              h.P75,
			P95:              h.P95,
			P99:              h.P99,
			PassP50:          h.PassP50,
			PassP75:          h.PassP75,
			PassP95:          h.PassP95,
			PassP99:          h.PassP99,
			FailP50:          h.FailP50,
			FailP75:          h.FailP75,
			FailP95:          h.FailP95,
			FailP99:          h.FailP99,
			HandshakeP50:     h.HandshakeP50,
			HandshakeP75:     h.HandshakeP75,
			HandshakeP95:     h.HandshakeP95,
			HandshakeP99:     h.HandshakeP99,
			HandshakePassP50: h.HandshakePassP50,
			HandshakePassP75: h.HandshakePassP75,
			HandshakePassP95: h.HandshakePassP95,
			HandshakePassP99: h.HandshakePassP99,
			HandshakeFailP50: h.HandshakeFailP50,
			HandshakeFailP75: h.HandshakeFailP75,
			HandshakeFailP95: h.HandshakeFailP95,
			HandshakeFailP99: h.HandshakeFailP99,
			MessageP50:       h.MessageP50,
			MessageP75:       h.MessageP75,
			MessageP95:       h.MessageP95,
			MessageP99:       h.MessageP99,
			MessagePassP50:   h.MessagePassP50,
			MessagePassP75:   h.MessagePassP75,
			MessagePassP95:   h.MessagePassP95,
			MessagePassP99:   h.MessagePassP99,
			MessageFailP50:   h.MessageFailP50,
			MessageFailP75:   h.MessageFailP75,
			MessageFailP95:   h.MessageFailP95,
			MessageFailP99:   h.MessageFailP99,
		})
	}

	// Fetch request stats to build routes snapshot
	stats, err := u.repo.GetRunRequestStats(runID)
	if err != nil {
		stats = []domanalytics.RequestStat{}
	}

	routeSnapshots := make([]domexec.RouteSnapshotStat, 0, len(stats))
	for _, s := range stats {
		routeSnapshots = append(routeSnapshots, domexec.RouteSnapshotStat{
			Method:         s.Type,
			Path:           s.Name,
			Requests:       s.Requests,
			Failures:       s.Failures,
			P99:            s.P99,
			HandshakeCount: s.HandshakeCount,
			HandshakeP99:   s.HandshakeP99,
			MessageCount:   s.MessageCount,
			MessageP99:     s.MessageP99,
		})
	}

	elapsedSec := run.DurationSeconds
	if run.StartedAt != nil && run.EndedAt != nil {
		elapsedSec = int(run.EndedAt.Sub(*run.StartedAt).Seconds())
	}

	return &RunProgressResponse{
		RunID:         runID,
		Status:        run.Status,
		ElapsedSec:    elapsedSec,
		DurationSec:   run.DurationSeconds,
		TotalRequests: run.TotalRequests,
		TotalFailures: run.Failures,
		History:       downsampleHistory(historySnapshots, 300),
		Routes:        routeSnapshots,
	}, nil
}

// downsampleHistory reduces the history slice to at most maxPoints evenly-spaced points.
// When the slice is already within the limit it is returned unchanged (no copy).
func downsampleHistory(history []domexec.HistorySnapshotPoint, maxPoints int) []domexec.HistorySnapshotPoint {
	if len(history) <= maxPoints {
		return history
	}
	out := make([]domexec.HistorySnapshotPoint, maxPoints)
	stride := float64(len(history)-1) / float64(maxPoints-1)
	for i := 0; i < maxPoints; i++ {
		out[i] = history[int(math.Round(float64(i)*stride))]
	}
	return out
}

func (u *Usecase) ListRunsPaginated(filter domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	result, err := u.repo.ListRunsPaginated(filter)
	if err != nil {
		return nil, err
	}

	runIDs := make([]string, len(result.Runs))
	for i := range result.Runs {
		runIDs[i] = result.Runs[i].RunID
	}

	hasHistoryMap, err := u.tsRepo.HasHistoryBatch(runIDs)
	if err != nil {
		return nil, err
	}

	for i := range result.Runs {
		setHasReport(&result.Runs[i], hasHistoryMap[result.Runs[i].RunID])
		normalizeRunStatus(&result.Runs[i])
		result.Runs[i].RoundTimeValues()
	}

	return result, nil
}

func (u *Usecase) GetScheduledRunExecutions(scheduledRunID string, page, pageSize int) (*ExecutionsPaginatedResponse, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}

	runIDs, total, err := u.repo.GetRunsByScheduledRunIDPaginated(scheduledRunID, page, pageSize)
	if err != nil {
		return nil, err
	}

	if len(runIDs) == 0 {
		return &ExecutionsPaginatedResponse{Runs: []domanalytics.Run{}, Total: total, Page: page, PageSize: pageSize}, nil
	}

	rawRuns, err := u.repo.ListRunsByIDs(runIDs)
	if err != nil {
		return nil, err
	}

	// Build a lookup map so we can reassemble in the original paginated order.
	runByID := make(map[string]domanalytics.Run, len(rawRuns))
	for _, r := range rawRuns {
		runByID[r.RunID] = r
	}

	runs := make([]domanalytics.Run, 0, len(runIDs))
	for _, id := range runIDs {
		r, ok := runByID[id]
		if !ok {
			continue
		}
		normalizeRunStatus(&r)
		r.RoundTimeValues()
		runs = append(runs, r)
	}

	if len(runs) > 0 {
		runIDsForHistory := make([]string, len(runs))
		for i := range runs {
			runIDsForHistory[i] = runs[i].RunID
		}
		hasHistoryMap, err := u.tsRepo.HasHistoryBatch(runIDsForHistory)
		if err == nil {
			for i := range runs {
				setHasReport(&runs[i], hasHistoryMap[runs[i].RunID])
			}
		}
	}

	return &ExecutionsPaginatedResponse{
		Runs:     runs,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (u *Usecase) GetRunHistory(runID string) ([]domanalytics.HistoryData, error) {
	return u.tsRepo.GetRunHistory(runID)
}

func (u *Usecase) GetRunRequestStats(runID string, scenarioRole string) ([]domanalytics.RequestStat, error) {
	stats, err := u.repo.GetRunRequestStats(runID)
	if err != nil {
		return nil, err
	}
	if scenarioRole == "" {
		return stats, nil
	}
	// Filter stats by scenario role
	var filtered []domanalytics.RequestStat
	for _, stat := range stats {
		if stat.ScenarioRole == scenarioRole {
			filtered = append(filtered, stat)
		}
	}
	return filtered, nil
}

// RunWithStats bundles a run summary with its per-route request statistics.
type RunWithStats struct {
	Run   *domanalytics.Run          `json:"run"`
	Stats []domanalytics.RequestStat `json:"stats"`
}

// GetRunsBatch fetches summary + stats for multiple run IDs in 2 bulk queries.
var runRangePattern = regexp.MustCompile(`^(run_\w+)-(run_\w+)$`)

// ExpandRunRanges parses a compact runs string (e.g. "run_A-run_B,run_C") and returns all matching run IDs.
// Range segments ("run_A-run_B") expand to all run IDs in [fromID, toID] sorted by run_id.
func (u *Usecase) ExpandRunRanges(rangesStr string) []string {
	seen := make(map[string]struct{})
	var result []string

	for _, segment := range strings.Split(rangesStr, ",") {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		if m := runRangePattern.FindStringSubmatch(segment); m != nil {
			fromID, toID := m[1], m[2]
			ids, err := u.repo.ListRunIDsInRange(fromID, toID)
			if err != nil {
				continue
			}
			for _, id := range ids {
				if _, ok := seen[id]; !ok {
					seen[id] = struct{}{}
					result = append(result, id)
				}
			}
		} else {
			if _, ok := seen[segment]; !ok {
				seen[segment] = struct{}{}
				result = append(result, segment)
			}
		}
	}
	return result
}

func (u *Usecase) GetRunsBatch(runIDs []string) map[string]*RunWithStats {
	if len(runIDs) == 0 {
		return map[string]*RunWithStats{}
	}

	runs, err := u.repo.ListRunsByIDs(runIDs)
	if err != nil || len(runs) == 0 {
		return map[string]*RunWithStats{}
	}

	runIDList := make([]string, len(runs))
	for i := range runs {
		runIDList[i] = runs[i].RunID
	}
	hasHistoryMap, _ := u.tsRepo.HasHistoryBatch(runIDList)

	for i := range runs {
		setHasReport(&runs[i], hasHistoryMap[runs[i].RunID])
		normalizeRunStatus(&runs[i])
		runs[i].RoundTimeValues()
	}

	primaryIDs := make([]uint, len(runs))
	for i, r := range runs {
		primaryIDs[i] = r.ID
	}
	statsByPrimary, _ := u.repo.GetRequestStatsByPrimaryIDs(primaryIDs)

	out := make(map[string]*RunWithStats, len(runs))
	for i := range runs {
		r := &runs[i]
		stats := statsByPrimary[r.ID]
		if stats == nil {
			stats = []domanalytics.RequestStat{}
		}
		out[r.RunID] = &RunWithStats{Run: r, Stats: stats}
	}
	return out
}

func (u *Usecase) GetRunErrorEvents(runID string) ([]domanalytics.ErrorEvent, error) {
	return u.tsRepo.GetRunErrorEvents(runID)
}

func (u *Usecase) GetRunErrorEventsPaginated(runID string, offset, limit int) (map[string]interface{}, error) {
	cacheKey := fmt.Sprintf("%s:%d:%d", runID, offset, limit)
	if cached, ok := u.errorPageCache.get(cacheKey); ok {
		return cached, nil
	}

	events, err := u.tsRepo.GetRunErrorEventsPaginated(runID, offset, limit)
	if err != nil {
		return nil, err
	}

	total, err := u.tsRepo.GetRunErrorEventsCount(runID)
	if err != nil {
		total = 0
	}

	result := map[string]interface{}{
		"events": events,
		"total":  total,
		"offset": offset,
		"limit":  limit,
	}
	u.errorPageCache.set(cacheKey, result)
	return result, nil
}

func (u *Usecase) DeleteRun(runID string) error {
	if u.coordinator != nil {
		// Shard records outlive the run's execution (they are its per-shard
		// analytics), so they have to be cleared with the run itself or they
		// leak forever.
		if err := u.coordinator.DeleteShardsForRun(runID); err != nil {
			log.Warnw("could not delete shard records", "run_id", runID, "error", err)
		}
	}
	if err := u.tsRepo.DeleteRunData(runID); err != nil {
		return err
	}
	return u.repo.DeleteRun(runID)
}

// BulkDeleteScheduledRunExecutions deletes all execution runs for a scheduled run in two DB
// round-trips (one Postgres bulk DELETE, one ClickHouse bulk DELETE) instead of 2*N.
func (u *Usecase) BulkDeleteScheduledRunExecutions(scheduledRunID string) error {
	runIDs, err := u.repo.DeleteRunsByScheduledRunID(scheduledRunID)
	if err != nil {
		return err
	}
	if len(runIDs) == 0 {
		return nil
	}
	return u.tsRepo.DeleteRunDataBatch(runIDs)
}

func (u *Usecase) CountRuns() (int64, error) {
	return u.repo.CountRuns()
}

type clientRequestRepository interface {
	GetRunByClientRequestID(clientRequestID string) (*domanalytics.Run, error)
}

func (u *Usecase) CreateRun(request CreateRunRequest, clientRequestID string) (*domanalytics.Run, bool, error) {
	clientRequestID = strings.TrimSpace(clientRequestID)
	if clientRequestID == "" {
		return nil, false, runValidationErrorf("idempotency key is required")
	}
	if len(clientRequestID) > 255 {
		return nil, false, runValidationErrorf("idempotency key must not exceed 255 characters")
	}
	repo, ok := u.repo.(clientRequestRepository)
	if !ok {
		return nil, false, fmt.Errorf("run repository does not support idempotency")
	}
	if existing, err := repo.GetRunByClientRequestID(clientRequestID); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, domanalytics.ErrRunNotFound) {
		return nil, false, err
	}

	run, err := u.createRunDraft(request, nil, &clientRequestID)
	if err != nil {
		if existing, lookupErr := repo.GetRunByClientRequestID(clientRequestID); lookupErr == nil {
			return existing, false, nil
		}
		return nil, false, err
	}
	runCopy := *run
	u.StartRunExecution(&runCopy, request)
	return run, true, nil
}

func (u *Usecase) CancelRun(runID string) error {
	run, err := u.GetRun(runID)
	if err != nil {
		return err
	}
	if run.Status != domanalytics.RunStatusRunning {
		return domanalytics.ErrRunNotRunning
	}
	u.CancelOnFleet(runID)
	if !u.contextManager.Cancel(runID) {
		return domanalytics.ErrRunCancellationFailed
	}
	return nil
}

func (u *Usecase) CreateRunDraft(request CreateRunRequest, scheduledRunID *string) (*domanalytics.Run, error) {
	return u.createRunDraft(request, scheduledRunID, nil)
}

func (u *Usecase) createRunDraft(request CreateRunRequest, scheduledRunID *string, clientRequestID *string) (*domanalytics.Run, error) {
	if err := validateCreateRunRequest(request); err != nil {
		return nil, err
	}

	configBytes, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}

	storedDurationSeconds := request.LoadShape.DurationSeconds
	if request.Kind == domexec.KindComposite {
		storedDurationSeconds = calcTotalDuration(request)
	}

	run := &domanalytics.Run{
		RunID:           buildRunID(),
		Name:            buildRunName(request),
		Description:     strings.TrimSpace(request.Description),
		Status:          domanalytics.RunStatusQueued,
		Kind:            strings.TrimSpace(request.Kind),
		TargetURL:       strings.TrimSpace(request.TargetURL),
		LoadProfile:     strings.TrimSpace(request.LoadProfile),
		LoadMode:        strings.TrimSpace(request.LoadMode),
		LoadValue:       request.LoadShape.LoadValue,
		RampUpSeconds:   request.LoadShape.RampUpSeconds,
		DurationSeconds: storedDurationSeconds,
		ConfigJSON:      string(configBytes),
		ProjectID:       request.ProjectID,
		ServiceID:       request.ServiceID,
		ScheduledRunID:  scheduledRunID,
		ClientRequestID: clientRequestID,
	}

	if err := u.repo.CreateRun(run); err != nil {
		return nil, err
	}

	return run, nil
}

func (u *Usecase) StartRunExecution(run *domanalytics.Run, request CreateRunRequest) {
	go u.executeRun(run, request)
}

// updateRunStatus updates the run status and ended time, then persists to repository.
func (u *Usecase) updateRunStatus(run *domanalytics.Run, status string) {
	run.Status = status
	now := time.Now()
	run.EndedAt = &now
	_ = u.repo.UpdateRun(run)
}

func (u *Usecase) executeRun(run *domanalytics.Run, request CreateRunRequest) {
	startedAt := time.Now()
	run.Status = domanalytics.RunStatusRunning
	run.StartedAt = &startedAt
	if err := u.repo.UpdateRun(run); err != nil {
		return
	}

	// Convert DTO to domain execution plan. A plan that cannot be built is a
	// run that has already failed — it must not sit at RUNNING forever.
	plan, err := u.buildExecutionPlan(request)
	if err != nil {
		log.Errorw("build execution plan", "run_id", run.RunID, "error", err)
		u.updateRunStatus(run, domanalytics.RunStatusFailed)
		return
	}

	// Thread run ID into plan so runners can self-register for live progress
	plan.RunID = run.RunID

	// Load dataset rows if a dataset is attached to this run
	if request.DatasetID != "" && u.datasetRepo != nil {
		lookupCtx, lookupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer lookupCancel()
		if ds, err := u.datasetRepo.GetByDatasetID(lookupCtx, request.DatasetID); err != nil {
			log.Warnw("failed to load dataset", "run_id", run.RunID, "dataset_id", request.DatasetID, "error", err)
		} else {
			var rawRows []map[string]any
			if jsonErr := json.Unmarshal([]byte(ds.RowsJSON), &rawRows); jsonErr != nil {
				log.Warnw("failed to unmarshal dataset rows", "run_id", run.RunID, "error", jsonErr)
			} else {
				strRows := make([]map[string]string, 0, len(rawRows))
				for _, row := range rawRows {
					sr := make(map[string]string, len(row))
					for k, v := range row {
						sr[k] = fmt.Sprintf("%v", v)
					}
					strRows = append(strRows, sr)
				}
				plan.DatasetRows = strRows
			}
		}
	}

	// Look up runner for protocol
	runner, ok := u.runners.Get(plan.Kind)
	if !ok {
		u.updateRunStatus(run, domanalytics.RunStatusFailed)
		return
	}

	// Execute with timeout — for composite runs, calculate the max of (start_after + duration) across all sub-runs
	totalSeconds := calcTotalDuration(request)
	// Add buffer for global hooks (pre + post max 10 min each) and staggered start
	if request.Kind == domexec.KindComposite {
		totalSeconds += 600 // 10 min buffer for hooks
	}
	// The deadline is a backstop, not the schedule: every runner stops itself
	// once the requested duration has elapsed. A deadline of exactly the
	// duration expires first, because runners start their clock after setup.
	// A distributed shard that finished normally was then reported aborted,
	// and the master stopped waiting at the moment worker results were due.
	deadlineSec := totalSeconds + runDeadlineGraceSec
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(deadlineSec)*time.Second)
	defer cancel()

	// Store context cancel function so it can be cancelled externally
	u.contextManager.Store(run.RunID, cancel)
	defer u.contextManager.Delete(run.RunID)

	execResult, err := u.execute(ctx, runner, plan, deadlineSec)

	// A user stop wins over whatever error the cancellation itself produced.
	// The distributed path reports "no shard reported a result" when a run is
	// stopped before its first shard reports; without this check the run would
	// be recorded FAILED, blaming the load generator for a decision the user
	// made.
	if ctx.Err() == context.Canceled {
		u.updateRunStatus(run, domanalytics.RunStatusStopped)
		return
	}
	if err != nil {
		u.updateRunStatus(run, domanalytics.RunStatusFailed)
		return
	}

	// Map execution result back to analytics entities
	if err := u.persistExecutionResult(run, execResult); err != nil {
		u.updateRunStatus(run, domanalytics.RunStatusFailed)
		return
	}
}

// execute runs a plan, distributing it across the worker fleet when one is
// configured and falling back to in-process execution otherwise.
//
// The fallback is not just a convenience: it is the same code path a
// single-pod deployment has always taken, so the non-distributed case stays
// the one exercised by every existing test.
func (u *Usecase) execute(ctx context.Context, runner domexec.Runner, plan domexec.Plan, deadlineSec int) (domexec.Result, error) {
	if u.coordinator == nil {
		return runner.Execute(ctx, plan)
	}

	masterPlan, handle, err := u.coordinator.Distribute(ctx, plan, deadlineSec)
	if err != nil {
		// No capacity anywhere. Falling back to a full in-process run would
		// silently generate the whole load on the one pod the planner just
		// judged unable to take it, so this fails loudly instead.
		log.Errorw("distribute run", "run_id", plan.RunID, "error", err)
		return domexec.Result{}, err
	}
	if handle == nil {
		// Lone master: nothing was distributed.
		return runner.Execute(ctx, masterPlan)
	}
	defer handle.Release()

	log.Infow("run distributed across fleet",
		"run_id", plan.RunID, "shards", handle.ShardCount(), "master_generates", handle.MasterRuns())

	// The master's shard, when it has one, goes through the ordinary runner —
	// and its live snapshot is published to the coordinator so the merged
	// progress view includes it.
	if handle.MasterRuns() {
		stopMirror := u.mirrorMasterSnapshots(plan.RunID, handle)
		result, execErr := runner.Execute(ctx, masterPlan)
		close(stopMirror)

		status := domfleet.ShardCompleted
		if execErr != nil {
			status = domfleet.ShardFailed
			result = domexec.Result{Status: domanalytics.RunStatusFailed}
		} else if ctx.Err() != nil {
			status = domfleet.ShardAborted
		}
		handle.RecordMasterResult(status, result)
	}

	merged, missing, err := handle.Wait(ctx)

	// Teardown runs on the master once every shard has reported, for the same
	// reason setup does: one pod's post-hook must not drop fixtures the others
	// are still using. Deliberately on a fresh context — ctx may already be
	// cancelled (user stop, deadline), and cleanup still has to happen.
	postCtx, postCancel := context.WithTimeout(context.Background(), 10*time.Minute)
	handle.RunPostHook(postCtx, plan)
	postCancel()

	if err != nil {
		return domexec.Result{}, err
	}
	if len(missing) > 0 {
		log.Errorw("run finished with missing shards",
			"run_id", plan.RunID, "missing_shards", missing)
	}
	return merged, nil
}

// mirrorMasterSnapshots republishes the master's own live progress into the
// coordinator once per second, so the merged progress endpoint reports the whole
// run rather than only the workers' share. Returns a channel to close when done.
func (u *Usecase) mirrorMasterSnapshots(runID string, handle domfleet.RunHandle) chan struct{} {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if snap, ok := u.progressRegistry.GetSnapshot(runID); ok {
					handle.RecordMasterSnapshot(snap)
				}
			}
		}
	}()
	return stop
}

func (u *Usecase) persistExecutionResult(run *domanalytics.Run, result domexec.Result) error {
	// Convert routes to request stats
	requestStats := make([]domanalytics.RequestStat, 0, len(result.Routes))
	for _, route := range result.Routes {
		preferredTimes := domexec.PreferredLatencyTimes(route.MessageTimesMS, route.HandshakeTimesMS, route.ResponseTimesMS)
		preferredPassTimes := domexec.PreferredLatencyTimes(route.PassMessageTimesMS, route.PassHandshakeTimesMS, route.PassResponseTimesMS)
		preferredFailTimes := domexec.PreferredLatencyTimes(route.FailMessageTimesMS, route.FailHandshakeTimesMS, route.FailResponseTimesMS)
		// Calculate all percentiles in one sort pass
		percData := percentiles(preferredTimes, 50, 66, 75, 80, 90, 95, 98, 99, 99.9, 99.99, 100)

		avgContentSize := 0.0
		if route.Requests > 0 {
			avgContentSize = float64(route.ContentSizeBytes) / float64(route.Requests)
		}

		durationSec := run.DurationSeconds
		if durationSec <= 0 {
			durationSec = 1
		}

		requestStats = append(requestStats, domanalytics.RequestStat{
			RunID:            run.ID,
			Type:             route.Method,
			Name:             route.Path,
			ScenarioRole:     route.ScenarioRole,
			Requests:         route.Requests,
			Failures:         route.Failures,
			HandshakeCount:   route.HandshakeCount,
			MessageCount:     route.MessageCount,
			Median:           percData[50],
			Avg:              average(preferredTimes),
			Min:              minFloat(preferredTimes),
			Max:              maxFloat(preferredTimes),
			ContentSize:      avgContentSize,
			ReqPerSec:        float64(route.Requests) / float64(durationSec),
			FailPerSec:       float64(route.Failures) / float64(durationSec),
			P50:              percData[50],
			P66:              percData[66],
			P75:              percData[75],
			P80:              percData[80],
			P90:              percData[90],
			P95:              percData[95],
			P98:              percData[98],
			P99:              percData[99],
			P999:             percData[99.9],
			P9999:            percData[99.99],
			P100:             percData[100],
			PassP50:          percentile(preferredPassTimes, 50),
			PassP75:          percentile(preferredPassTimes, 75),
			PassP95:          percentile(preferredPassTimes, 95),
			PassP99:          percentile(preferredPassTimes, 99),
			FailP50:          percentile(preferredFailTimes, 50),
			FailP75:          percentile(preferredFailTimes, 75),
			FailP95:          percentile(preferredFailTimes, 95),
			FailP99:          percentile(preferredFailTimes, 99),
			HandshakeAvg:     average(route.HandshakeTimesMS),
			HandshakeP50:     percentile(route.HandshakeTimesMS, 50),
			HandshakeP75:     percentile(route.HandshakeTimesMS, 75),
			HandshakeP95:     percentile(route.HandshakeTimesMS, 95),
			HandshakeP99:     percentile(route.HandshakeTimesMS, 99),
			HandshakePassP50: percentile(route.PassHandshakeTimesMS, 50),
			HandshakePassP75: percentile(route.PassHandshakeTimesMS, 75),
			HandshakePassP95: percentile(route.PassHandshakeTimesMS, 95),
			HandshakePassP99: percentile(route.PassHandshakeTimesMS, 99),
			HandshakeFailP50: percentile(route.FailHandshakeTimesMS, 50),
			HandshakeFailP75: percentile(route.FailHandshakeTimesMS, 75),
			HandshakeFailP95: percentile(route.FailHandshakeTimesMS, 95),
			HandshakeFailP99: percentile(route.FailHandshakeTimesMS, 99),
			MessageAvg:       average(route.MessageTimesMS),
			MessageP50:       percentile(route.MessageTimesMS, 50),
			MessageP75:       percentile(route.MessageTimesMS, 75),
			MessageP95:       percentile(route.MessageTimesMS, 95),
			MessageP99:       percentile(route.MessageTimesMS, 99),
			MessagePassP50:   percentile(route.PassMessageTimesMS, 50),
			MessagePassP75:   percentile(route.PassMessageTimesMS, 75),
			MessagePassP95:   percentile(route.PassMessageTimesMS, 95),
			MessagePassP99:   percentile(route.PassMessageTimesMS, 99),
			MessageFailP50:   percentile(route.FailMessageTimesMS, 50),
			MessageFailP75:   percentile(route.FailMessageTimesMS, 75),
			MessageFailP95:   percentile(route.FailMessageTimesMS, 95),
			MessageFailP99:   percentile(route.FailMessageTimesMS, 99),
		})
	}

	if err := u.repo.CreateRequestStats(requestStats); err != nil {
		return err
	}

	// Convert history to time-series records
	historyData := make([]domanalytics.HistoryData, 0, len(result.History))
	for _, point := range result.History {
		preferredTimes := domexec.PreferredLatencyTimes(point.MessageTimesMS, point.HandshakeTimesMS, point.ResponseTimesMS)
		preferredPassTimes := domexec.PreferredLatencyTimes(point.PassMessageTimesMS, point.PassHandshakeTimesMS, point.PassResponseTimesMS)
		preferredFailTimes := domexec.PreferredLatencyTimes(point.FailMessageTimesMS, point.FailHandshakeTimesMS, point.FailResponseTimesMS)
		historyData = append(historyData, domanalytics.HistoryData{
			RunID:            run.ID,
			Timestamp:        point.Timestamp,
			UserCount:        point.UserCount,
			ReqPerSec:        float64(point.Requests),
			FailuresPerSec:   float64(point.Failures),
			Median:           percentile(preferredTimes, 50),
			Avg:              average(preferredTimes),
			Min:              minFloat(preferredTimes),
			Max:              maxFloat(preferredTimes),
			P50:              percentile(preferredTimes, 50),
			P75:              percentile(preferredTimes, 75),
			P95:              percentile(preferredTimes, 95),
			P99:              percentile(preferredTimes, 99),
			PassP50:          percentile(preferredPassTimes, 50),
			PassP75:          percentile(preferredPassTimes, 75),
			PassP95:          percentile(preferredPassTimes, 95),
			PassP99:          percentile(preferredPassTimes, 99),
			FailP50:          percentile(preferredFailTimes, 50),
			FailP75:          percentile(preferredFailTimes, 75),
			FailP95:          percentile(preferredFailTimes, 95),
			FailP99:          percentile(preferredFailTimes, 99),
			HandshakeP50:     percentile(point.HandshakeTimesMS, 50),
			HandshakeP75:     percentile(point.HandshakeTimesMS, 75),
			HandshakeP95:     percentile(point.HandshakeTimesMS, 95),
			HandshakeP99:     percentile(point.HandshakeTimesMS, 99),
			HandshakePassP50: percentile(point.PassHandshakeTimesMS, 50),
			HandshakePassP75: percentile(point.PassHandshakeTimesMS, 75),
			HandshakePassP95: percentile(point.PassHandshakeTimesMS, 95),
			HandshakePassP99: percentile(point.PassHandshakeTimesMS, 99),
			HandshakeFailP50: percentile(point.FailHandshakeTimesMS, 50),
			HandshakeFailP75: percentile(point.FailHandshakeTimesMS, 75),
			HandshakeFailP95: percentile(point.FailHandshakeTimesMS, 95),
			HandshakeFailP99: percentile(point.FailHandshakeTimesMS, 99),
			MessageP50:       percentile(point.MessageTimesMS, 50),
			MessageP75:       percentile(point.MessageTimesMS, 75),
			MessageP95:       percentile(point.MessageTimesMS, 95),
			MessageP99:       percentile(point.MessageTimesMS, 99),
			MessagePassP50:   percentile(point.PassMessageTimesMS, 50),
			MessagePassP75:   percentile(point.PassMessageTimesMS, 75),
			MessagePassP95:   percentile(point.PassMessageTimesMS, 95),
			MessagePassP99:   percentile(point.PassMessageTimesMS, 99),
			MessageFailP50:   percentile(point.FailMessageTimesMS, 50),
			MessageFailP75:   percentile(point.FailMessageTimesMS, 75),
			MessageFailP95:   percentile(point.FailMessageTimesMS, 95),
			MessageFailP99:   percentile(point.FailMessageTimesMS, 99),
			ScheduledRunID:   run.ScheduledRunID,
		})
	}

	if err := u.tsRepo.CreateHistory(run.RunID, historyData); err != nil {
		return err
	}

	// Persist error events
	if len(result.ErrorEvents) > 0 {
		events := make([]domanalytics.ErrorEvent, len(result.ErrorEvents))
		for i, e := range result.ErrorEvents {
			events[i] = domanalytics.ErrorEvent{
				RunID:          run.RunID,
				Timestamp:      e.Timestamp,
				RouteMethod:    e.Method,
				RoutePath:      e.Path,
				StatusCode:     e.StatusCode,
				ResponseTimeMS: e.ResponseTimeMS,
				RequestHeaders:  e.RequestHeaders,
				QueryParams:     e.QueryParams,
				RequestBody:     e.RequestBody,
				ResponseBody:    e.ResponseBody,
				ResponseHeaders: e.ResponseHeaders,
			}
		}
		if err := u.tsRepo.CreateErrorEvents(run.RunID, events); err != nil {
			return err
		}
	}

	// Update run with final metrics
	totalRequests := 0
	totalFailures := 0
	allTimes := make([]float64, 0)
	for _, route := range result.Routes {
		totalRequests += route.Requests
		totalFailures += route.Failures
		allTimes = append(allTimes, domexec.PreferredLatencyTimes(route.MessageTimesMS, route.HandshakeTimesMS, route.ResponseTimesMS)...)
	}

	run.Status = result.Status
	run.TotalRequests = totalRequests
	run.Failures = totalFailures
	run.MedianTime = percentile(allTimes, 50)
	run.AvgTime = average(allTimes)
	run.MinTime = minFloat(allTimes)
	run.MaxTime = maxFloat(allTimes)
	run.SLAPassed = result.SLAPassed
	run.SLAFailed = result.SLAFailed
	now := time.Now()
	run.EndedAt = &now

	return u.repo.UpdateRun(run)
}

func buildRouteDefinition(r RouteDefinitionRequest) (domexec.RouteDefinition, error) {
	extractors := make([]domexec.Extractor, len(r.Extractors))
	for i, e := range r.Extractors {
		// Validate extractor rule at config time (fail fast, prevent ReDoS at runtime)
		if err := domexec.ValidateExtractorRule(e.Source, e.Rule); err != nil {
			return domexec.RouteDefinition{}, fmt.Errorf("invalid extractor %q: %w", e.VarName, err)
		}
		extractors[i] = domexec.Extractor{Source: e.Source, Rule: e.Rule, VarName: e.VarName}
	}
	injections := make([]domexec.Injection, len(r.Injections))
	for i, inj := range r.Injections {
		injections[i] = domexec.Injection{Into: inj.Into, Key: inj.Key, VarName: inj.VarName}
	}
	bodyParams := make([]domexec.BodyParam, len(r.BodyParams))
	for i, bp := range r.BodyParams {
		bodyParams[i] = domexec.BodyParam{Name: bp.Name, Values: bp.Values}
	}
	validators := make([]domexec.Validator, len(r.Validators))
	for i, v := range r.Validators {
		// Validate validator rule at config time
		if v.Type == domexec.ValidatorTypeRegex {
			if _, err := regexp.Compile(v.Rule); err != nil {
				return domexec.RouteDefinition{}, fmt.Errorf("invalid regex validator: %w", err)
			}
		}
		validators[i] = domexec.Validator{Type: v.Type, Rule: v.Rule}
	}
	return domexec.RouteDefinition{
		Method:            r.Method,
		Path:              r.Path,
		Scheme:            r.Scheme,
		HTTPVersion:       r.HTTPVersion,
		Headers:           r.Headers,
		QueryParams:       r.QueryParams,
		PathParams:        r.PathParams,
		BodyPayload:       r.BodyPayload,
		BodyTemplate:      r.BodyTemplate,
		BodyParams:        bodyParams,
		Weight:            r.Weight,
		Encoding:          r.Encoding,
		MessageIntervalMS: r.MessageIntervalMS,
		ReadTimeoutMS:     r.ReadTimeoutMS,
		TimeoutMS:         r.TimeoutMS,
		RotateOnReconnect: r.RotateOnReconnect,
		CloseCode:         r.CloseCode,
		CloseReason:       r.CloseReason,
		HoldConnection:    r.HoldConnection,
		SLA: domexec.RouteSLA{
			ExpectedStatusCode: r.SuccessCriteria.ExpectedStatusCode,
			P99LatencyMS:       r.SuccessCriteria.P99LatencyMS,
		},
		Extractors: extractors,
		Injections: injections,
		Validators: validators,
	}, nil
}

func (u *Usecase) buildExecutionPlan(req CreateRunRequest) (domexec.Plan, error) {
	// Timing and concurrency are unsigned concepts; a negative value is a
	// caller bug that would otherwise surface as silently weird shard math
	// (splitValue clamps it to 0) or a sub-run that starts in the past.
	if req.LoadShape.MaxConcurrency < 0 {
		return domexec.Plan{}, fmt.Errorf("max_concurrency must not be negative (got %d)", req.LoadShape.MaxConcurrency)
	}
	for _, sr := range req.SubRuns {
		if sr.StartAfterSeconds < 0 {
			return domexec.Plan{}, fmt.Errorf("sub-run %q: start_after_seconds must not be negative (got %d)", sr.Name, sr.StartAfterSeconds)
		}
		if sr.LoadShape.MaxConcurrency < 0 {
			return domexec.Plan{}, fmt.Errorf("sub-run %q: max_concurrency must not be negative (got %d)", sr.Name, sr.LoadShape.MaxConcurrency)
		}
	}

	routes := make([]domexec.RouteDefinition, len(req.Routes))
	for i, r := range req.Routes {
		route, err := buildRouteDefinition(r)
		if err != nil {
			return domexec.Plan{}, err
		}
		routes[i] = route
	}

	scenarios := []domexec.Scenario{}
	for _, s := range req.Scenarios {
		// Validate scenario role
		role := strings.TrimSpace(s.Role)
		if role != domexec.RolePre && role != domexec.RolePost {
			continue // Skip invalid roles (only pre/post are valid)
		}
		scenarioRoutes := make([]domexec.RouteDefinition, len(s.Routes))
		for j, r := range s.Routes {
			route, err := buildRouteDefinition(r)
			if err != nil {
				return domexec.Plan{}, err
			}
			scenarioRoutes[j] = route
		}
		scenarios = append(scenarios, domexec.Scenario{
			Role:      role,
			Label:     s.Label,
			Order:     s.Order,
			TargetURL: strings.TrimSpace(s.TargetURL),
			Routes:    scenarioRoutes,
		})
	}

	wsFailureThreshold := req.WebSocketFailurePercentage
	if wsFailureThreshold <= 0 {
		wsFailureThreshold = 5 // Default 5%
	}

	plan := domexec.Plan{
		Kind:                       strings.TrimSpace(req.Kind),
		TargetURL:                  strings.TrimSpace(req.TargetURL),
		LoadProfile:                strings.TrimSpace(req.LoadProfile),
		LoadMode:                   strings.TrimSpace(req.LoadMode),
		LoadValue:                  req.LoadShape.LoadValue,
		MaxConcurrency:             req.LoadShape.MaxConcurrency,
		RampUpSeconds:              req.LoadShape.RampUpSeconds,
		DurationSeconds:            req.LoadShape.DurationSeconds,
		Routes:                     routes,
		Scenarios:                  scenarios,
		WarmupDurationSec:          req.LoadShape.WarmupDurationSec,
		WarmupRPS:                  req.LoadShape.WarmupRPS,
		WarmupWorkers:              req.LoadShape.WarmupWorkers,
		WebSocketFailurePercentage: wsFailureThreshold,
	}

	// Parse global pre-hook
	if req.GlobalPreHook != nil {
		hook, err := buildGlobalHook(*req.GlobalPreHook)
		if err != nil {
			return domexec.Plan{}, err
		}
		plan.GlobalPreHook = &hook
	}

	// Parse global post-hook
	if req.GlobalPostHook != nil {
		hook, err := buildGlobalHook(*req.GlobalPostHook)
		if err != nil {
			return domexec.Plan{}, err
		}
		plan.GlobalPostHook = &hook
	}

	// Parse sub-runs for composite kind
	for _, sr := range req.SubRuns {
		subRoutes := make([]domexec.RouteDefinition, len(sr.Routes))
		for j, r := range sr.Routes {
			route, err := buildRouteDefinition(r)
			if err != nil {
				return domexec.Plan{}, err
			}
			subRoutes[j] = route
		}
		subScenarios := []domexec.Scenario{}
		for _, s := range sr.Scenarios {
			role := strings.TrimSpace(s.Role)
			if role != domexec.RolePre && role != domexec.RolePost {
				continue
			}
			scenarioRoutes := make([]domexec.RouteDefinition, len(s.Routes))
			for k, r := range s.Routes {
				route, err := buildRouteDefinition(r)
				if err != nil {
					return domexec.Plan{}, err
				}
				scenarioRoutes[k] = route
			}
			subScenarios = append(subScenarios, domexec.Scenario{
				Role:      role,
				Label:     s.Label,
				Order:     s.Order,
				TargetURL: strings.TrimSpace(s.TargetURL),
				Routes:    scenarioRoutes,
			})
		}
		plan.SubRuns = append(plan.SubRuns, domexec.SubRun{
			Name:              sr.Name,
			Kind:              strings.TrimSpace(sr.Kind),
			TargetURL:         strings.TrimSpace(sr.TargetURL),
			LoadMode:          strings.TrimSpace(sr.LoadMode),
			LoadValue:         sr.LoadShape.LoadValue,
			MaxConcurrency:    sr.LoadShape.MaxConcurrency,
			RampUpSeconds:     sr.LoadShape.RampUpSeconds,
			DurationSeconds:   sr.LoadShape.DurationSeconds,
			WarmupDurationSec: sr.LoadShape.WarmupDurationSec,
			WarmupRPS:         sr.LoadShape.WarmupRPS,
			WarmupWorkers:     sr.LoadShape.WarmupWorkers,
			WebSocketFailurePercentage: func() int {
				if sr.WebSocketFailurePercentage <= 0 {
					return 5
				}
				return sr.WebSocketFailurePercentage
			}(),
			StartAfterSeconds: sr.StartAfterSeconds,
			Routes:            subRoutes,
			Scenarios:         subScenarios,
		})
	}

	return plan, nil
}

// buildGlobalHook converts a GlobalHookRequest into a domain GlobalHook.
func buildGlobalHook(req GlobalHookRequest) (domexec.GlobalHook, error) {
	routes := make([]domexec.RouteDefinition, len(req.Routes))
	for i, r := range req.Routes {
		route, err := buildRouteDefinition(r)
		if err != nil {
			return domexec.GlobalHook{}, err
		}
		routes[i] = route
	}
	return domexec.GlobalHook{
		Kind:           req.Kind,
		TargetURL:      strings.TrimSpace(req.TargetURL),
		TimeoutSeconds: req.TimeoutSeconds,
		RetryCount:     req.RetryCount,
		AbortOnFailure: req.AbortOnFailure,
		Routes:         routes,
	}, nil
}

func buildRunID() string {
	now := time.Now().UTC()
	return fmt.Sprintf(
		"run_%s_%09d",
		now.Format("20060102_150405"),
		now.Nanosecond(),
	)
}

func buildRunName(request CreateRunRequest) string {
	name := strings.TrimSpace(request.Name)
	if name != "" {
		return name
	}

	kind := strings.TrimSpace(request.Kind)
	if kind == "" {
		kind = "http"
	}

	return fmt.Sprintf("%s load test", strings.ToUpper(kind[:1])+kind[1:])
}

// RunValidationError is returned for invalid request fields so the delivery layer can respond with 400.
type RunValidationError struct{ msg string }

func (e RunValidationError) Error() string { return e.msg }

func runValidationErrorf(format string, args ...any) RunValidationError {
	return RunValidationError{msg: fmt.Sprintf(format, args...)}
}

// ValidateCreateRunRequest exposes the shared create-run validation for
// scheduled-run orchestration and other call sites that need parity with the
// immediate run endpoint.
func ValidateCreateRunRequest(request CreateRunRequest) error {
	return validateCreateRunRequest(request)
}

func validateCreateRunRequest(request CreateRunRequest) error {
	if utf8.RuneCountInString(request.Description) > domanalytics.MaxDescriptionLength {
		return runValidationErrorf(
			"description must be at most %d characters",
			domanalytics.MaxDescriptionLength,
		)
	}

	kind := strings.TrimSpace(request.Kind)
	if kind == "" {
		return runValidationErrorf("kind is required")
	}

	if !slices.Contains([]string{domexec.KindHTTP, domexec.KindGRPC, domexec.KindWebSocket, domexec.KindComposite}, kind) {
		return runValidationErrorf("kind must be one of: http, grpc, websocket, composite")
	}

	isComposite := kind == domexec.KindComposite

	if isComposite {
		if len(request.SubRuns) == 0 {
			return runValidationErrorf("sub_runs is required for composite kind")
		}
		for i, sr := range request.SubRuns {
			subKind := strings.TrimSpace(sr.Kind)
			if !slices.Contains([]string{domexec.KindHTTP, domexec.KindGRPC, domexec.KindWebSocket}, subKind) {
				return runValidationErrorf("sub_runs[%d].kind must be one of: http, grpc, websocket", i)
			}
			if err := validateAbsoluteTargetURL(fmt.Sprintf("sub_runs[%d].target_url", i), sr.TargetURL); err != nil {
				return err
			}
			if err := validateLoadSettings(
				fmt.Sprintf("sub_runs[%d].load_mode", i),
				fmt.Sprintf("sub_runs[%d].load_shape", i),
				sr.LoadMode,
				sr.LoadShape,
			); err != nil {
				return err
			}
			if err := validateRouteDefinitions(
				fmt.Sprintf("sub_runs[%d].routes", i),
				sr.Routes,
				subKind == domexec.KindWebSocket,
				subKind == domexec.KindWebSocket,
			); err != nil {
				return err
			}
			if err := validateScenarioDefinitions(
				fmt.Sprintf("sub_runs[%d].scenarios", i),
				sr.Scenarios,
				subKind == domexec.KindWebSocket,
			); err != nil {
				return err
			}
		}
		return validateGlobalHooks(request)
	}

	if err := validateAbsoluteTargetURL("target_url", request.TargetURL); err != nil {
		return err
	}
	if err := validateLoadSettings("load_mode", "load_shape", request.LoadMode, request.LoadShape); err != nil {
		return err
	}
	if err := validateRouteDefinitions("routes", request.Routes, kind == domexec.KindWebSocket, false); err != nil {
		return err
	}
	if err := validateScenarioDefinitions("scenarios", request.Scenarios, kind == domexec.KindWebSocket); err != nil {
		return err
	}

	return validateGlobalHooks(request)
}

// validateGlobalHooks checks global_pre_hook and global_post_hook fields.
func validateGlobalHooks(request CreateRunRequest) error {
	if hook := request.GlobalPreHook; hook != nil {
		if err := validateAbsoluteTargetURL("global_pre_hook.target_url", hook.TargetURL); err != nil {
			return err
		}
		if err := validateHookRouteDefinitions("global_pre_hook.routes", hook.Routes); err != nil {
			return err
		}
	}
	if hook := request.GlobalPostHook; hook != nil {
		if err := validateAbsoluteTargetURL("global_post_hook.target_url", hook.TargetURL); err != nil {
			return err
		}
		if err := validateHookRouteDefinitions("global_post_hook.routes", hook.Routes); err != nil {
			return err
		}
	}
	return nil
}

func validateHookRouteDefinitions(prefix string, routes []RouteDefinitionRequest) error {
	if len(routes) == 0 {
		return runValidationErrorf("%s: at least one route is required", prefix)
	}

	for index, route := range routes {
		routePrefix := fmt.Sprintf("%s[%d]", prefix, index)
		method := strings.TrimSpace(route.Method)
		if method == "" {
			return runValidationErrorf("%s.method is required", routePrefix)
		}
		if strings.EqualFold(method, "WS") {
			return runValidationErrorf("%s.method must not be WS", routePrefix)
		}
		if strings.TrimSpace(route.Path) == "" {
			return runValidationErrorf("%s.path is required", routePrefix)
		}
		if route.SuccessCriteria.ExpectedStatusCode < 100 || route.SuccessCriteria.ExpectedStatusCode > 599 {
			return runValidationErrorf("%s.success_criteria.expected_status_code must be a valid HTTP status", routePrefix)
		}
	}

	return nil
}

func validateAbsoluteTargetURL(fieldName, targetURL string) error {
	trimmedTargetURL := strings.TrimSpace(targetURL)
	if trimmedTargetURL == "" {
		return runValidationErrorf("%s is required", fieldName)
	}

	parsedURL, err := url.ParseRequestURI(trimmedTargetURL)
	if err != nil || parsedURL.Scheme == "" || parsedURL.Host == "" {
		return runValidationErrorf("%s must be an absolute URL", fieldName)
	}
	return nil
}

func validateLoadSettings(loadModeField, loadShapeField, loadMode string, loadShape LoadShapeRequest) error {
	if loadShape.LoadValue <= 0 {
		return runValidationErrorf("%s.load_value must be greater than 0", loadShapeField)
	}

	trimmedLoadMode := strings.TrimSpace(loadMode)
	if trimmedLoadMode != domexec.LoadModeWorkers && trimmedLoadMode != domexec.LoadModeRPS {
		return runValidationErrorf("%s must be '%s' or '%s'", loadModeField, domexec.LoadModeWorkers, domexec.LoadModeRPS)
	}

	if loadShape.RampUpSeconds < 0 {
		return runValidationErrorf("%s.ramp_up_seconds must be 0 or greater", loadShapeField)
	}

	if loadShape.DurationSeconds <= 0 {
		return runValidationErrorf("%s.duration_seconds must be greater than 0", loadShapeField)
	}

	return nil
}

func validateRouteDefinitions(prefix string, routes []RouteDefinitionRequest, websocketMain, allowWSMethods bool) error {
	if len(routes) == 0 {
		if prefix == "routes" {
			return runValidationErrorf("at least one route is required")
		}
		return runValidationErrorf("%s: at least one route is required", prefix)
	}

	for index, route := range routes {
		routePrefix := fmt.Sprintf("%s[%d]", prefix, index)
		method := strings.TrimSpace(route.Method)
		if method == "" {
			return runValidationErrorf("%s.method is required", routePrefix)
		}

		if strings.TrimSpace(route.Path) == "" {
			return runValidationErrorf("%s.path is required", routePrefix)
		}

		if route.Weight <= 0 {
			return runValidationErrorf("%s.weight must be greater than 0", routePrefix)
		}

		isExplicitWebSocketRoute := strings.EqualFold(method, "WS")
		if isExplicitWebSocketRoute && !websocketMain && !allowWSMethods {
			return runValidationErrorf("%s.method must not be WS", routePrefix)
		}

		if websocketMain && !isExplicitWebSocketRoute && !strings.EqualFold(method, "GET") {
			return runValidationErrorf("%s.method must be GET or WS for websocket runs", routePrefix)
		}

		isWebSocketRoute := websocketMain || (allowWSMethods && isExplicitWebSocketRoute)
		if isWebSocketRoute {
			continue
		}

		if route.SuccessCriteria.ExpectedStatusCode < 100 || route.SuccessCriteria.ExpectedStatusCode > 599 {
			return runValidationErrorf("%s.success_criteria.expected_status_code must be a valid HTTP status", routePrefix)
		}

		if route.SuccessCriteria.P99LatencyMS <= 0 {
			return runValidationErrorf("%s.success_criteria.p99_latency_ms must be greater than 0", routePrefix)
		}
	}

	return nil
}

func validateScenarioDefinitions(prefix string, scenarios []ScenarioRequest, allowWSMethods bool) error {
	for index, scenario := range scenarios {
		if strings.TrimSpace(scenario.TargetURL) != "" {
			if err := validateAbsoluteTargetURL(fmt.Sprintf("%s[%d].target_url", prefix, index), scenario.TargetURL); err != nil {
				return err
			}
		}
		if err := validateRouteDefinitions(
			fmt.Sprintf("%s[%d].routes", prefix, index),
			scenario.Routes,
			false,
			allowWSMethods,
		); err != nil {
			return err
		}
	}
	return nil
}

// runDeadlineGraceSec is how long a run may outlive its requested duration
// before its context is cancelled. It covers requests still in flight at the
// end (the default route timeout is 10 s) and the time a worker needs to send
// its shard result to the master.
const runDeadlineGraceSec = 30

// calcTotalDuration returns the total run duration in seconds, accounting for
// composite sub-runs with staggered start delays.
func calcTotalDuration(request CreateRunRequest) int {
	if request.Kind != domexec.KindComposite {
		return request.LoadShape.DurationSeconds + request.LoadShape.WarmupDurationSec
	}

	maxDur := 0
	for _, sr := range request.SubRuns {
		endTime := sr.StartAfterSeconds + sr.LoadShape.DurationSeconds + sr.LoadShape.WarmupDurationSec
		if endTime > maxDur {
			maxDur = endTime
		}
	}
	if maxDur <= 0 {
		return 60 // fallback: 60 seconds
	}
	return maxDur
}

func normalizeRunStatus(run *domanalytics.Run) {
	if strings.TrimSpace(run.Status) != "" {
		return
	}

	if run.TotalRequests > 0 || len(run.History) > 0 {
		run.Status = domanalytics.RunStatusCompleted
		return
	}

	run.Status = domanalytics.RunStatusQueued
}

// percentiles calculates multiple percentiles in a single sort pass
func percentiles(values []float64, percents ...float64) map[float64]float64 {
	if len(values) == 0 {
		result := make(map[float64]float64, len(percents))
		for _, p := range percents {
			result[p] = 0
		}
		return result
	}

	sorted := append([]float64(nil), values...)
	slices.Sort(sorted)

	result := make(map[float64]float64, len(percents))
	for _, percent := range percents {
		position := int(math.Ceil((percent/100)*float64(len(sorted)))) - 1
		if position < 0 {
			position = 0
		}
		if position >= len(sorted) {
			position = len(sorted) - 1
		}
		result[percent] = sorted[position]
	}
	return result
}

func percentile(values []float64, percent float64) float64 {
	if len(values) == 0 {
		return 0
	}

	sorted := append([]float64(nil), values...)
	slices.Sort(sorted)
	position := int(math.Ceil((percent/100)*float64(len(sorted)))) - 1
	if position < 0 {
		position = 0
	}
	if position >= len(sorted) {
		position = len(sorted) - 1
	}
	return sorted[position]
}

func average(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

func minFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return slices.Min(values)
}

func maxFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return slices.Max(values)
}

