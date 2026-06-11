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
