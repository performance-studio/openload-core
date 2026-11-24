package main

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	fiberzap "github.com/gofiber/contrib/v3/zap"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"

	infraapimetrics "openload-backend/adapters/apimetrics"
	infraexec "openload-backend/adapters/execution"
	"openload-backend/adapters/execution/autoscale"
	compositerunner "openload-backend/adapters/execution/composite"
	grpcrunner "openload-backend/adapters/execution/grpc"
	httprunner "openload-backend/adapters/execution/http"
	seqrunner "openload-backend/adapters/execution/sequence"
	websocketrunner "openload-backend/adapters/execution/websocket"
	infrafleet "openload-backend/adapters/fleet"
	"openload-backend/adapters/http"
	"openload-backend/adapters/http/handlers"
	mcpadapter "openload-backend/adapters/mcp"
	infraclickhouse "openload-backend/adapters/persistence/clickhouse"
	infrapgres "openload-backend/adapters/persistence/postgres"
	infrascheduler "openload-backend/adapters/scheduler"
	infras3 "openload-backend/adapters/storage/s3"
	appanalytics "openload-backend/app/analytics"
	appdataset "openload-backend/app/dataset"
	appproj "openload-backend/app/project"
	appscheduled "openload-backend/app/scheduled"
	appseq "openload-backend/app/sequence"
	domanalytics "openload-backend/core/analytics"
	domexec "openload-backend/core/execution"
	"openload-backend/platform/config"
	"openload-backend/platform/database"
)

func main() {
	// Route ALL logs through zap so every line is structured JSON — not just
	// the request logs emitted by the zap middleware. The default contrib
	// config reports the real call site (scheduler.go, usecase.go, ...).
	zapLogger := fiberzap.NewLogger()
	log.SetLogger(zapLogger)
	defer func() { _ = zapLogger.Sync() }()

	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalw("invalid configuration", "error", err)
	}

	// Same binary, migration command and two runtime roles.
	command, err := commandFromArgs(os.Args)
	if err != nil {
		log.Fatalw("invalid command", "error", err)
	}
	if command == "migrate" {
		runMigrations(cfg)
		return
	}

	// Same binary, two roles. A worker needs none of the wiring below — no
	// database, no scheduler, no public API — so it branches before any of it
	// is built rather than constructing and ignoring it.
	if cfg.IsWorker() {
		runWorker(cfg)
		return
	}

	// PostgreSQL setup
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalw("open database", "error", err)
	}

	// ClickHouse setup
	chDB, err := database.OpenClickHouse(cfg.ClickHouseURL)
	if err != nil {
		log.Fatalw("open clickhouse database", "error", err)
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

	// Worker fleet — opt-in via OPENLOAD_INTERNAL_ADDR. Without it the master
	// is a fleet of one and every run executes in-process exactly as before.
	var coordinator *infrafleet.Coordinator
	if cfg.FleetEnabled() {
		coordinator = infrafleet.NewCoordinator(
			infrafleet.NewWorkerRegistry(cfg.MasterTimeout),
			infrafleet.NewHTTPDispatcher(30*time.Second, cfg.FleetToken),
			autoscale.NewResourceSampler(),
			infrafleet.CoordinatorConfig{
				LoadShare:       cfg.MasterLoadShare,
				PressureCeiling: cfg.MasterPressureCeiling,
				MasterTimeout:   cfg.MasterTimeout,
				Heartbeat:       cfg.WorkerHeartbeat,
				Shards:          infrapgres.NewShardRepository(db),
			},
		)
		coordinator.Start()
		log.Infow("worker fleet enabled",
			"internal_address", cfg.InternalAddr,
			"master_load_share", cfg.MasterLoadShare,
			"master_pressure_ceiling", cfg.MasterPressureCeiling)
	}

	// Use cases
	projectUsecase := appproj.New(projectRepo)
	analyticsUsecase := appanalytics.New(analyticsRepo, historyRepo, runners, contextManager, progressRegistry, datasetRepo, archiver)
	if coordinator != nil {
		analyticsUsecase = analyticsUsecase.WithCoordinator(coordinator)
		// Clean up after a previous master process that died mid-run. Its
		// workers already aborted themselves on MASTER_TIMEOUT, so nothing is
		// still generating; what is left is a run row stuck at RUNNING and a
		// partial history behind it.
		analyticsUsecase.ReapOrphanedFleetRuns()
	}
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
		Coordinator:   coordinator,
	})

	// HTTP server — metrics middleware inserted after built-ins, before routes.
	server := http.NewServer(
		analyticsHandler, projectHandler, scheduledHandler, sequenceHandler, datasetHandler, appInfoHandler,
		http.WithMiddleware(metricsCollector.Middleware()),
		http.WithCORSOrigins(cfg.CORSOrigins),
		http.WithAPIToken(cfg.APIToken),
		http.WithFeatureFlags(cfg.EnableSwagger, cfg.EnableMonitor),
	)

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

	// Fleet coordination listens on its own port: it is a private control
	// plane, and binding it separately is what keeps it off whatever the UI is
	// exposed through.
	var internalServer *fiber.App
	if coordinator != nil {
		internalServer = http.NewMasterInternalServer(handlers.NewFleetHandler(coordinator), cfg.FleetToken)
		go func() {
			if listenErr := internalServer.Listen(cfg.InternalAddr, fiber.ListenConfig{DisableStartupMessage: true}); listenErr != nil {
				log.Errorw("fleet internal server stopped", "error", listenErr)
			}
		}()
		log.Infow("fleet internal API listening", "address", cfg.InternalAddr)
	}

	var mcpServer *nethttp.Server
	if cfg.MCPEnabled() {
		mcpServer = mcpadapter.NewServer(cfg.MCPAddr, cfg.MCPToken, cfg.MCPReadOnly,
			cfg.MCPSessionTimeout, analyticsUsecase, projectUsecase)
		go func() {
			if listenErr := mcpServer.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, nethttp.ErrServerClosed) {
				log.Errorw("MCP server stopped", "error", listenErr)
			}
		}()
		log.Infow("MCP listening", "address", cfg.MCPAddr, "read_only", cfg.MCPReadOnly)
	}

	go func() {
		if listenErr := server.Listen(cfg.Address, fiber.ListenConfig{DisableStartupMessage: true}); listenErr != nil {
			log.Errorw("fiber server stopped", "error", listenErr)
		}
	}()

	log.Infow("openload backend listening", "address", cfg.Address)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-interrupt

	metricsCollector.Stop()
	scheduler.Stop()
	if coordinator != nil {
		coordinator.Stop()
	}
	if internalServer != nil {
		if err := internalServer.ShutdownWithTimeout(5 * time.Second); err != nil {
			log.Errorw("fleet internal server shutdown error", "error", err)
		}
	}
	if pprofServer != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := pprofServer.Shutdown(shutdownCtx); err != nil {
			log.Errorw("pprof shutdown error", "error", err)
		}
		cancel()
	}
	if mcpServer != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := mcpServer.Shutdown(shutdownCtx); err != nil {
			log.Errorw("MCP server shutdown error", "error", err)
		}
		cancel()
	}
	if err := server.ShutdownWithTimeout(5 * time.Second); err != nil {
		log.Errorw("shutdown error", "error", err)
	}
}

func commandFromArgs(args []string) (string, error) {
	if len(args) < 2 || args[1] == "serve" {
		return "serve", nil
	}
	if args[1] == "migrate" && len(args) == 2 {
		return "migrate", nil
	}
	return "", fmt.Errorf("usage: %s [serve|migrate]", args[0])
}

func runMigrations(cfg config.Config) {
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalw("open database", "error", err)
	}
	if sqlDB, sqlErr := db.DB(); sqlErr == nil {
		defer sqlDB.Close()
	}
	if err := infrapgres.Migrate(db); err != nil {
		log.Fatalw("migrate database", "error", err)
	}
	if err := infraapimetrics.Migrate(db); err != nil {
		log.Fatalw("migrate api metrics table", "error", err)
	}

	chDB, err := database.OpenClickHouse(cfg.ClickHouseURL)
	if err != nil {
		log.Fatalw("open clickhouse database", "error", err)
	}
	if sqlDB, sqlErr := chDB.DB(); sqlErr == nil {
		defer sqlDB.Close()
	}
	if err := infraclickhouse.Migrate(chDB); err != nil {
		log.Fatalw("migrate clickhouse database", "error", err)
	}
	log.Infow("database migrations completed")
}
