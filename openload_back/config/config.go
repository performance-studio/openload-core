package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Host           string
	Port           string
	Address        string
	DatabaseURL    string
	ClickHouseURL  string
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
		Host:           host,
		Port:           port,
		Address:        fmt.Sprintf("%s:%s", host, port),
		DatabaseURL:    databaseURL,
		ClickHouseURL:  clickhouseURL,
	}
}

func getEnv(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}
