package scheduled

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestScheduledRun_Fields(t *testing.T) {
	now := time.Now()
	sr := ScheduledRun{
		ID:              1,
		ScheduledRunID:  "sched_1",
		Name:            "Daily Test",
		Kind:            "http",
		TargetURL:       "https://api.example.com",
		LoadProfile:     "constant",
		LoadMode:        "workers",
		LoadValue:       10,
		RampUpSeconds:   5,
		DurationSeconds: 60,
		ConfigJSON:      `{"routes":[]}`,
		CronExpression:  "0 9 * * *",
		IsActive:        true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	assert.Equal(t, "sched_1", sr.ScheduledRunID)
	assert.Equal(t, "Daily Test", sr.Name)
	assert.Equal(t, "0 9 * * *", sr.CronExpression)
	assert.True(t, sr.IsActive)
}

func TestScheduledRun_WithProjectAndService(t *testing.T) {
	sr := ScheduledRun{
		ScheduledRunID: "sched_1",
		ProjectID:      func() *uint { v := uint(42); return &v }(),
		ServiceID:      func() *uint { v := uint(99); return &v }(),
		ProjectIID:     "proj1",
		ServiceIID:     "svc1",
	}

	assert.NotNil(t, sr.ProjectID)
	assert.Equal(t, uint(42), *sr.ProjectID)
	assert.Equal(t, "proj1", sr.ProjectIID)
}

func TestScheduledRun_WithTimestamps(t *testing.T) {
	now := time.Now()
	lastRun := now.Add(-1 * time.Hour)
	nextRun := now.Add(1 * time.Hour)

	sr := ScheduledRun{
		ScheduledRunID: "sched_1",
		LastRunAt:      &lastRun,
		NextRunAt:      &nextRun,
	}

	assert.NotNil(t, sr.LastRunAt)
	assert.NotNil(t, sr.NextRunAt)
	assert.True(t, lastRun.Before(nextRun))
}

func TestScheduledRun_Inactive(t *testing.T) {
	sr := ScheduledRun{
		ScheduledRunID: "sched_1",
		IsActive:       false,
	}

	assert.False(t, sr.IsActive)
}

func TestScheduledRun_WithSoftDelete(t *testing.T) {
	now := time.Now()
	sr := ScheduledRun{
		ScheduledRunID: "sched_1",
		DeletedAt:      &now,
	}

	assert.NotNil(t, sr.DeletedAt)
}

func TestScheduledRun_CronVariations(t *testing.T) {
	testCases := []struct {
		desc     string
		cronExpr string
	}{
		{"Every minute", "* * * * *"},
		{"Hourly at :00", "0 * * * *"},
		{"Daily at 9am", "0 9 * * *"},
		{"Weekly Monday", "0 0 * * 1"},
		{"Monthly on 1st", "0 0 1 * *"},
	}

	for _, tc := range testCases {
		t.Run(tc.desc, func(t *testing.T) {
			sr := ScheduledRun{
				ScheduledRunID: "sched_1",
				CronExpression: tc.cronExpr,
			}
			assert.Equal(t, tc.cronExpr, sr.CronExpression)
		})
	}
}

func TestScheduledRun_ConfigJSON(t *testing.T) {
	config := `{"kind":"http","routes":[{"method":"GET","path":"/health"}]}`
	sr := ScheduledRun{
		ScheduledRunID: "sched_1",
		ConfigJSON:     config,
	}

	assert.NotEmpty(t, sr.ConfigJSON)
	assert.Contains(t, sr.ConfigJSON, "routes")
}
