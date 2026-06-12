package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// getEnv's "value is set" branch is never hit by TestLoadConfig (which only
// exercises fallbacks), so cover it explicitly here.

func TestGetEnv_ReturnsTrimmedValue_WhenSet(t *testing.T) {
	t.Setenv("OPENLOAD_GETENV_TEST", "  custom-value  ")
	assert.Equal(t, "custom-value", getEnv("OPENLOAD_GETENV_TEST", "fallback"))
}

func TestGetEnv_ReturnsFallback_WhenBlank(t *testing.T) {
	t.Setenv("OPENLOAD_GETENV_TEST_BLANK", "   ")
	assert.Equal(t, "fallback", getEnv("OPENLOAD_GETENV_TEST_BLANK", "fallback"))
}

func TestGetEnv_ReturnsFallback_WhenUnset(t *testing.T) {
	assert.Equal(t, "fallback", getEnv("OPENLOAD_GETENV_DEFINITELY_UNSET_XYZ", "fallback"))
}

func TestLoad_ReadsEnvOverrides(t *testing.T) {
	t.Setenv("HOST", "127.0.0.1")
	t.Setenv("PORT", "9999")
	t.Setenv("RETENTION_DAYS", "7")
	t.Setenv("S3_MAX_RETENTION_DAYS", "90")
	t.Setenv("S3_BUCKET", "my-bucket")

	cfg := Load()
	assert.Equal(t, "127.0.0.1", cfg.Host)
	assert.Equal(t, "9999", cfg.Port)
	assert.Equal(t, "127.0.0.1:9999", cfg.Address)
	assert.Equal(t, 7, cfg.RetentionDays)
	assert.Equal(t, 90, cfg.MaxRetentionDays)
	assert.Equal(t, "my-bucket", cfg.S3Bucket)
}
