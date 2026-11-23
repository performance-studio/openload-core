package http

import (
	infrafleet "openload-backend/adapters/fleet"
	"openload-backend/adapters/http/handlers"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// NewMasterInternalServer builds the master's coordination listener.
//
// Separate Fiber app rather than extra routes on the public server: the fleet
// API is a private control plane, and binding it to its own port is what keeps
// it off whatever the UI is exposed through. It also skips CORS, compression
// and the response cache — all of which exist for browsers, and one of which
// (the cache) would actively break a heartbeat poll by serving a stale
// assignment.
func NewMasterInternalServer(fleet *handlers.FleetHandler, tokens ...string) *fiber.App {
	app := fiber.New(fiber.Config{
		// Shard plans carry every route of a composite scenario; the default
		// 4 MB body cap is comfortable for control messages but not for those.
		BodyLimit: 64 * 1024 * 1024,
	})
	app.Use(recover.New())
	app.Use(RequireBearerToken(tokenArg(tokens)))

	app.Post(infrafleet.PathRegister, fleet.Register)
	app.Post(infrafleet.PathHeartbeat, fleet.Heartbeat)
	app.Post(infrafleet.PathDigest, fleet.Digest)
	app.Post(infrafleet.PathResult, fleet.Result)
	app.Get(infrafleet.PathFleetInfo, fleet.Fleet)
	app.Get("/health", func(c fiber.Ctx) error { return c.SendString("ok") })

	return app
}

// NewWorkerInternalServer builds a worker's listener: the endpoints the master
// pushes to, plus a health check for the k8s probe.
//
// A worker serves nothing else — no UI, no analytics API, no database. That is
// the whole point of the role split: a worker is a load generator with a
// mailbox.
func NewWorkerInternalServer(worker *handlers.WorkerHandler, tokens ...string) *fiber.App {
	app := fiber.New(fiber.Config{
		BodyLimit: 64 * 1024 * 1024,
	})
	app.Use(recover.New())
	app.Use(RequireBearerToken(tokenArg(tokens)))

	app.Post(infrafleet.PathStartShard, worker.StartShard)
	app.Post(infrafleet.PathCancelShard, worker.CancelShard)
	app.Get("/internal/v1/status", worker.Status)
	app.Get("/health", func(c fiber.Ctx) error { return c.SendString("ok") })

	return app
}
