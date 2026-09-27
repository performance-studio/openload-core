package analytics

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRun_TableName(t *testing.T) {
	r := Run{}
	assert.Equal(t, "runs", r.TableName())
}

func TestRun_Fields(t *testing.T) {
	now := time.Now()
	r := Run{
		ID:              1,
		RunID:           "run_1",
		Name:            "My Run",
		Status:          RunStatusRunning,
		Kind:            "http",
		TargetURL:       "https://api.example.com",
		LoadProfile:     "constant",
		LoadMode:        "workers",
		LoadValue:       10,
		RampUpSeconds:   5,
		DurationSeconds: 60,
		TotalRequests:   1000,
		Failures:        50,
		MedianTime:      123.45,
		AvgTime:         125.67,
		MinTime:         10.5,
		MaxTime:         500.99,
		CreatedAt:       now,
		HasReport:       true,
	}

	assert.Equal(t, "run_1", r.RunID)
	assert.Equal(t, "My Run", r.Name)
	assert.Equal(t, RunStatusRunning, r.Status)
	assert.Equal(t, 1000, r.TotalRequests)
	assert.True(t, r.HasReport)
}

func TestRun_WithProjectAndService(t *testing.T) {
	r := Run{
		RunID:       "run_1",
		ProjectID:   func() *uint { v := uint(42); return &v }(),
		ServiceID:   func() *uint { v := uint(99); return &v }(),
		ProjectIID:  "proj1",
		ServiceIID:  "svc1",
	}

	assert.NotNil(t, r.ProjectID)
	assert.Equal(t, uint(42), *r.ProjectID)
	assert.Equal(t, "proj1", r.ProjectIID)
}

func TestRun_WithScheduledRunID(t *testing.T) {
	r := Run{
		RunID:          "run_1",
		ScheduledRunID: func() *string { s := "sched_1"; return &s }(),
	}

	assert.NotNil(t, r.ScheduledRunID)
	assert.Equal(t, "sched_1", *r.ScheduledRunID)
}

func TestRun_WithTiming(t *testing.T) {
	now := time.Now()
	started := now.Add(1 * time.Second)
	ended := now.Add(65 * time.Second)

	r := Run{
		CreatedAt: now,
		StartedAt: &started,
		EndedAt:   &ended,
	}

	assert.NotNil(t, r.StartedAt)
	assert.NotNil(t, r.EndedAt)
}

func TestRequestStat_Fields(t *testing.T) {
	rs := RequestStat{
		ID:           1,
		RunID:        10,
		Type:         "HTTP",
		Name:         "/api/users",
		ScenarioRole: "main",
		Requests:     500,
		Failures:     25,
		Median:       123.45,
		Avg:          125.67,
		Min:          10.5,
		Max:          500.99,
		ReqPerSec:    8.33,
		FailPerSec:   0.42,
	}

	assert.Equal(t, "HTTP", rs.Type)
	assert.Equal(t, "/api/users", rs.Name)
	assert.Equal(t, 500, rs.Requests)
	assert.Greater(t, rs.Avg, rs.Median)
}

func TestHistoryData_Fields(t *testing.T) {
	hd := HistoryData{
		Timestamp:  1000,
		UserCount:  50,
		ReqPerSec:  100.5,
		Median:     123.45,
		Avg:        125.67,
		P99:        500.99,
	}

	assert.Equal(t, 1000, hd.Timestamp)
	assert.Equal(t, 50, hd.UserCount)
	assert.Greater(t, hd.P99, hd.Avg)
}

func TestErrorEvent_Fields(t *testing.T) {
	ee := ErrorEvent{
		RunID:          "run_1",
		Timestamp:      1000.5,
		RouteMethod:    "POST",
		RoutePath:      "/api/data",
		StatusCode:     500,
		ResponseTimeMS: 5000.0,
		RequestBody:    `{"data":"test"}`,
	}

	assert.Equal(t, "run_1", ee.RunID)
	assert.Equal(t, "POST", ee.RouteMethod)
	assert.Equal(t, 500, ee.StatusCode)
}

func TestRunFilter_Fields(t *testing.T) {
	filter := RunFilter{
		Search:    "test",
		Status:    RunStatusCompleted,
		Page:      1,
		PageSize:  20,
	}

	assert.Equal(t, "test", filter.Search)
	assert.Equal(t, RunStatusCompleted, filter.Status)
	assert.Equal(t, 1, filter.Page)
}

func TestPaginatedRuns_Fields(t *testing.T) {
	pr := PaginatedRuns{
		Runs:     []Run{{RunID: "run_1"}, {RunID: "run_2"}},
		Total:    100,
		Page:     1,
		PageSize: 2,
	}

	assert.Len(t, pr.Runs, 2)
	assert.Equal(t, int64(100), pr.Total)
}
