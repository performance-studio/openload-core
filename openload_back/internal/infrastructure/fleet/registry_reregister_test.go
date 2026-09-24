package fleet

import (
	"time"

	"testing"

	domfleet "openload-backend/internal/domain/fleet"
)

// A worker that lost the master for a while — but never restarted and is still
// generating — must keep its shard when it re-announces itself.
//
// The master cannot distinguish "I restarted" from "we lost touch" without
// being told, and it used to assume the worst. On the x2.5 rung (run 588) the
// master stalled for 39s under load; one worker re-registered, the master
// orphaned its shard and failed the run, and the two workers that had generated
// load for the full ten minutes were 404'd when delivering results. The report
// showed 0 requests for a run that had loaded the service throughout.
func TestRegister_KeepsShardWhenWorkerStillRunningIt(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)

	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "10.0.0.1:9090"})
	if !reg.TryClaim("w1", "run-42", 1) {
		t.Fatal("could not assign the shard")
	}

	_, orphan := reg.Register(domfleet.RegisterRequest{
		WorkerID:         "w1",
		Address:          "10.0.0.1:9090",
		ActiveRunID:      "run-42",
		ActiveShardIndex: 1,
	})

	if orphan.RunID != "" {
		t.Fatalf("shard was orphaned while the worker is still running it: %+v", orphan)
	}
}

// A worker that really did restart reports no active assignment, and its shard
// must still be orphaned — otherwise the run waits forever on a result nobody
// owes it.
func TestRegister_OrphansShardWhenWorkerRestarted(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)

	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "10.0.0.1:9090"})
	if !reg.TryClaim("w1", "run-42", 1) {
		t.Fatal("could not assign the shard")
	}

	_, orphan := reg.Register(domfleet.RegisterRequest{
		WorkerID: "w1",
		Address:  "10.0.0.1:9090",
	})

	if orphan.RunID != "run-42" || orphan.ShardIndex != 1 {
		t.Fatalf("a restarted worker's shard must be orphaned, got %+v", orphan)
	}
}

// A worker reporting a DIFFERENT assignment than the master recorded is not
// evidence its old shard survived — that shard is still lost.
func TestRegister_OrphansWhenWorkerReportsDifferentShard(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)

	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "10.0.0.1:9090"})
	if !reg.TryClaim("w1", "run-42", 1) {
		t.Fatal("could not assign the shard")
	}

	_, orphan := reg.Register(domfleet.RegisterRequest{
		WorkerID:         "w1",
		Address:          "10.0.0.1:9090",
		ActiveRunID:      "run-99",
		ActiveShardIndex: 0,
	})

	if orphan.RunID != "run-42" {
		t.Fatalf("expected the recorded shard to be orphaned, got %+v", orphan)
	}
}
