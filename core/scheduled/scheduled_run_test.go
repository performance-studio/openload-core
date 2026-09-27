package scheduled

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestGenerateScheduledRunID_HasPrefix(t *testing.T) {
	id := GenerateScheduledRunID()
	assert.True(t, strings.HasPrefix(id, "sched_"), "expected sched_ prefix, got %q", id)
}

func TestGenerateScheduledRunID_TwoCallsDifferentNanoseconds(t *testing.T) {
	id1 := GenerateScheduledRunID()
	// The generator embeds nanoseconds; brief sleep ensures different value.
	time.Sleep(time.Millisecond)
	id2 := GenerateScheduledRunID()
	assert.NotEqual(t, id1, id2)
}

func TestGenerateScheduledRunID_ReasonableLength(t *testing.T) {
	id := GenerateScheduledRunID()
	assert.Greater(t, len(id), 7)
}

func TestScheduledRun_TableName(t *testing.T) {
	sr := ScheduledRun{}
	assert.Equal(t, "scheduled_runs", sr.TableName())
}
