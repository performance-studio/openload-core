package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	domfleet "openload-backend/internal/domain/fleet"
	infrafleet "openload-backend/internal/infrastructure/fleet"
)

// FleetHandler serves the master's coordination API: worker registration,
// heartbeats (which double as the work poll), progress digests and final shard
// results.
//
// It is mounted on the internal listener only. Coordination is a private
// control plane — exposing it on the public port would let anyone reachable
// from the UI enqueue shards or forge results.
type FleetHandler struct {
	coordinator *infrafleet.Coordinator
}

func NewFleetHandler(c *infrafleet.Coordinator) *FleetHandler {
	return &FleetHandler{coordinator: c}
}

// Register accepts a worker announcing itself at boot.
func (h *FleetHandler) Register(c fiber.Ctx) error {
	var req domfleet.RegisterRequest
	if err := c.Bind().Body(&req); err != nil {
		return WriteError(c, err)
	}
	if req.WorkerID == "" || req.Address == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "worker_id and address are required",
		})
	}

	// Through the coordinator, not the registry directly: a worker that
	// re-registers mid-shard has abandoned that shard, and the run holding it
	// has to be told rather than left waiting on a result nobody owes.
	h.coordinator.RegisterWorker(req)

	return c.JSON(domfleet.RegisterResponse{
		Accepted:         true,
		HeartbeatSec:     int(h.coordinator.HeartbeatInterval().Seconds()),
		MasterTimeoutSec: int(h.coordinator.MasterTimeout().Seconds()),
	})
}

// Heartbeat records liveness and returns any pending work or cancellation.
//
// An unknown worker gets Known=false rather than an error status: the master
// restarted and lost its in-memory registry, and the worker's correct response
// is to re-register, not to treat this as a failure and start its abort clock.
func (h *FleetHandler) Heartbeat(c fiber.Ctx) error {
	var req domfleet.HeartbeatRequest
	if err := c.Bind().Body(&req); err != nil {
		return WriteError(c, err)
	}

	if err := h.coordinator.Registry().Heartbeat(req); err != nil {
		if errors.Is(err, domfleet.ErrWorkerUnknown) {
			return c.JSON(domfleet.HeartbeatResponse{Known: false})
		}
		return WriteError(c, err)
	}

	resp := domfleet.HeartbeatResponse{Known: true}
	if runID := h.coordinator.TakeCancel(req.WorkerID); runID != "" {
		resp.CancelRunID = runID
	}
	return c.JSON(resp)
}

// Digest accepts a worker's periodic progress report.
//
// A digest for a run the master is not tracking is a straggler from a run that
// already ended — acknowledged rather than rejected, so the worker does not
// retry something that can never land.
func (h *FleetHandler) Digest(c fiber.Ctx) error {
	var digest domfleet.Digest
	if err := c.Bind().Body(&digest); err != nil {
		return WriteError(c, err)
	}

	if err := h.coordinator.SubmitDigest(digest); err != nil {
		if errors.Is(err, domfleet.ErrShardUnknown) {
			return c.SendStatus(fiber.StatusAccepted)
		}
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// Result accepts a worker's final shard result.
//
// Unlike a digest, a result for an unknown run is reported as 404: the worker
// retries this message precisely because losing it would leave the master
// waiting, so it needs to be able to tell "not delivered" from "delivered but
// no longer wanted".
func (h *FleetHandler) Result(c fiber.Ctx) error {
	var res domfleet.ShardResult
	if err := c.Bind().Body(&res); err != nil {
		return WriteError(c, err)
	}

	if err := h.coordinator.SubmitResult(res); err != nil {
		if errors.Is(err, domfleet.ErrShardUnknown) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "run is no longer tracked",
			})
		}
		return WriteError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// Fleet reports the current worker fleet, for /app-info and debugging.
func (h *FleetHandler) Fleet(c fiber.Ctx) error {
	live, busy := h.coordinator.Registry().Count()
	return c.JSON(fiber.Map{
		"workers":         h.coordinator.Registry().List(),
		"live":            live,
		"busy":            busy,
		"active_runs":     h.coordinator.ActiveRuns(),
		"master_pressure": h.coordinator.Pressure(),
	})
}
