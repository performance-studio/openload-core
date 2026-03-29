package database

import (
	"openload-backend/internal/entity"
	clickhousedb "openload-backend/pkg/storage/db/clickhouse"
	postgresdb "openload-backend/pkg/storage/db/postgres"
	clickhouserepo "openload-backend/internal/usecase/repo/clickhouse"

	"gorm.io/gorm"
)

func Open(dsn string) (*gorm.DB, error) {
	return postgresdb.Open(dsn)
}

func Migrate(db *gorm.DB) error {
	// Drop old project/service tables if they exist (legacy schema)
	db.Migrator().DropTable("services", "projects")

	return db.AutoMigrate(&entity.Run{}, &entity.RequestStat{}, &entity.Project{}, &entity.Service{})
}

func OpenClickHouse(dsn string) (*gorm.DB, error) {
	return clickhousedb.Open(dsn)
}

func MigrateClickHouse(db *gorm.DB) error {
	repo := clickhouserepo.NewHistory(db)
	return repo.Migrate(db)
}