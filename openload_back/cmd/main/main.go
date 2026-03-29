package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"openload-backend/config"
	"openload-backend/internal/app"
	analyticshandler "openload-backend/internal/controller/http/handlers/analytics"
	projecthandler "openload-backend/internal/controller/http/handlers/project"
	httpserver "openload-backend/internal/controller/http/server"
	"openload-backend/internal/database"
	"openload-backend/internal/usecase"
	clickhouserepo "openload-backend/internal/usecase/repo/clickhouse"
	gormrepo "openload-backend/internal/usecase/repo/gorm"
)

func main() {
	cfg := config.Load()

	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	chDB, err := database.OpenClickHouse(cfg.ClickHouseURL)
	if err != nil {
		log.Fatalf("open clickhouse database: %v", err)
	}

	if err := database.MigrateClickHouse(chDB); err != nil {
		log.Fatalf("migrate clickhouse database: %v", err)
	}

	analyticsRepo := gormrepo.NewAnalytics(db)
	chHistoryRepo := clickhouserepo.NewHistory(chDB)
	analyticsUsecase := usecase.NewAnalytics(analyticsRepo, chHistoryRepo)
	analyticsHTTPHandler := analyticshandler.New(analyticsUsecase)

	projectRepo := gormrepo.NewProject(db)
	projectUsecase := usecase.NewProject(projectRepo)
	projectHTTPHandler := projecthandler.New(projectUsecase)

	application := &app.Application{
		Config:           cfg,
		DB:               db,
		AnalyticsUsecase: analyticsUsecase,
		AnalyticsHandler: analyticsHTTPHandler,
		ProjectUsecase:   projectUsecase,
		ProjectHandler:   projectHTTPHandler,
	}

	server := httpserver.New(application.AnalyticsHandler, application.ProjectHandler)

	go func() {
		if listenErr := server.Listen(cfg.Address); listenErr != nil {
			log.Printf("fiber server stopped: %v", listenErr)
		}
	}()

	log.Printf("openload backend listening on %s", cfg.Address)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-interrupt

	if err := server.ShutdownWithTimeout(5 * time.Second); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}
