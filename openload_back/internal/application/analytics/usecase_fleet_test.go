package analytics

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
	infraexec "openload-backend/internal/infrastructure/execution"
	infrafleet "openload-backend/internal/infrastructure/fleet"
)

// noopDispatcher accepts every push; nothing is really dispatched in this test.
type noopDispatcher struct{}

func (noopDispatcher) StartShard(_ context.Context, _ domfleet.Worker, _ domfleet.ShardAssignment) error {
	return nil
}

func (noopDispatcher) CancelShard(_ context.Context, _ domfleet.Worker, _ string) error {
	return nil
}

type fixedPressure float64

func (p fixedPressure) Pressure() float64 { return float64(p) }

// A distributed composite run must report the per-sub-run live breakdown just
// like an in-process one: the merged snapshot has to carry SubRunSnapshots and
// GetRunProgress has to map them into SubRunProgress. Regression test for the
// gap where MergeSnapshots dropped the field and the distributed branch never
// built the items.
func TestGetRunProgress_DistributedComposite_ReportsSubRunProgress(t *testing.T) {
	reg := infrafleet.NewWorkerRegistry(30 * time.Second)
	reg.Register(domfleet.RegisterRequest{WorkerID: "a", Address: "http://worker"})
	coord := infrafleet.NewCoordinator(reg, noopDispatcher{}, fixedPressure(0.1), infrafleet.CoordinatorConfig{
		LoadShare:       0.5,
		PressureCeiling: 0.95,
		MasterTimeout:   30 * time.Second,
		Heartbeat:       2 * time.Second,
	})

	// The distributed branch of GetRunProgress answers from the coordinator
	// alone, so the repositories are never touched and can be nil.
	uc := New(nil, nil, infraexec.NewRegistry(), infraexec.NewRunContextManager(),
		infraexec.NewProgressRegistry(), nil, nil).WithCoordinator(coord)

	_, handle, err := coord.Distribute(context.Background(),
		domexec.Plan{RunID: "dist-run", LoadValue: 100}, 600)
	require.NoError(t, err)
	require.NotNil(t, handle)
	require.True(t, handle.MasterRuns())
	defer handle.Release()

	handle.RecordMasterSnapshot(domexec.RunSnapshot{
		ElapsedSec: 5, DurationSec: 60, TotalRequests: 10,
		SubRunSnapshots: []domexec.SubRunSnapshot{{
			Name: "history", ElapsedSec: 5, DurationSec: 60,
			TotalRequests: 10, TotalFailures: 1,
		}},
	})

	snapJSON, err := json.Marshal(domexec.RunSnapshot{
		ElapsedSec: 4, DurationSec: 60, TotalRequests: 5,
		SubRunSnapshots: []domexec.SubRunSnapshot{{
			Name: "history", ElapsedSec: 4, DurationSec: 60,
			TotalRequests: 5, TotalFailures: 0,
		}},
	})
	require.NoError(t, err)
	require.NoError(t, coord.SubmitDigest(domfleet.Digest{
		RunID: "dist-run", ShardIndex: 1, Requests: 5, Failures: 0, SnapshotJSON: snapJSON,
	}))

	resp, err := uc.GetRunProgress("dist-run")
	require.NoError(t, err)
	require.Len(t, resp.SubRunProgress, 1)
	sub := resp.SubRunProgress[0]
	assert.Equal(t, "history", sub.Name)
	assert.Equal(t, 15, sub.TotalRequests, "per-sub-run counts merge across shards")
	assert.Equal(t, 1, sub.TotalFailures)
	assert.Equal(t, 15, resp.TotalRequests, "the merged run totals are unaffected")
}
