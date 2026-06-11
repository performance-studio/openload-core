package config

import (
	"fmt"
	"os"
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
}

// S3Enabled reports whether all required S3 fields are present.
func (c Config) S3Enabled() bool {
	return c.S3Bucket != "" && c.S3Region != "" &&
		c.S3AccessKey != "" && c.S3SecretKey != ""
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
	}
}

func getEnv(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}
