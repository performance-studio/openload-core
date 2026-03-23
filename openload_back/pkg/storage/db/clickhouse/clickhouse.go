package clickhouse

import (
	"fmt"
	"strings"

	"gorm.io/driver/clickhouse"
	"gorm.io/gorm"
)

func Open(dsn string) (*gorm.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("clickhouse dsn is empty")
	}

	return gorm.Open(clickhouse.Open(dsn), &gorm.Config{})
}
