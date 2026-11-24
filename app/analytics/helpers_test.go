package analytics

import (
	"regexp"
	"strings"
	"testing"
	"time"

	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// -- percentile / percentiles -------------------------------------------------

func TestPercentile_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	assert.Zero(t, percentile(nil, 99))
}

func TestPercentile_Single(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(42), percentile([]float64{42}, 50))
}

func TestPercentile_P50(t *testing.T) {
	t.Parallel()
	data := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	v := percentile(data, 50)
	assert.GreaterOrEqual(t, v, float64(4), "P50 of 1-10: want ~5")
	assert.LessOrEqual(t, v, float64(6), "P50 of 1-10: want ~5")
}

func TestPercentile_P99_ReturnsMax(t *testing.T) {
	t.Parallel()
	data := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 100}
	assert.Equal(t, float64(100), percentile(data, 99), "P99: want 100 (max)")
}

func TestPercentile_DoesNotMutateInput(t *testing.T) {
	t.Parallel()
	data := []float64{5, 1, 3, 2, 4}
	original := append([]float64(nil), data...)
	percentile(data, 75)
	assert.Equal(t, original, data, "percentile must not mutate input slice")
}

func TestPercentiles_MultipleAtOnce(t *testing.T) {
	t.Parallel()
	data := []float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	result := percentiles(data, 50, 95, 99)
	assert.NotZero(t, result[50])
	assert.NotZero(t, result[95])
	assert.NotZero(t, result[99])
}

func TestPercentiles_Empty_AllZero(t *testing.T) {
	t.Parallel()
	result := percentiles(nil, 50, 95, 99)
	for p, v := range result {
		assert.Zero(t, v, "empty: percentile P%v should be 0", p)
	}
}

// -- average / minFloat / maxFloat --------------------------------------------

func TestAverage_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	assert.Zero(t, average(nil))
}

func TestAverage_Single(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(7), average([]float64{7}))
}

func TestAverage_Multiple(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(4), average([]float64{2, 4, 6}))
}

func TestMinFloat_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	assert.Zero(t, minFloat(nil))
}

func TestMinFloat_Single(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(9), minFloat([]float64{9}))
}

func TestMinFloat_Multiple(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(1), minFloat([]float64{5, 1, 3}))
}

func TestMaxFloat_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	assert.Zero(t, maxFloat(nil))
}

func TestMaxFloat_Multiple(t *testing.T) {
	t.Parallel()
	assert.Equal(t, float64(9), maxFloat([]float64{3, 9, 1}))
}

// -- downsampleHistory --------------------------------------------------------

func makeHistory(n int) []domexec.HistorySnapshotPoint {
	pts := make([]domexec.HistorySnapshotPoint, n)
	for i := range pts {
		pts[i].Timestamp = i + 1
	}
	return pts
}

func TestDownsampleHistory_WithinLimit_ReturnsUnchanged(t *testing.T) {
	t.Parallel()
	h := makeHistory(10)
	assert.Len(t, downsampleHistory(h, 300), 10)
}

func TestDownsampleHistory_ExceedsLimit_Downsampled(t *testing.T) {
	t.Parallel()
	h := makeHistory(600)
	assert.Len(t, downsampleHistory(h, 300), 300)
}

func TestDownsampleHistory_FirstAndLastPreserved(t *testing.T) {
	t.Parallel()
	h := makeHistory(600)
	got := downsampleHistory(h, 300)
	assert.Equal(t, h[0].Timestamp, got[0].Timestamp, "first point mismatch")
	assert.Equal(t, h[len(h)-1].Timestamp, got[len(got)-1].Timestamp, "last point mismatch")
}

func TestDownsampleHistory_Empty_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	assert.Nil(t, downsampleHistory(nil, 300))
}

// -- buildRunID ---------------------------------------------------------------

var runIDPattern = regexp.MustCompile(`^run_\d{8}_\d{6}_\d{9}$`)

func TestBuildRunID_Format(t *testing.T) {
	t.Parallel()
	assert.Regexp(t, runIDPattern, buildRunID())
}

func TestBuildRunID_StartsWithRunPrefix(t *testing.T) {
	t.Parallel()
	assert.True(t, strings.HasPrefix(buildRunID(), "run_"), "buildRunID() must start with 'run_'")
}

// -- buildRunName -------------------------------------------------------------

func TestBuildRunName_UsesProvidedName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "My Test Run", buildRunName(CreateRunRequest{Name: "My Test Run"}))
}

func TestBuildRunName_EmptyName_GeneratesFromKind(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Http load test", buildRunName(CreateRunRequest{Kind: "http"}))
}

func TestBuildRunName_EmptyNameAndKind_DefaultsToHttp(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Http load test", buildRunName(CreateRunRequest{}))
}

func TestBuildRunName_TrimsWhitespace(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "My Test", buildRunName(CreateRunRequest{Name: "  My Test  "}))
}

// -- normalizeRunStatus -------------------------------------------------------

func TestNormalizeRunStatus_NonEmptyStatus_Unchanged(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{Status: domanalytics.RunStatusRunning}
	normalizeRunStatus(run)
	assert.Equal(t, domanalytics.RunStatusRunning, run.Status, "non-empty status should be preserved")
}

func TestNormalizeRunStatus_EmptyStatus_WithRequests_SetsCompleted(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{TotalRequests: 100}
	normalizeRunStatus(run)
	assert.Equal(t, domanalytics.RunStatusCompleted, run.Status, "with requests: want COMPLETED")
}

func TestNormalizeRunStatus_EmptyStatus_WithHistory_SetsCompleted(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{History: []domanalytics.HistoryData{{}}}
	normalizeRunStatus(run)
	assert.Equal(t, domanalytics.RunStatusCompleted, run.Status, "with history: want COMPLETED")
}

func TestNormalizeRunStatus_EmptyStatus_NoData_SetsQueued(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{}
	normalizeRunStatus(run)
	assert.Equal(t, domanalytics.RunStatusQueued, run.Status, "no data: want QUEUED")
}

// -- validateCreateRunRequest -------------------------------------------------

func validRequest() CreateRunRequest {
	return CreateRunRequest{
		Kind:      "http",
		TargetURL: "http://localhost:8080",
		LoadMode:  "workers",
		LoadShape: LoadShapeRequest{LoadValue: 10, DurationSeconds: 30},
		Routes: []RouteDefinitionRequest{
			{
				Method: "GET", Path: "/api", Weight: 1,
				SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 1000},
			},
		},
	}
}

func TestValidateCreateRunRequest_Valid(t *testing.T) {
	t.Parallel()
	assert.NoError(t, validateCreateRunRequest(validRequest()))
}

func TestValidateCreateRunRequest_MissingKind(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = ""
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kind")
}

func TestValidateCreateRunRequest_InvalidKind(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = "soap"
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kind")
}

func TestValidateCreateRunRequest_MissingTargetURL(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.TargetURL = ""
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "target_url")
}

func TestValidateCreateRunRequest_InvalidTargetURL(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.TargetURL = "not-a-url"
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "target_url")
}

func TestValidateCreateRunRequest_ZeroLoadValue(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadShape.LoadValue = 0
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load_value")
}

func TestValidateCreateRunRequest_ZeroDuration(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadShape.DurationSeconds = 0
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duration")
}

func TestValidateCreateRunRequest_NoRoutes(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes = nil
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "route")
}

func TestValidateCreateRunRequest_RouteEmptyMethod(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Method = ""
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "method")
}

func TestValidateCreateRunRequest_RouteEmptyPath(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Path = ""
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "path")
}

func TestValidateCreateRunRequest_RouteInvalidStatusCode(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].SuccessCriteria.ExpectedStatusCode = 99
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected_status_code")
}

func TestValidateCreateRunRequest_RouteZeroP99(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].SuccessCriteria.P99LatencyMS = 0
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "p99")
}

func TestValidateCreateRunRequest_WSRoute_NoStatusCodeRequired(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = domexec.KindWebSocket
	req.Routes[0].Method = "WS"
	req.Routes[0].SuccessCriteria = RouteSuccessCriteriaRequest{}
	assert.NoError(t, validateCreateRunRequest(req), "WS route: no status code required")
}

func TestValidateCreateRunRequest_WebSocketKind_GETMainRoute_NoStatusCodeRequired(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = domexec.KindWebSocket
	req.Routes[0].Method = "GET"
	req.Routes[0].SuccessCriteria = RouteSuccessCriteriaRequest{}
	assert.NoError(t, validateCreateRunRequest(req), "WebSocket main routes may still arrive with method GET")
}

func TestValidateCreateRunRequest_WebSocketKind_RejectsArbitraryMainMethod(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = domexec.KindWebSocket
	req.Routes[0].Method = "DELETE"
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GET or WS")
}

func TestValidateCreateRunRequest_HTTPKind_WSMainRouteRejected(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Method = "WS"
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "routes[0].method")
}

func TestValidateCreateRunRequest_InvalidLoadMode(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadMode = "unknown"
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load_mode")
}

func TestValidateCreateRunRequest_RPSMode_Valid(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadMode = "rps"
	assert.NoError(t, validateCreateRunRequest(req))
}

func TestValidateCreateRunRequest_NegativeRampUp_Error(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadShape.RampUpSeconds = -1
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ramp_up")
}

func TestValidateCreateRunRequest_ZeroRouteWeight_Error(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Weight = 0
	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "weight")
}

func TestValidateCreateRunRequest_CompositeSubRunInvalidLoadMode(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{{
			Name:      "bad-sub-run",
			Kind:      domexec.KindHTTP,
			TargetURL: "http://example.com",
			LoadMode:  "burst",
			LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
			Routes: []RouteDefinitionRequest{{
				Method: "GET", Path: "/health", Weight: 1,
				SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 200, P99LatencyMS: 100},
			}},
		}},
	}

	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sub_runs[0].load_mode")
}

func TestValidateCreateRunRequest_CompositeWebSocketSubRun_GETMainRoute_NoStatusCodeRequired(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{
		Kind: domexec.KindComposite,
		SubRuns: []SubRunRequest{{
			Name:      "ws-sub-run",
			Kind:      domexec.KindWebSocket,
			TargetURL: "ws://example.com",
			LoadMode:  domexec.LoadModeWorkers,
			LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
			Routes: []RouteDefinitionRequest{{
				Method: "GET", Path: "/ws", Weight: 1,
				SuccessCriteria: RouteSuccessCriteriaRequest{},
			}},
		}},
	}

	assert.NoError(t, validateCreateRunRequest(req))
}

func TestValidateCreateRunRequest_GlobalHookRejectsWSMethod(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.GlobalPreHook = &GlobalHookRequest{
		TargetURL: "http://seed.example.com",
		Routes: []RouteDefinitionRequest{{
			Method: "WS", Path: "/seed", Weight: 1,
			SuccessCriteria: RouteSuccessCriteriaRequest{},
		}},
	}

	err := validateCreateRunRequest(req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "global_pre_hook.routes[0].method")
}

func TestValidateCreateRunRequest_GlobalHook_AllowsLegacyWeightAndZeroP99(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = domexec.KindComposite
	req.Routes = nil
	req.TargetURL = ""
	req.GlobalPreHook = &GlobalHookRequest{
		TargetURL: "http://seed.example.com",
		Routes: []RouteDefinitionRequest{{
			Method: "POST",
			Path:   "/api/seed/group-chats",
			Weight: 0,
			SuccessCriteria: RouteSuccessCriteriaRequest{ExpectedStatusCode: 201, P99LatencyMS: 0},
		}},
	}
	req.SubRuns = []SubRunRequest{{
		Name:      "ws-sub-run",
		Kind:      domexec.KindWebSocket,
		TargetURL: "ws://example.com",
		LoadMode:  domexec.LoadModeWorkers,
		LoadShape: LoadShapeRequest{LoadValue: 1, DurationSeconds: 10},
		Routes: []RouteDefinitionRequest{{
			Method: "GET", Path: "/ws", Weight: 100,
			SuccessCriteria: RouteSuccessCriteriaRequest{},
		}},
	}}

	assert.NoError(t, validateCreateRunRequest(req))
}

// -- RunValidationError -------------------------------------------------------

func TestRunValidationError_ImplementsError(t *testing.T) {
	t.Parallel()
	err := runValidationErrorf("test %s", "msg")
	assert.Equal(t, "test msg", err.Error())
	assert.IsType(t, RunValidationError{}, err)
}

// -- stubs used by usecase_test.go --------------------------------------------

type analyticsRepoStub struct {
	createdRun *domanalytics.Run
}

func (s *analyticsRepoStub) ListRuns() ([]domanalytics.Run, error) { return nil, nil }
func (s *analyticsRepoStub) GetRun(runID string) (*domanalytics.Run, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRunByClientRequestID(clientRequestID string) (*domanalytics.Run, error) {
	if s.createdRun != nil && s.createdRun.ClientRequestID != nil && *s.createdRun.ClientRequestID == clientRequestID {
		return s.createdRun, nil
	}
	return nil, domanalytics.ErrRunNotFound
}
func (s *analyticsRepoStub) GetRunRequestStats(runID string) ([]domanalytics.RequestStat, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunsByIDs(runIDs []string) ([]domanalytics.Run, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsInRange(fromID, toID string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRequestStatsByPrimaryIDs(primaryIDs []uint) (map[uint][]domanalytics.RequestStat, error) {
	return map[uint][]domanalytics.RequestStat{}, nil
}
func (s *analyticsRepoStub) CreateRun(run *domanalytics.Run) error {
	s.createdRun = run
	return nil
}
func (s *analyticsRepoStub) UpdateRun(run *domanalytics.Run) error {
	s.createdRun = run
	return nil
}
func (s *analyticsRepoStub) CreateRequestStats(stats []domanalytics.RequestStat) error {
	return nil
}
func (s *analyticsRepoStub) CountRuns() (int64, error)                      { return 0, nil }
func (s *analyticsRepoStub) CountRunsByStatus(string) (int64, error)        { return 0, nil }
func (s *analyticsRepoStub) DeleteRun(runID string) error                   { return nil }
func (s *analyticsRepoStub) DeleteRunsByScheduledRunID(scheduledRunID string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) GetRunsByScheduledRunIDPaginated(scheduledRunID string, _, _ int) ([]string, int, error) {
	return nil, 0, nil
}
func (s *analyticsRepoStub) ListRunsPaginated(filter domanalytics.RunFilter) (*domanalytics.PaginatedRuns, error) {
	return &domanalytics.PaginatedRuns{}, nil
}
func (s *analyticsRepoStub) ListRunIDsEligibleForArchival(projectIID, serviceIID string) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsForRetention(cutoff time.Time) ([]string, error) {
	return nil, nil
}
func (s *analyticsRepoStub) ListRunIDsForPurge(cutoff time.Time) ([]string, error) {
	return nil, nil
}

type timeSeriesRepoStub struct{}

func (s *timeSeriesRepoStub) GetRunHistory(runID string) ([]domanalytics.HistoryData, error) {
	return nil, nil
}
func (s *timeSeriesRepoStub) HasHistory(runID string) (bool, error) { return false, nil }
func (s *timeSeriesRepoStub) CreateHistory(runID string, history []domanalytics.HistoryData) error {
	return nil
}
func (s *timeSeriesRepoStub) HasHistoryBatch(runIDs []string) (map[string]bool, error) {
	result := make(map[string]bool)
	for _, id := range runIDs {
		result[id] = false
	}
	return result, nil
}
func (s *timeSeriesRepoStub) CreateErrorEvents(runID string, events []domanalytics.ErrorEvent) error {
	return nil
}
func (s *timeSeriesRepoStub) GetRunErrorEvents(runID string) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *timeSeriesRepoStub) GetRunErrorEventsPaginated(runID string, offset, limit int) ([]domanalytics.ErrorEvent, error) {
	return nil, nil
}
func (s *timeSeriesRepoStub) GetRunErrorEventsCount(runID string) (int, error) { return 0, nil }
func (s *timeSeriesRepoStub) DeleteRunData(runID string) error                 { return nil }
func (s *timeSeriesRepoStub) DeleteRunDataBatch(runIDs []string) error         { return nil }

type runningStatusRepoStub struct {
	analyticsRepoStub
	status string
}

func (s *runningStatusRepoStub) GetRun(runID string) (*domanalytics.Run, error) {
	return &domanalytics.Run{
		RunID:           runID,
		Status:          s.status,
		DurationSeconds: 60,
	}, nil
}
