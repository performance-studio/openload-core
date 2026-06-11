package clickhouse

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/driver/clickhouse"
	"gorm.io/gorm"
)

const (
	maxAttempts = 10
	retryDelay  = 3 * time.Second
)

func Open(dsn string) (*gorm.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("clickhouse dsn is empty")
	}

	var db *gorm.DB
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		db, err = gorm.Open(clickhouse.Open(dsn), &gorm.Config{})
		if err == nil {
			break
		}
		if attempt < maxAttempts {
			time.Sleep(retryDelay)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("clickhouse: failed to connect after %d attempts: %w", maxAttempts, err)
	}

	return db, nil
}
