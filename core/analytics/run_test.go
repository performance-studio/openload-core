package analytics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunStatusConstants(t *testing.T) {
	assert.Equal(t, "QUEUED", RunStatusQueued)
	assert.Equal(t, "RUNNING", RunStatusRunning)
	assert.Equal(t, "FAILED", RunStatusFailed)
	assert.Equal(t, "COMPLETED", RunStatusCompleted)
	assert.Equal(t, "STOPPED", RunStatusStopped)
	assert.Equal(t, "COMPLETED_WITH_ERRORS", RunStatusCompletedWithErrors)
}

func TestRoundTimeValues_RoundsToTwoDecimals(t *testing.T) {
	r := &Run{
		MedianTime: 1.23456,
		AvgTime:    2.34567,
		MinTime:    0.12344,
		MaxTime:    9.99994,
	}
	r.RoundTimeValues()
	assert.Equal(t, 1.23, r.MedianTime)
	assert.Equal(t, 2.35, r.AvgTime)
	assert.Equal(t, 0.12, r.MinTime)
	assert.Equal(t, 10.0, r.MaxTime)
}

func TestRoundTimeValues_ZeroValues_StayZero(t *testing.T) {
	r := &Run{}
	r.RoundTimeValues()
	assert.Equal(t, 0.0, r.MedianTime)
	assert.Equal(t, 0.0, r.AvgTime)
	assert.Equal(t, 0.0, r.MinTime)
	assert.Equal(t, 0.0, r.MaxTime)
}

func TestRoundTimeValues_ExactValues_Unchanged(t *testing.T) {
	r := &Run{MedianTime: 1.50, AvgTime: 2.25, MinTime: 0.10, MaxTime: 5.00}
	r.RoundTimeValues()
	assert.Equal(t, 1.50, r.MedianTime)
	assert.Equal(t, 2.25, r.AvgTime)
	assert.Equal(t, 0.10, r.MinTime)
	assert.Equal(t, 5.00, r.MaxTime)
}

func TestErrRunNotFound_Message(t *testing.T) {
	assert.EqualError(t, ErrRunNotFound, "run not found")
}
