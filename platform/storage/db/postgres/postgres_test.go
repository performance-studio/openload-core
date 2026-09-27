package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_EmptyDSN_ReturnsError(t *testing.T) {
	db, err := Open("")
	require.Error(t, err)
	assert.Nil(t, db)
	assert.Contains(t, err.Error(), "postgres dsn is empty")
}

func TestOpen_WhitespaceDSN_ReturnsError(t *testing.T) {
	db, err := Open("   ")
	require.Error(t, err)
	assert.Nil(t, db)
}

func TestOpen_InvalidDSN_ReturnsError(t *testing.T) {
	db, err := Open("not-a-valid-dsn")
	require.Error(t, err)
	assert.Nil(t, db)
}
