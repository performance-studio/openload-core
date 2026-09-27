package database

import (
	clickhousedb "openload-backend/platform/storage/db/clickhouse"
	postgresdb "openload-backend/platform/storage/db/postgres"
	"gorm.io/gorm"
)

func Open(dsn string) (*gorm.DB, error) {
	return postgresdb.Open(dsn)
}

func OpenClickHouse(dsn string) (*gorm.DB, error) {
	return clickhousedb.Open(dsn)
}
