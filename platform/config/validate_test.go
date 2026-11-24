package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func validConfig() Config {
	return Config{
		Address:       ":8182",
		DatabaseURL:   "postgres://localhost/openload",
		ClickHouseURL: "tcp://localhost:9000/openload",
		CORSOrigins:   []string{"http://localhost:8180"},
	}
}

func TestValidateAcceptsStandaloneConfig(t *testing.T) {
	assert.NoError(t, validConfig().Validate())
}

func TestValidateRequiresFleetToken(t *testing.T) {
	cfg := validConfig()
	cfg.InternalAddr = ":9090"
	assert.ErrorContains(t, cfg.Validate(), "OPENLOAD_FLEET_TOKEN")
	cfg.FleetToken = "secret"
	assert.NoError(t, cfg.Validate())
}

func TestValidateRequiresMCPToken(t *testing.T) {
	cfg := validConfig()
	cfg.MCPAddr = ":8183"
	assert.ErrorContains(t, cfg.Validate(), "OPENLOAD_MCP_TOKEN")
	cfg.MCPToken = "secret"
	assert.NoError(t, cfg.Validate())
}

func TestValidateRequiresWorkerMasterURL(t *testing.T) {
	cfg := validConfig()
	cfg.Role = "worker"
	cfg.InternalAddr = ":9090"
	cfg.FleetToken = "secret"
	assert.ErrorContains(t, cfg.Validate(), "MASTER_URL")
}

func TestValidateRejectsIncompleteS3(t *testing.T) {
	cfg := validConfig()
	cfg.S3Bucket = "runs"
	assert.ErrorContains(t, cfg.Validate(), "S3_BUCKET")
}

func TestValidateRejectsInvalidAddress(t *testing.T) {
	cfg := validConfig()
	cfg.Address = "invalid"
	assert.ErrorContains(t, cfg.Validate(), "listen address")
}

func TestLoadReadsSecurityConfiguration(t *testing.T) {
	t.Setenv("OPENLOAD_API_TOKEN", "api-secret")
	t.Setenv("OPENLOAD_FLEET_TOKEN", "fleet-secret")
	t.Setenv("OPENLOAD_CORS_ORIGINS", "http://ui-one, http://ui-two")
	t.Setenv("ENABLE_SWAGGER", "true")
	t.Setenv("ENABLE_MONITOR", "true")

	cfg := Load()
	assert.Equal(t, "api-secret", cfg.APIToken)
	assert.Equal(t, "fleet-secret", cfg.FleetToken)
	assert.Equal(t, []string{"http://ui-one", "http://ui-two"}, cfg.CORSOrigins)
	assert.True(t, cfg.EnableSwagger)
	assert.True(t, cfg.EnableMonitor)
}

func TestLoadReadsMCPConfiguration(t *testing.T) {
	t.Setenv("OPENLOAD_MCP_ADDR", ":8183")
	t.Setenv("OPENLOAD_MCP_TOKEN", "mcp-secret")
	t.Setenv("OPENLOAD_MCP_READ_ONLY", "false")
	t.Setenv("OPENLOAD_MCP_SESSION_TIMEOUT_SECONDS", "60")

	cfg := Load()
	assert.True(t, cfg.MCPEnabled())
	assert.Equal(t, "mcp-secret", cfg.MCPToken)
	assert.False(t, cfg.MCPReadOnly)
	assert.Equal(t, time.Minute, cfg.MCPSessionTimeout)
}
