package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"

	"openload-backend/config"
	"openload-backend/internal/delivery/http"
	"openload-backend/internal/delivery/http/handlers"
	domexec "openload-backend/internal/domain/execution"
	infraexec "openload-backend/internal/infrastructure/execution"
	"openload-backend/internal/infrastructure/execution/autoscale"
	compositerunner "openload-backend/internal/infrastructure/execution/composite"
	grpcrunner "openload-backend/internal/infrastructure/execution/grpc"
	httprunner "openload-backend/internal/infrastructure/execution/http"
	seqrunner "openload-backend/internal/infrastructure/execution/sequence"
	websocketrunner "openload-backend/internal/infrastructure/execution/websocket"
	infrafleet "openload-backend/internal/infrastructure/fleet"
)

// runWorker boots the process as a fleet worker.
//
// A worker is a load generator with a mailbox: the same runner registry as the
// master and nothing else. No Postgres, no ClickHouse, no S3, no scheduler, no
// public API. That is not merely tidiness — the master is the only DB writer by
// design, and a worker that could write would let N pods race on the same run's
// rows.
func runWorker(cfg config.Config) {
	if cfg.MasterURL == "" {
		log.Fatalw("worker requires MASTER_URL")
	}

	progressRegistry := infraexec.NewProgressRegistry()
	runners := infraexec.NewRegistry()
	runners.Register("http", httprunner.New(progressRegistry))
	runners.Register("grpc", grpcrunner.New(progressRegistry))
	runners.Register("websocket", websocketrunner.New(progressRegistry))
	runners.Register("sequence", seqrunner.New(""))
	runners.Register(domexec.KindComposite, compositerunner.New(runners, progressRegistry))

	// The worker reports its own pressure on every heartbeat so the master can
	// show which pod is struggling before the run's numbers go bad.
	sampler := autoscale.NewResourceSampler()

	master := infrafleet.NewMasterClient(cfg.MasterURL, 30*time.Second)
	agent := infrafleet.NewAgent(master, runners, progressRegistry, sampler, infrafleet.AgentConfig{
		WorkerID:  os.Getenv("OPENLOAD_WORKER_ID"),
		Address:   workerAdvertiseAddress(cfg),
		Heartbeat: cfg.WorkerHeartbeat,
		Timeout:   cfg.MasterTimeout,
	})

	server := http.NewWorkerInternalServer(handlers.NewWorkerHandler(agent))

	agent.Start()
	go func() {
		if err := server.Listen(cfg.InternalAddr, fiber.ListenConfig{DisableStartupMessage: true}); err != nil {
			log.Errorw("worker internal server stopped", "error", err)
		}
	}()

	log.Infow("openload worker listening",
		"worker_id", agent.WorkerID(),
		"internal_address", cfg.InternalAddr,
		"master", cfg.MasterURL)

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT)
	<-interrupt

	// Stop the agent first so the running shard is cancelled and its (partial)
	// result reported before the listener goes away. Shutting the server first
	// would strand the master waiting on a shard that is quietly dying.
	agent.Stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = shutdownCtx
	if err := server.ShutdownWithTimeout(5 * time.Second); err != nil {
		log.Errorw("worker shutdown error", "error", err)
	}
}

// workerAdvertiseAddress is the URL the master should dial this worker on.
//
// POD_IP (from the downward API) is preferred over the hostname: a pod name
// only resolves through a headless Service, and requiring one would make the
// fleet depend on a Service the operator might not have created.
func workerAdvertiseAddress(cfg config.Config) string {
	if explicit := os.Getenv("OPENLOAD_ADVERTISE_URL"); explicit != "" {
		return explicit
	}

	port := internalPort(cfg.InternalAddr)
	if podIP := os.Getenv("POD_IP"); podIP != "" {
		return "http://" + podIP + ":" + port
	}
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		return "http://" + hostname + ":" + port
	}
	return "http://127.0.0.1:" + port
}

// internalPort extracts the port from a listen address like ":9090".
func internalPort(addr string) string {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[i+1:]
		}
	}
	return addr
}
