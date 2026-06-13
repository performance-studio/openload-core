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

func TestS3Enabled_AllFieldsSet_ReturnsTrue(t *testing.T) {
	t.Parallel()
	cfg := Config{
		S3Bucket:    "my-bucket",
		S3Region:    "us-east-1",
		S3AccessKey: "AKIAIOSFODNN7EXAMPLE",
		S3SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	}
	assert.True(t, cfg.S3Enabled())
}

func TestS3Enabled_MissingBucket_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := Config{S3Region: "us-east-1", S3AccessKey: "key", S3SecretKey: "secret"}
	assert.False(t, cfg.S3Enabled())
}

func TestS3Enabled_MissingRegion_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := Config{S3Bucket: "bucket", S3AccessKey: "key", S3SecretKey: "secret"}
	assert.False(t, cfg.S3Enabled())
}

func TestS3Enabled_MissingAccessKey_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := Config{S3Bucket: "bucket", S3Region: "us-east-1", S3SecretKey: "secret"}
	assert.False(t, cfg.S3Enabled())
}

func TestS3Enabled_MissingSecretKey_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := Config{S3Bucket: "bucket", S3Region: "us-east-1", S3AccessKey: "key"}
	assert.False(t, cfg.S3Enabled())
}

func TestS3Enabled_AllEmpty_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, Config{}.S3Enabled())
}

func TestS3Enabled_EndpointOptional(t *testing.T) {
	t.Parallel()
	// S3Endpoint is not required — S3Enabled should return true without it
	cfg := Config{
		S3Bucket:    "bucket",
		S3Region:    "auto",
		S3AccessKey: "key",
		S3SecretKey: "secret",
		// S3Endpoint intentionally omitted
	}
	assert.True(t, cfg.S3Enabled())
}

// -- RetentionEnabled ---------------------------------------------------------

func fullS3Config() Config {
	return Config{
		S3Bucket:    "bucket",
		S3Region:    "us-east-1",
		S3AccessKey: "key",
		S3SecretKey: "secret",
	}
}

func TestRetentionEnabled_S3AndDaysSet_ReturnsTrue(t *testing.T) {
	t.Parallel()
	cfg := fullS3Config()
	cfg.RetentionDays = 7
	assert.True(t, cfg.RetentionEnabled())
}

func TestRetentionEnabled_S3DisabledDaysSet_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := Config{RetentionDays: 7} // no S3 fields
	assert.False(t, cfg.RetentionEnabled())
}

func TestRetentionEnabled_S3EnabledDaysZero_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := fullS3Config()
	cfg.RetentionDays = 0
	assert.False(t, cfg.RetentionEnabled())
}

func TestRetentionEnabled_S3EnabledDaysNegative_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := fullS3Config()
	cfg.RetentionDays = -1
	assert.False(t, cfg.RetentionEnabled())
}

func TestRetentionEnabled_BothDisabled_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, Config{}.RetentionEnabled())
}

// -- MaxRetentionEnabled ------------------------------------------------------

func TestMaxRetentionEnabled_S3AndDaysSet_ReturnsTrue(t *testing.T) {
	t.Parallel()
	cfg := fullS3Config()
	cfg.MaxRetentionDays = 90
	assert.True(t, cfg.MaxRetentionEnabled())
}

func TestMaxRetentionEnabled_S3DisabledDaysSet_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := Config{MaxRetentionDays: 90} // no S3 fields
	assert.False(t, cfg.MaxRetentionEnabled())
}

func TestMaxRetentionEnabled_S3EnabledDaysZero_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := fullS3Config()
	cfg.MaxRetentionDays = 0
	assert.False(t, cfg.MaxRetentionEnabled())
}

func TestMaxRetentionEnabled_S3EnabledDaysNegative_ReturnsFalse(t *testing.T) {
	t.Parallel()
	cfg := fullS3Config()
	cfg.MaxRetentionDays = -1
	assert.False(t, cfg.MaxRetentionEnabled())
}

func TestMaxRetentionEnabled_BothDisabled_ReturnsFalse(t *testing.T) {
	t.Parallel()
	assert.False(t, Config{}.MaxRetentionEnabled())
}
