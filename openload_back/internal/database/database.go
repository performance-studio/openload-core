package database

import (
	clickhousedb "openload-backend/pkg/storage/db/clickhouse"
	postgresdb "openload-backend/pkg/storage/db/postgres"
	"gorm.io/gorm"
)

func Open(dsn string) (*gorm.DB, error) {
	return postgresdb.Open(dsn)
}

func OpenClickHouse(dsn string) (*gorm.DB, error) {
	return clickhousedb.Open(dsn)
}
