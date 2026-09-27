package sequence

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestGenerateSequenceID_HasPrefix(t *testing.T) {
	id := GenerateSequenceID()
	assert.True(t, strings.HasPrefix(id, "seq_"), "expected seq_ prefix, got %q", id)
}

func TestGenerateSequenceID_TwoCallsDifferentNanoseconds(t *testing.T) {
	id1 := GenerateSequenceID()
	// The generator embeds nanoseconds; brief sleep ensures different value.
	time.Sleep(time.Millisecond)
	id2 := GenerateSequenceID()
	assert.NotEqual(t, id1, id2)
}

func TestSequenceSentinelErrors_NotNilAndHaveMessage(t *testing.T) {
	errs := []error{
		ErrSequenceNotFound,
		ErrInvalidName,
		ErrInvalidSteps,
		ErrDuplicateID,
	}
	for _, err := range errs {
		assert.NotNil(t, err)
		assert.NotEmpty(t, err.Error())
	}
}

func TestSequenceSentinelErrors_AreDistinct(t *testing.T) {
	assert.NotEqual(t, ErrSequenceNotFound, ErrInvalidName)
	assert.NotEqual(t, ErrInvalidName, ErrInvalidSteps)
	assert.NotEqual(t, ErrInvalidSteps, ErrDuplicateID)
}

func TestSequence_TableName(t *testing.T) {
	s := Sequence{}
	assert.Equal(t, "sequences", s.TableName())
}
