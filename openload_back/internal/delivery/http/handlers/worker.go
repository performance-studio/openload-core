package handlers

import (
	"github.com/gofiber/fiber/v3"

	domfleet "openload-backend/internal/domain/fleet"
	infrafleet "openload-backend/internal/infrastructure/fleet"
)

// WorkerHandler serves the worker's internal API.
//
// Workers normally receive work on their heartbeat poll; these endpoints exist
// so the master can push an assignment or a cancellation immediately instead of
// waiting up to one heartbeat. That matters most for dispatch, where the poll
// interval would otherwise become ramp-start skew between shards.
type WorkerHandler struct {
	agent *infrafleet.Agent
}

func NewWorkerHandler(a *infrafleet.Agent) *WorkerHandler {
	return &WorkerHandler{agent: a}
}

// StartShard accepts an assignment pushed by the master.
func (h *WorkerHandler) StartShard(c fiber.Ctx) error {
	var assignment domfleet.ShardAssignment
	if err := c.Bind().Body(&assignment); err != nil {
		return WriteError(c, err)
	}
	if assignment.RunID == "" || len(assignment.PlanJSON) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "run_id and plan_json are required",
		})
	}

	if !h.agent.AcceptAssignment(assignment) {
		// Conflict, not a generic error: this worker is already running a
		// different shard. The master needs to tell "refused" apart from
		// "accepted" so it can fail the shard now rather than wait out the run
		// deadline for a result no one is producing.
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "worker is already running another shard",
		})
	}

	// Accepted, not OK: execution is asynchronous, and the master must not
	// block its dispatch loop on a shard that runs for ten minutes.
	return c.SendStatus(fiber.StatusAccepted)
}

// CancelShard stops the shard this worker is running for the given run.
func (h *WorkerHandler) CancelShard(c fiber.Ctx) error {
	var body struct {
		RunID string `json:"run_id"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return WriteError(c, err)
	}

	h.agent.CancelRun(body.RunID)
	return c.SendStatus(fiber.StatusNoContent)
}

// Status reports what this worker is doing, for debugging a fleet by hand.
func (h *WorkerHandler) Status(c fiber.Ctx) error {
	runID, busy := h.agent.CurrentRun()
	return c.JSON(fiber.Map{
		"worker_id": h.agent.WorkerID(),
		"busy":      busy,
		"run_id":    runID,
	})
}
