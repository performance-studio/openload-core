package clickhouse

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/driver/clickhouse"
	"gorm.io/gorm"

	dbutil "openload-backend/pkg/storage/db"
)

func Open(dsn string) (*gorm.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("clickhouse dsn is empty")
	}

	var db *gorm.DB
	var err error
	for attempt := 1; attempt <= dbutil.MaxConnAttempts; attempt++ {
		db, err = gorm.Open(clickhouse.Open(dsn), &gorm.Config{})
		if err == nil {
			break
		}
		if attempt < dbutil.MaxConnAttempts {
			time.Sleep(dbutil.ConnRetryDelay)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("clickhouse: failed to connect after %d attempts: %w", dbutil.MaxConnAttempts, err)
	}

	return db, nil
}
