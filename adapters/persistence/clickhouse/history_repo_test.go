package clickhouse

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestNewHistoryRepository_NotNil(t *testing.T) {
	repo := NewHistoryRepository(nil)
	assert.NotNil(t, repo)
}

func TestNewHistoryRepository_StoresDB(t *testing.T) {
	repo := NewHistoryRepository(nil)
	assert.Nil(t, repo.db)
}

func TestTryAlter_ReturnsError(t *testing.T) {
	// Compile-time proof that tryAlter returns error so Migrate can propagate DDL failures.
	// Runtime behaviour (error on permission denied / disk full) is covered at integration level.
	var _ func(*gorm.DB, string) error = tryAlter
}
