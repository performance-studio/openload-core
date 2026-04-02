package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"openload-backend/config"
	appanalytics "openload-backend/internal/application/analytics"
	appproj "openload-backend/internal/application/project"
	"openload-backend/internal/database"
	"openload-backend/internal/delivery/http"
	"openload-backend/internal/delivery/http/handlers"
	infraexec "openload-backend/internal/infrastructure/execution"
	httprunner "openload-backend/internal/infrastructure/execution/http"
	infrapgres "openload-backend/internal/infrastructure/persistence/postgres"
	infraclickhouse "openload-backend/internal/infrastructure/persistence/clickhouse"
)

func main() {
	cfg := config.Load()

	// PostgreSQL setup
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}

	if err := infrapgres.Migrate(db); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	// ClickHouse setup
	chDB, err := database.OpenClickHouse(cfg.ClickHouseURL)
	if err != nil {
		log.Fatalf("open clickhouse database: %v", err)
	}

	if err := infraclickhouse.Migrate(chDB); err != nil {
		log.Fatalf("migrate clickhouse database: %v", err)
	}

	// Build runner registry
	runners := infraexec.NewRegistry()
	runners.Register("http", httprunner.New())
	// Register more runners here as they're implemented: gRPC, GraphQL, etc.

	// Repositories
	projectRepo := infrapgres.NewProjectRepository(db)
	analyticsRepo := infrapgres.NewAnalyticsRepository(db)
	historyRepo := infraclickhouse.NewHistoryRepository(chDB)

	// Use cases
	projectUsecase := appproj.New(projectRepo)
	analyticsUsecase := appanalytics.New(analyticsRepo, historyRepo, runners)

	// HTTP handlers
	projectHandler := handlers.NewProjectHandler(projectUsecase)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsUsecase, projectUsecase)

	// HTTP server
	server := http.NewServer(analyticsHandler, projectHandler)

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
