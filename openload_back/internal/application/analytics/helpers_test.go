package analytics

import (
	"regexp"
	"strings"
	"testing"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
)

// -- percentile / percentiles -------------------------------------------------

func TestPercentile_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	if v := percentile(nil, 99); v != 0 {
		t.Errorf("empty: want 0, got %v", v)
	}
}

func TestPercentile_Single(t *testing.T) {
	t.Parallel()
	if v := percentile([]float64{42}, 50); v != 42 {
		t.Errorf("single: want 42, got %v", v)
	}
}

func TestPercentile_P50(t *testing.T) {
	t.Parallel()
	data := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	v := percentile(data, 50)
	if v < 4 || v > 6 {
		t.Errorf("P50 of 1-10: want ~5, got %v", v)
	}
}

func TestPercentile_P99_ReturnsMax(t *testing.T) {
	t.Parallel()
	data := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 100}
	v := percentile(data, 99)
	if v != 100 {
		t.Errorf("P99: want 100 (max), got %v", v)
	}
}

func TestPercentile_DoesNotMutateInput(t *testing.T) {
	t.Parallel()
	data := []float64{5, 1, 3, 2, 4}
	original := append([]float64(nil), data...)
	percentile(data, 75)
	for i, v := range data {
		if v != original[i] {
			t.Errorf("input mutated at [%d]: want %v, got %v", i, original[i], v)
		}
	}
}

func TestPercentiles_MultipleAtOnce(t *testing.T) {
	t.Parallel()
	data := []float64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	result := percentiles(data, 50, 95, 99)
	if result[50] == 0 || result[95] == 0 || result[99] == 0 {
		t.Errorf("percentiles returned zeros: %v", result)
	}
}

func TestPercentiles_Empty_AllZero(t *testing.T) {
	t.Parallel()
	result := percentiles(nil, 50, 95, 99)
	for p, v := range result {
		if v != 0 {
			t.Errorf("empty: percentile P%v should be 0, got %v", p, v)
		}
	}
}

// -- average / minFloat / maxFloat --------------------------------------------

func TestAverage_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	if v := average(nil); v != 0 {
		t.Errorf("empty: want 0, got %v", v)
	}
}

func TestAverage_Single(t *testing.T) {
	t.Parallel()
	if v := average([]float64{7}); v != 7 {
		t.Errorf("single: want 7, got %v", v)
	}
}

func TestAverage_Multiple(t *testing.T) {
	t.Parallel()
	if v := average([]float64{2, 4, 6}); v != 4 {
		t.Errorf("want 4, got %v", v)
	}
}

func TestMinFloat_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	if v := minFloat(nil); v != 0 {
		t.Errorf("empty: want 0, got %v", v)
	}
}

func TestMinFloat_Single(t *testing.T) {
	t.Parallel()
	if v := minFloat([]float64{9}); v != 9 {
		t.Errorf("single: want 9, got %v", v)
	}
}

func TestMinFloat_Multiple(t *testing.T) {
	t.Parallel()
	if v := minFloat([]float64{5, 1, 3}); v != 1 {
		t.Errorf("want 1, got %v", v)
	}
}

func TestMaxFloat_Empty_ReturnsZero(t *testing.T) {
	t.Parallel()
	if v := maxFloat(nil); v != 0 {
		t.Errorf("empty: want 0, got %v", v)
	}
}

func TestMaxFloat_Multiple(t *testing.T) {
	t.Parallel()
	if v := maxFloat([]float64{3, 9, 1}); v != 9 {
		t.Errorf("want 9, got %v", v)
	}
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
	got := downsampleHistory(h, 300)
	if len(got) != 10 {
		t.Errorf("within limit: want 10, got %d", len(got))
	}
}

func TestDownsampleHistory_ExceedsLimit_Downsampled(t *testing.T) {
	t.Parallel()
	h := makeHistory(600)
	got := downsampleHistory(h, 300)
	if len(got) != 300 {
		t.Errorf("exceeded limit: want 300, got %d", len(got))
	}
}

func TestDownsampleHistory_FirstAndLastPreserved(t *testing.T) {
	t.Parallel()
	h := makeHistory(600)
	got := downsampleHistory(h, 300)
	if got[0].Timestamp != h[0].Timestamp {
		t.Errorf("first point: want ts=%d, got ts=%d", h[0].Timestamp, got[0].Timestamp)
	}
	if got[len(got)-1].Timestamp != h[len(h)-1].Timestamp {
		t.Errorf("last point: want ts=%d, got ts=%d", h[len(h)-1].Timestamp, got[len(got)-1].Timestamp)
	}
}

func TestDownsampleHistory_Empty_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	got := downsampleHistory(nil, 300)
	if got != nil {
		t.Errorf("nil input: want nil, got %v", got)
	}
}

// -- buildRunID ---------------------------------------------------------------

var runIDPattern = regexp.MustCompile(`^run_\d{8}_\d{6}_\d{9}$`)

func TestBuildRunID_Format(t *testing.T) {
	t.Parallel()
	id := buildRunID()
	if !runIDPattern.MatchString(id) {
		t.Errorf("buildRunID() %q does not match expected format run_YYYYMMDD_HHMMSS_nnnnnnnnn", id)
	}
}

func TestBuildRunID_StartsWithRunPrefix(t *testing.T) {
	t.Parallel()
	if !strings.HasPrefix(buildRunID(), "run_") {
		t.Error("buildRunID() must start with 'run_'")
	}
}

// -- buildRunName -------------------------------------------------------------

func TestBuildRunName_UsesProvidedName(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{Name: "My Test Run"}
	if got := buildRunName(req); got != "My Test Run" {
		t.Errorf("want 'My Test Run', got %q", got)
	}
}

func TestBuildRunName_EmptyName_GeneratesFromKind(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{Kind: "http"}
	got := buildRunName(req)
	if got != "Http load test" {
		t.Errorf("want 'Http load test', got %q", got)
	}
}

func TestBuildRunName_EmptyNameAndKind_DefaultsToHttp(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{}
	got := buildRunName(req)
	if got != "Http load test" {
		t.Errorf("empty kind: want 'Http load test', got %q", got)
	}
}

func TestBuildRunName_TrimsWhitespace(t *testing.T) {
	t.Parallel()
	req := CreateRunRequest{Name: "  My Test  "}
	if got := buildRunName(req); got != "My Test" {
		t.Errorf("want trimmed name, got %q", got)
	}
}

// -- normalizeRunStatus -------------------------------------------------------

func TestNormalizeRunStatus_NonEmptyStatus_Unchanged(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{Status: domanalytics.RunStatusRunning}
	normalizeRunStatus(run)
	if run.Status != domanalytics.RunStatusRunning {
		t.Errorf("non-empty status should be preserved, got %q", run.Status)
	}
}

func TestNormalizeRunStatus_EmptyStatus_WithRequests_SetsCompleted(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{TotalRequests: 100}
	normalizeRunStatus(run)
	if run.Status != domanalytics.RunStatusCompleted {
		t.Errorf("with requests: want COMPLETED, got %q", run.Status)
	}
}

func TestNormalizeRunStatus_EmptyStatus_WithHistory_SetsCompleted(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{History: []domanalytics.HistoryData{{}}}
	normalizeRunStatus(run)
	if run.Status != domanalytics.RunStatusCompleted {
		t.Errorf("with history: want COMPLETED, got %q", run.Status)
	}
}

func TestNormalizeRunStatus_EmptyStatus_NoData_SetsQueued(t *testing.T) {
	t.Parallel()
	run := &domanalytics.Run{}
	normalizeRunStatus(run)
	if run.Status != domanalytics.RunStatusQueued {
		t.Errorf("no data: want QUEUED, got %q", run.Status)
	}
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
	if err := validateCreateRunRequest(validRequest()); err != nil {
		t.Errorf("valid request: unexpected error: %v", err)
	}
}

func TestValidateCreateRunRequest_MissingKind(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = ""
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "kind") {
		t.Errorf("missing kind: want error mentioning 'kind', got %v", err)
	}
}

func TestValidateCreateRunRequest_InvalidKind(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = "soap"
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "kind") {
		t.Errorf("invalid kind: want error mentioning 'kind', got %v", err)
	}
}

func TestValidateCreateRunRequest_MissingTargetURL(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.TargetURL = ""
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "target_url") {
		t.Errorf("missing URL: want error mentioning 'target_url', got %v", err)
	}
}

func TestValidateCreateRunRequest_InvalidTargetURL(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.TargetURL = "not-a-url"
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "target_url") {
		t.Errorf("invalid URL: want error mentioning 'target_url', got %v", err)
	}
}

func TestValidateCreateRunRequest_ZeroLoadValue(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadShape.LoadValue = 0
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "load_value") {
		t.Errorf("zero load_value: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_ZeroDuration(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadShape.DurationSeconds = 0
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "duration") {
		t.Errorf("zero duration: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_NoRoutes(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes = nil
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "route") {
		t.Errorf("no routes: want error mentioning 'route', got %v", err)
	}
}

func TestValidateCreateRunRequest_RouteEmptyMethod(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Method = ""
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "method") {
		t.Errorf("empty method: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_RouteEmptyPath(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Path = ""
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "path") {
		t.Errorf("empty path: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_RouteInvalidStatusCode(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].SuccessCriteria.ExpectedStatusCode = 99
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "expected_status_code") {
		t.Errorf("invalid status code: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_RouteZeroP99(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].SuccessCriteria.P99LatencyMS = 0
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "p99") {
		t.Errorf("zero p99: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_WSRoute_NoStatusCodeRequired(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Kind = domexec.KindWebSocket
	req.Routes[0].Method = "WS"
	// Do NOT set ExpectedStatusCode or P99LatencyMS — should be valid for WS.
	req.Routes[0].SuccessCriteria = RouteSuccessCriteriaRequest{}
	if err := validateCreateRunRequest(req); err != nil {
		t.Errorf("WS route: no status code required, got error: %v", err)
	}
}

func TestValidateCreateRunRequest_InvalidLoadMode(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadMode = "unknown"
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "load_mode") {
		t.Errorf("invalid load_mode: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_RPSMode_Valid(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadMode = "rps"
	if err := validateCreateRunRequest(req); err != nil {
		t.Errorf("rps mode: unexpected error: %v", err)
	}
}

func TestValidateCreateRunRequest_NegativeRampUp_Error(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.LoadShape.RampUpSeconds = -1
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "ramp_up") {
		t.Errorf("negative ramp_up: want error, got %v", err)
	}
}

func TestValidateCreateRunRequest_ZeroRouteWeight_Error(t *testing.T) {
	t.Parallel()
	req := validRequest()
	req.Routes[0].Weight = 0
	err := validateCreateRunRequest(req)
	if err == nil || !strings.Contains(err.Error(), "weight") {
		t.Errorf("zero weight: want error, got %v", err)
	}
}

// -- RunValidationError -------------------------------------------------------

func TestRunValidationError_ImplementsError(t *testing.T) {
	t.Parallel()
	err := runValidationErrorf("test %s", "msg")
	if err.Error() != "test msg" {
		t.Errorf("want 'test msg', got %q", err.Error())
	}
	// Verify it is of type RunValidationError
	var rve RunValidationError
	if _, ok := interface{}(err).(RunValidationError); !ok {
		t.Errorf("want RunValidationError, got %T", rve)
	}
}
