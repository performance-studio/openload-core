package clickhouse

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewHistoryRepository_NotNil(t *testing.T) {
	repo := NewHistoryRepository(nil)
	assert.NotNil(t, repo)
}

func TestNewHistoryRepository_StoresDB(t *testing.T) {
	repo := NewHistoryRepository(nil)
	assert.Nil(t, repo.db)
}
