package fleet

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domfleet "openload-backend/internal/domain/fleet"
)

func TestRegistry_RegisterThenHeartbeat(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)

	worker, _ := reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "http://a", Hostname: "pod-1"})

	assert.Equal(t, domfleet.WorkerIdle, worker.Status)
	require.NoError(t, reg.Heartbeat(domfleet.HeartbeatRequest{
		WorkerID: "w1", Status: domfleet.WorkerBusy, VUCount: 500, Requests: 10, Pressure: 0.4,
	}))

	got, ok := reg.Get("w1")
	require.True(t, ok)
	assert.Equal(t, 500, got.VUCount)
	assert.Equal(t, 0.4, got.Pressure)
}

func TestRegistry_HeartbeatFromUnknownWorkerTellsItToReRegister(t *testing.T) {
	// The path taken after a master restart: the registry is in-memory, so the
	// worker learns to announce itself again rather than heartbeating into void.
	reg := NewWorkerRegistry(30 * time.Second)

	err := reg.Heartbeat(domfleet.HeartbeatRequest{WorkerID: "ghost"})

	assert.ErrorIs(t, err, domfleet.ErrWorkerUnknown)
}

func TestRegistry_ReRegisterUpdatesAddressInPlace(t *testing.T) {
	// A restarted pod keeps its identity but lands on a new IP. Counting it
	// twice would overstate fleet capacity.
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "http://old"})

	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "http://new"})

	assert.Len(t, reg.List(), 1)
	got, _ := reg.Get("w1")
	assert.Equal(t, "http://new", got.Address)
}

func TestRegistry_ExpireStaleMarksLostAndKeepsThem(t *testing.T) {
	// Lost workers are kept so a run can report which pod vanished; a deleted
	// worker just looks like a shard that never reported.
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	reg.Register(domfleet.RegisterRequest{WorkerID: "w2"})

	base := time.Now()
	reg.now = func() time.Time { return base.Add(time.Hour) }
	expired := reg.ExpireStale()

	require.Len(t, expired, 2)
	assert.Len(t, reg.List(), 2)
	got, _ := reg.Get("w1")
	assert.Equal(t, domfleet.WorkerLost, got.Status)
}

func TestRegistry_ExpireStaleIsIdempotent(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	base := time.Now()
	reg.now = func() time.Time { return base.Add(time.Hour) }

	assert.Len(t, reg.ExpireStale(), 1)
	assert.Empty(t, reg.ExpireStale(), "an already-lost worker is not re-reported")
}

func TestRegistry_LostWorkerRejoinsCleanOnReRegistration(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	reg.Assign("w1", "r1", 2)
	base := time.Now()
	reg.now = func() time.Time { return base.Add(time.Hour) }
	reg.ExpireStale()

	reg.Register(domfleet.RegisterRequest{WorkerID: "w1", Address: "http://back"})

	got, _ := reg.Get("w1")
	assert.Equal(t, domfleet.WorkerIdle, got.Status)
	assert.Empty(t, got.RunID, "whatever it was running was aborted on its side")
}

func TestRegistry_PruneDropsLongLostWorkers(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	base := time.Now()
	reg.now = func() time.Time { return base.Add(time.Hour) }
	reg.ExpireStale()

	reg.Prune(5 * time.Minute)

	assert.Empty(t, reg.List())
}

func TestRegistry_AvailableExcludesBusyAndStale(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "idle"})
	reg.Register(domfleet.RegisterRequest{WorkerID: "busy"})
	reg.Assign("busy", "r1", 1)

	available := reg.Available()

	require.Len(t, available, 1)
	assert.Equal(t, "idle", available[0].ID)
}

func TestRegistry_AvailableIsDeterministicallyOrdered(t *testing.T) {
	// Shard assignment must not depend on Go's map iteration order.
	reg := NewWorkerRegistry(30 * time.Second)
	for _, id := range []string{"c", "a", "b"} {
		reg.Register(domfleet.RegisterRequest{WorkerID: id})
	}

	first := reg.Available()
	for i := 0; i < 10; i++ {
		assert.Equal(t, first, reg.Available())
	}
	assert.Equal(t, "a", first[0].ID)
}

func TestRegistry_ReleaseClearsPerShardCounters(t *testing.T) {
	// Otherwise the fleet table keeps showing a finished run's numbers.
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	reg.Assign("w1", "r1", 3)
	require.NoError(t, reg.Heartbeat(domfleet.HeartbeatRequest{
		WorkerID: "w1", VUCount: 500, Requests: 900, Failures: 3,
	}))

	reg.Release("w1")

	got, _ := reg.Get("w1")
	assert.Equal(t, domfleet.WorkerIdle, got.Status)
	assert.Empty(t, got.RunID)
	assert.Zero(t, got.VUCount)
	assert.Zero(t, got.Requests)
	assert.Zero(t, got.Failures)
}

func TestRegistry_ReleaseDoesNotResurrectLostWorker(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	base := time.Now()
	reg.now = func() time.Time { return base.Add(time.Hour) }
	reg.ExpireStale()

	reg.Release("w1")

	got, _ := reg.Get("w1")
	assert.Equal(t, domfleet.WorkerLost, got.Status)
}

func TestRegistry_WorkersForRunOrderedByShard(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	reg.Register(domfleet.RegisterRequest{WorkerID: "w2"})
	reg.Register(domfleet.RegisterRequest{WorkerID: "other"})
	reg.Assign("w2", "r1", 2)
	reg.Assign("w1", "r1", 1)
	reg.Assign("other", "r2", 1)

	got := reg.WorkersForRun("r1")

	require.Len(t, got, 2)
	assert.Equal(t, 1, got[0].ShardIndex)
	assert.Equal(t, 2, got[1].ShardIndex)
}

func TestRegistry_CountSplitsLiveAndBusy(t *testing.T) {
	reg := NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "w1"})
	reg.Register(domfleet.RegisterRequest{WorkerID: "w2"})
	reg.Assign("w1", "r1", 0)

	live, busy := reg.Count()

	assert.Equal(t, 2, live)
	assert.Equal(t, 1, busy)
}

func TestWorker_StaleUsesHeartbeatAge(t *testing.T) {
	base := time.Now()
	worker := domfleet.Worker{LastHeartbeat: base}

	assert.False(t, worker.Stale(base.Add(10*time.Second), 30*time.Second))
	assert.True(t, worker.Stale(base.Add(31*time.Second), 30*time.Second))
}
