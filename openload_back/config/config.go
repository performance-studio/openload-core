package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Host          string
	Port          string
	Address       string
	DatabaseURL   string
	ClickHouseURL string

	// Object storage – optional. All fields must be set to enable S3 archival.
	// S3Endpoint is empty for AWS; set it for MinIO / Cloudflare R2 / etc.
	S3Endpoint  string
	S3Bucket    string
	S3Region    string
	S3AccessKey string
	S3SecretKey string

	// RetentionDays is the number of days after a run ends before it is
	// automatically archived to S3. 0 means retention is disabled.
	RetentionDays int

	// MaxRetentionDays is the upper bound on how long archived data is kept in S3.
	// Runs whose archived_at is older than this are permanently deleted (S3 + postgres).
	// 0 means keep forever (disabled). Independent of RetentionDays.
	MaxRetentionDays int

	// PprofAddr is the listen address of the runtime profiling server, e.g.
	// ":6060". Empty (the default) disables profiling: the endpoints expose
	// process internals and can dump the whole heap, so they are opt-in.
	PprofAddr string
}

// PprofEnabled reports whether the runtime profiling server should be started.
func (c Config) PprofEnabled() bool { return c.PprofAddr != "" }

// S3Enabled reports whether all required S3 fields are present.
func (c Config) S3Enabled() bool {
	return c.S3Bucket != "" && c.S3Region != "" &&
		c.S3AccessKey != "" && c.S3SecretKey != ""
}

// RetentionEnabled reports whether automatic run archival is active.
// Both S3 credentials and a positive RetentionDays are required.
func (c Config) RetentionEnabled() bool {
	return c.S3Enabled() && c.RetentionDays > 0
}

// MaxRetentionEnabled reports whether the S3 purge pass is active.
// Requires S3 credentials and a positive MaxRetentionDays.
func (c Config) MaxRetentionEnabled() bool {
	return c.S3Enabled() && c.MaxRetentionDays > 0
}

func Load() Config {
	host := getEnv("HOST", "0.0.0.0")
	port := getEnv("PORT", "8182")
	databaseURL := getEnv(
		"DATABASE_URL",
		"postgres://openload:openload@localhost:5432/openload?sslmode=disable",
	)
	clickhouseURL := getEnv(
		"CLICKHOUSE_URL",
		"tcp://clickhouse:9000/openload?username=openload&password=openload",
	)

	retentionDays, _ := strconv.Atoi(getEnv("RETENTION_DAYS", "0"))
	maxRetentionDays, _ := strconv.Atoi(getEnv("S3_MAX_RETENTION_DAYS", "0"))

	return Config{
		Host:          host,
		Port:          port,
		Address:       fmt.Sprintf("%s:%s", host, port),
		DatabaseURL:   databaseURL,
		ClickHouseURL: clickhouseURL,

		S3Endpoint:  getEnv("S3_ENDPOINT", ""),
		S3Bucket:    getEnv("S3_BUCKET", ""),
		S3Region:    getEnv("S3_REGION", ""),
		S3AccessKey: getEnv("AWS_ACCESS_KEY_ID", ""),
		S3SecretKey: getEnv("AWS_SECRET_ACCESS_KEY", ""),

		RetentionDays:    retentionDays,
		MaxRetentionDays: maxRetentionDays,

		PprofAddr: getEnv("PPROF_ADDR", ""),
	}
}

func getEnv(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}
