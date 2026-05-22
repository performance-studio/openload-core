package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	cfg := Load()
	assert.NotEmpty(t, cfg.Host, "Host should not be empty")
	assert.NotEmpty(t, cfg.Port, "Port should not be empty")
	assert.NotEmpty(t, cfg.DatabaseURL, "DatabaseURL should not be empty")
}
