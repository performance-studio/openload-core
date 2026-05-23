package http

import (
	"net/http"
	"testing"

	domexec "openload-backend/internal/domain/execution"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReservoirSample_FillPhase_Appends(t *testing.T) {
	t.Parallel()
	buf := []float64{}
	for i := 1; i <= 5; i++ {
		buf = reservoirSample(buf, float64(i), i, 5)
	}
	assert.Len(t, buf, 5)
}

func TestReservoirSample_OverflowPhase_NeverExceedsMaxSize(t *testing.T) {
	t.Parallel()
	const max = 10
	buf := make([]float64, 0, max)
	for i := 1; i <= 100; i++ {
		buf = reservoirSample(buf, float64(i), i, max)
	}
	assert.Len(t, buf, max)
}

func TestMarshalRequestHeaders_Empty_ReturnsEmpty(t *testing.T) {
	t.Parallel()
	assert.Empty(t, marshalRequestHeaders(http.Header{}))
}

func TestMarshalRequestHeaders_NonEmpty_ReturnsJSON(t *testing.T) {
	t.Parallel()
	h := http.Header{"Content-Type": []string{"application/json"}}
	got := marshalRequestHeaders(h)
	assert.NotEmpty(t, got)
	assert.Equal(t, byte('{'), got[0], "want JSON object")
}

func TestRecordWithRole_Success_TracksRequest(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "GET", Path: "/api"}
	acc.recordWithRole(route, 50.0, true, 200, 256, 1, "", "", "", "", "", "")

	snapshot := acc.Snapshot()
	require.Len(t, snapshot.Routes, 1)
	assert.EqualValues(t, 1, snapshot.Routes[0].Requests)
}

func TestRecordWithRole_Failure_TracksFailure(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 10)
	route := domexec.RouteDefinition{Method: "POST", Path: "/submit"}
	acc.recordWithRole(route, 100.0, false, 500, 0, 1, "", "", "", "", "", "")

	snapshot := acc.Snapshot()
	require.Len(t, snapshot.Routes, 1)
	assert.EqualValues(t, 1, snapshot.Routes[0].Failures)
}

func TestSnapshot_CachesResult(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	route := domexec.RouteDefinition{Method: "GET", Path: "/x"}
	acc.recordWithRole(route, 10.0, true, 200, 0, 1, "", "", "", "", "", "")

	s1 := acc.Snapshot()
	s2 := acc.Snapshot()
	assert.Equal(t, s1.TotalRequests, s2.TotalRequests)
}

func TestSnapshot_WithNoRecords_ReturnsEmptyRoutes(t *testing.T) {
	t.Parallel()
	acc := newRunAccumulator([]domexec.RouteDefinition{}, 1, 0, 5)
	assert.Empty(t, acc.Snapshot().Routes)
}
