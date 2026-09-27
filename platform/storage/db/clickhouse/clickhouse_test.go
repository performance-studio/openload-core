package clickhouse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_EmptyDSN_ReturnsError(t *testing.T) {
	db, err := Open("")
	require.Error(t, err)
	assert.Nil(t, db)
	assert.Contains(t, err.Error(), "clickhouse dsn is empty")
}

func TestOpen_WhitespaceDSN_ReturnsError(t *testing.T) {
	db, err := Open("   ")
	require.Error(t, err)
	assert.Nil(t, db)
}

