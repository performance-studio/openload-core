package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_EmptyDSN_ReturnsError(t *testing.T) {
	db, err := Open("")
	require.Error(t, err)
	assert.Nil(t, db)
}

func TestOpen_InvalidDSN_ReturnsError(t *testing.T) {
	db, err := Open("not-a-valid-dsn")
	require.Error(t, err)
	assert.Nil(t, db)
}

func TestOpenClickHouse_EmptyDSN_ReturnsError(t *testing.T) {
	db, err := OpenClickHouse("")
	require.Error(t, err)
	assert.Nil(t, db)
}

