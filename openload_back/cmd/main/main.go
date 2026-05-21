package main

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"openload-backend/config"
	appanalytics "openload-backend/internal/application/analytics"
	appdataset "openload-backend/internal/application/dataset"
	appproj "openload-backend/internal/application/project"
	appscheduled "openload-backend/internal/application/scheduled"
	appseq "openload-backend/internal/application/sequence"
	"openload-backend/internal/database"
	"openload-backend/internal/delivery/http"
	"openload-backend/internal/delivery/http/handlers"
	infraexec "openload-backend/internal/infrastructure/execution"
	httprunner "openload-backend/internal/infrastructure/execution/http"
	grpcrunner "openload-backend/internal/infrastructure/execution/grpc"
	websocketrunner "openload-backend/internal/infrastructure/execution/websocket"
	seqrunner "openload-backend/internal/infrastructure/execution/sequence"
	infrascheduler "openload-backend/internal/infrastructure/scheduler"
	infrapgres "openload-backend/internal/infrastructure/persistence/postgres"
	infraclickhouse "openload-backend/internal/infrastructure/persistence/clickhouse"
)

func main() {
	cfg := config.Load()

	// PostgreSQL setup
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		slog.Error("open database", "error", err)
		os.Exit(1)
	}

	if err := infrapgres.Migrate(db); err != nil {
		slog.Error("migrate database", "error", err)
		os.Exit(1)
	}

	// ClickHouse setup
	chDB, err := database.OpenClickHouse(cfg.ClickHouseURL)
	if err != nil {
		slog.Error("open clickhouse database", "error", err)
		os.Exit(1)
	}

	if err := infraclickhouse.Migrate(chDB); err != nil {
		slog.Error("migrate clickhouse database", "error", err)
		os.Exit(1)
	}

	// Build runner registry with progress tracking
	progressRegistry := infraexec.NewProgressRegistry()
	runners := infraexec.NewRegistry()
	runners.Register("http", httprunner.New(progressRegistry))
	runners.Register("grpc", grpcrunner.New(progressRegistry))
	runners.Register("websocket", websocketrunner.New(progressRegistry))
	runners.Register("sequence", seqrunner.New(""))

	// Create context manager for handling run cancellations
	contextManager := infraexec.NewRunContextManager()

	// Repositories
	projectRepo := infrapgres.NewProjectRepository(db)
	analyticsRepo := infrapgres.NewAnalyticsRepository(db)
	scheduledRepo := infrapgres.NewScheduledRunRepository(db)
	sequenceRepo := infrapgres.NewSequenceRepository(db)
	datasetRepo := infrapgres.NewDatasetRepository(db)
	historyRepo := infraclickhouse.NewHistoryRepository(chDB)

	// Use cases
	projectUsecase := appproj.New(projectRepo)
	analyticsUsecase := appanalytics.New(analyticsRepo, historyRepo, runners, contextManager, progressRegistry, datasetRepo)
	scheduledUsecase := appscheduled.NewUseCase(scheduledRepo, projectRepo, analyticsUsecase)
	sequenceUsecase := appseq.NewUseCase(sequenceRepo, projectRepo)
	datasetUsecase := appdataset.NewUseCase(datasetRepo, projectRepo)

	// HTTP handlers
	projectHandler := handlers.NewProjectHandler(projectUsecase)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsUsecase, projectUsecase, contextManager)
	scheduledHandler := handlers.NewScheduledHandler(scheduledUsecase, analyticsUsecase)
	sequenceHandler := handlers.NewSequenceHandler(sequenceUsecase)
	datasetHandler := handlers.NewDatasetHandler(datasetUsecase)

	// HTTP server
	server := http.NewServer(analyticsHandler, projectHandler, scheduledHandler, sequenceHandler, datasetHandler)

	// Scheduler for executing scheduled runs
	scheduler := infrascheduler.NewScheduler(scheduledRepo, scheduledUsecase, analyticsUsecase)
	scheduler.Start()

	go func() {
		if listenErr := server.Listen(cfg.Address); listenErr != nil {
			slog.Error("fiber server stopped", "error", listenErr)
		}
	}()

	slog.Info("openload backend listening", "address", cfg.Address)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-interrupt

	scheduler.Stop()
	if err := server.ShutdownWithTimeout(5 * time.Second); err != nil {
		slog.Error("shutdown error", "error", err)
	}
}
