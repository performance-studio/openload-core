package main

import (
	"context"
	"errors"
	nethttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3/log"

	"openload-backend/config"
	appanalytics "openload-backend/internal/application/analytics"
	appdataset "openload-backend/internal/application/dataset"
	appproj "openload-backend/internal/application/project"
	appscheduled "openload-backend/internal/application/scheduled"
	appseq "openload-backend/internal/application/sequence"
	"openload-backend/internal/database"
	"openload-backend/internal/delivery/http"
	"openload-backend/internal/delivery/http/handlers"
	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	infraapimetrics "openload-backend/internal/infrastructure/apimetrics"
	infraexec "openload-backend/internal/infrastructure/execution"
	compositerunner "openload-backend/internal/infrastructure/execution/composite"
	grpcrunner "openload-backend/internal/infrastructure/execution/grpc"
	httprunner "openload-backend/internal/infrastructure/execution/http"
	seqrunner "openload-backend/internal/infrastructure/execution/sequence"
	websocketrunner "openload-backend/internal/infrastructure/execution/websocket"
	infraclickhouse "openload-backend/internal/infrastructure/persistence/clickhouse"
	infrapgres "openload-backend/internal/infrastructure/persistence/postgres"
	infrascheduler "openload-backend/internal/infrastructure/scheduler"
	infras3 "openload-backend/internal/infrastructure/storage/s3"
)

func main() {
	cfg := config.Load()

	// PostgreSQL setup
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalw("open database", "error", err)
	}

	if err := infrapgres.Migrate(db); err != nil {
		log.Fatalw("migrate database", "error", err)
	}

	// ClickHouse setup
	chDB, err := database.OpenClickHouse(cfg.ClickHouseURL)
	if err != nil {
		log.Fatalw("open clickhouse database", "error", err)
	}

	if err := infraclickhouse.Migrate(chDB); err != nil {
		log.Fatalw("migrate clickhouse database", "error", err)
	}

	// Build runner registry with progress tracking
	progressRegistry := infraexec.NewProgressRegistry()
	runners := infraexec.NewRegistry()
	runners.Register("http", httprunner.New(progressRegistry))
	runners.Register("grpc", grpcrunner.New(progressRegistry))
	runners.Register("websocket", websocketrunner.New(progressRegistry))
	runners.Register("sequence", seqrunner.New(""))
	runners.Register(domexec.KindComposite, compositerunner.New(runners, progressRegistry))

	// Create context manager for handling run cancellations
	contextManager := infraexec.NewRunContextManager()

	// Repositories
	projectRepo := infrapgres.NewProjectRepository(db)
	analyticsRepo := infrapgres.NewAnalyticsRepository(db)
	scheduledRepo := infrapgres.NewScheduledRunRepository(db)
	sequenceRepo := infrapgres.NewSequenceRepository(db)
	datasetRepo := infrapgres.NewDatasetRepository(db)
	historyRepo := infraclickhouse.NewHistoryRepository(chDB)

	// S3 archiver (opt-in — only wired when all four credentials are present)
	var archiver domanalytics.RunArchiver = domanalytics.NoopArchiver{}
	if cfg.S3Enabled() {
		a, err := infras3.New(cfg)
		if err != nil {
			log.Fatalw("init S3 archiver", "error", err)
		}
		archiver = a
		log.Infow("S3 archiver enabled", "bucket", cfg.S3Bucket, "region", cfg.S3Region)
	}

	// Use cases
	projectUsecase := appproj.New(projectRepo)
	analyticsUsecase := appanalytics.New(analyticsRepo, historyRepo, runners, contextManager, progressRegistry, datasetRepo, archiver)
	scheduledUsecase := appscheduled.NewUseCase(scheduledRepo, projectRepo, analyticsUsecase)
	sequenceUsecase := appseq.NewUseCase(sequenceRepo, projectRepo)
	datasetUsecase := appdataset.NewUseCase(datasetRepo, projectRepo)

	// HTTP handlers
	projectHandler := handlers.NewProjectHandler(projectUsecase)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsUsecase, projectUsecase, contextManager)
	scheduledHandler := handlers.NewScheduledHandler(scheduledUsecase, analyticsUsecase)
	sequenceHandler := handlers.NewSequenceHandler(sequenceUsecase)
	datasetHandler := handlers.NewDatasetHandler(datasetUsecase)

	// Scheduler for executing scheduled runs (created before appInfoHandler so it can be passed in)
	retentionDays := 0
	if cfg.RetentionEnabled() {
		retentionDays = cfg.RetentionDays
		log.Infow("retention archival enabled", "retention_days", retentionDays)
	}
	purgeMaxDays := 0
	if cfg.MaxRetentionEnabled() {
		purgeMaxDays = cfg.MaxRetentionDays
		log.Infow("S3 purge enabled", "max_retention_days", purgeMaxDays)
	}
	scheduler := infrascheduler.NewScheduler(scheduledRepo, scheduledUsecase, analyticsUsecase, retentionDays, purgeMaxDays)

	// API metrics collector — batches request telemetry to PostgreSQL and runs
	// a daily cleanup keeping only the last 7 days of data.
	metricsCollector := infraapimetrics.NewCollector(db)

	appInfoHandler := handlers.NewAppInfoHandler(handlers.AppInfoDeps{
		PGDB:          db,
		CHDB:          chDB,
		AnalyticsRepo: analyticsRepo,
		ScheduledRepo: scheduledRepo,
		Archiver:      archiver,
		Scheduler:     scheduler,
		Cfg:           cfg,
		Collector:     metricsCollector,
	})

	// HTTP server — metrics middleware inserted after built-ins, before routes
	server := http.NewServer(analyticsHandler, projectHandler, scheduledHandler, sequenceHandler, datasetHandler, appInfoHandler, metricsCollector.Middleware())

	scheduler.Start()

	// Runtime profiling on its own listener, opt-in via PPROF_ADDR. Without it
	// there is no way to see where the load generator's own CPU goes, and a
	// saturated generator looks exactly like a saturated target under test.
	var pprofServer *nethttp.Server
	if cfg.PprofEnabled() {
		pprofServer = http.NewPprofServer(cfg.PprofAddr)
		go func() {
			if listenErr := pprofServer.ListenAndServe(); listenErr != nil &&
				!errors.Is(listenErr, nethttp.ErrServerClosed) {
				log.Errorw("pprof server stopped", "error", listenErr)
			}
		}()
		log.Infow("pprof listening", "address", cfg.PprofAddr)
	}

	go func() {
		if listenErr := server.Listen(cfg.Address); listenErr != nil {
			log.Errorw("fiber server stopped", "error", listenErr)
		}
	}()

	log.Infow("openload backend listening", "address", cfg.Address)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-interrupt

	metricsCollector.Stop()
	scheduler.Stop()
	if pprofServer != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := pprofServer.Shutdown(shutdownCtx); err != nil {
			log.Errorw("pprof shutdown error", "error", err)
		}
		cancel()
	}
	if err := server.ShutdownWithTimeout(5 * time.Second); err != nil {
		log.Errorw("shutdown error", "error", err)
	}
}
