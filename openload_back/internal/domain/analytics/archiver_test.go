package analytics

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoopArchiver_Archive_ReturnsErrNotConfigured(t *testing.T) {
	t.Parallel()
	err := NoopArchiver{}.Archive(context.Background(), "r1", nil, nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrArchiverNotConfigured)
}

func TestNoopArchiver_Restore_ReturnsErrNotConfigured(t *testing.T) {
	t.Parallel()
	h, e, err := NoopArchiver{}.Restore(context.Background(), "r1")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrArchiverNotConfigured)
	assert.Nil(t, h)
	assert.Nil(t, e)
}

func TestNoopArchiver_Exists_ReturnsFalseAndErrNotConfigured(t *testing.T) {
	t.Parallel()
	exists, err := NoopArchiver{}.Exists(context.Background(), "r1")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrArchiverNotConfigured)
	assert.False(t, exists)
}

func TestNoopArchiver_Delete_ReturnsErrNotConfigured(t *testing.T) {
	t.Parallel()
	err := NoopArchiver{}.Delete(context.Background(), "r1")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrArchiverNotConfigured)
}

func TestErrArchiverNotConfigured_Message(t *testing.T) {
	t.Parallel()
	assert.Contains(t, ErrArchiverNotConfigured.Error(), "S3_BUCKET")
}
