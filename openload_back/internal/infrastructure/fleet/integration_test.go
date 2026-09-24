package fleet

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domanalytics "openload-backend/internal/domain/analytics"
	domexec "openload-backend/internal/domain/execution"
	domfleet "openload-backend/internal/domain/fleet"
)

// recordingRunner stands in for a protocol runner: it reports how much load it
// was asked to generate, which is exactly what a sharding bug would corrupt.
type recordingRunner struct {
	mu        sync.Mutex
	seenLoads []int
	block     chan struct{}
}

func (r *recordingRunner) Execute(ctx context.Context, plan domexec.Plan) (domexec.Result, error) {
	r.mu.Lock()
	r.seenLoads = append(r.seenLoads, plan.LoadValue)
	r.mu.Unlock()

	if r.block != nil {
		select {
		case <-r.block:
		case <-ctx.Done():
			return domexec.Result{Status: domanalytics.RunStatusFailed}, ctx.Err()
		}
	}

	return domexec.Result{
		Status: domanalytics.RunStatusCompleted,
		Routes: []domexec.RouteResult{{
			Method: "GET", Path: "/x",
			Requests:        plan.LoadValue,
			ResponseTimesMS: []float64{float64(plan.LoadValue)},
		}},
	}, nil
}

func (r *recordingRunner) loads() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]int(nil), r.seenLoads...)
}

type stubRegistry struct{ runner domexec.Runner }

func (s stubRegistry) Get(string) (domexec.Runner, bool) { return s.runner, true }

type stubSnapshots struct{}

func (stubSnapshots) GetSnapshot(string) (domexec.RunSnapshot, bool) {
	return domexec.RunSnapshot{}, false
}

// masterTestServer wires a Coordinator behind a real HTTP listener speaking the
// fleet protocol, so the worker under test exercises the actual wire format
// rather than an in-process shortcut.
func masterTestServer(t *testing.T, c *Coordinator) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc(PathRegister, func(w http.ResponseWriter, r *http.Request) {
		var req domfleet.RegisterRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		c.Registry().Register(req)
		writeJSON(t, w, domfleet.RegisterResponse{Accepted: true, HeartbeatSec: 1})
	})
	mux.HandleFunc(PathHeartbeat, func(w http.ResponseWriter, r *http.Request) {
		var req domfleet.HeartbeatRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		resp := domfleet.HeartbeatResponse{Known: true}
		if err := c.Registry().Heartbeat(req); err != nil {
			resp.Known = false
		}
		if runID := c.TakeCancel(req.WorkerID); runID != "" {
			resp.CancelRunID = runID
		}
		writeJSON(t, w, resp)
	})
	mux.HandleFunc(PathDigest, func(w http.ResponseWriter, r *http.Request) {
		var d domfleet.Digest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&d))
		_ = c.SubmitDigest(d)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc(PathResult, func(w http.ResponseWriter, r *http.Request) {
		var res domfleet.ShardResult
		require.NoError(t, json.NewDecoder(r.Body).Decode(&res))
		if err := c.SubmitResult(res); err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func writeJSON(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	require.NoError(t, json.NewEncoder(w).Encode(v))
}

// workerTestServer exposes an Agent's push endpoints over real HTTP, so the
// master's HTTPDispatcher is exercised end to end.
func workerTestServer(t *testing.T, agent *Agent) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc(PathStartShard, func(w http.ResponseWriter, r *http.Request) {
		var a domfleet.ShardAssignment
		require.NoError(t, json.NewDecoder(r.Body).Decode(&a))
		agent.AcceptAssignment(a)
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc(PathCancelShard, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RunID string `json:"run_id"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		agent.CancelRun(body.RunID)
		w.WriteHeader(http.StatusNoContent)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// The headline property of the whole feature: a run distributed over real HTTP
// must generate exactly the requested load and merge back into the totals a
// single-process run would have produced.
func TestFleetEndToEnd_LoadIsSplitAndResultsMergeBack(t *testing.T) {
	const totalLoad = 1000

	registry := NewWorkerRegistry(30 * time.Second)
	coordinator := NewCoordinator(registry, NewHTTPDispatcher(5*time.Second), fixedPressure(0.1),
		CoordinatorConfig{LoadShare: 0.5, PressureCeiling: 0.95,
			MasterTimeout: 30 * time.Second, Heartbeat: 200 * time.Millisecond})

	master := masterTestServer(t, coordinator)

	// Two workers, each with its own agent and listener.
	workerRunners := make([]*recordingRunner, 2)
	for i := range workerRunners {
		runner := &recordingRunner{}
		workerRunners[i] = runner
		agent := NewAgent(
			NewMasterClient(master.URL, 5*time.Second),
			stubRegistry{runner}, stubSnapshots{}, fixedPressure(0.1),
			AgentConfig{
				WorkerID:  string(rune('a' + i)),
				Heartbeat: 100 * time.Millisecond,
				Timeout:   30 * time.Second,
			},
		)
		srv := workerTestServer(t, agent)
		agent.address = srv.URL
		agent.Start()
		t.Cleanup(agent.Stop)
	}

	// Wait for both workers to register themselves.
	require.Eventually(t, func() bool {
		return len(registry.Available()) == 2
	}, 3*time.Second, 50*time.Millisecond, "workers should self-register at boot")

	masterRunner := &recordingRunner{}
	plan := domexec.Plan{RunID: "run-1", Kind: domexec.KindHTTP, LoadValue: totalLoad}

	masterPlan, handle, err := coordinator.Distribute(context.Background(), plan, 60)
	require.NoError(t, err)
	require.NotNil(t, handle)
	defer handle.Release()

	assert.Equal(t, 3, handle.ShardCount(), "1 master + 2 workers")

	masterResult, err := masterRunner.Execute(context.Background(), masterPlan)
	require.NoError(t, err)
	handle.RecordMasterResult(domfleet.ShardCompleted, masterResult)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Empty(t, missing, "every shard reported")
	assert.Equal(t, domanalytics.RunStatusCompleted, merged.Status)

	// The load actually generated, summed across the fleet, is what was asked.
	generated := 0
	for _, l := range masterRunner.loads() {
		generated += l
	}
	for _, r := range workerRunners {
		for _, l := range r.loads() {
			generated += l
		}
	}
	assert.Equal(t, totalLoad, generated, "fleet must generate exactly the requested load")

	require.Len(t, merged.Routes, 1)
	assert.Equal(t, totalLoad, merged.Routes[0].Requests)
	assert.Len(t, merged.Routes[0].ResponseTimesMS, 3, "raw samples from all three shards")
}

func TestFleetEndToEnd_CancelStopsWorkerShards(t *testing.T) {
	registry := NewWorkerRegistry(30 * time.Second)
	coordinator := NewCoordinator(registry, NewHTTPDispatcher(5*time.Second), fixedPressure(0.1),
		CoordinatorConfig{LoadShare: 0, PressureCeiling: 0.95, // master coordinates only
			MasterTimeout: 30 * time.Second, Heartbeat: 200 * time.Millisecond})

	master := masterTestServer(t, coordinator)

	// A runner that blocks until cancelled, so the shard is genuinely in flight.
	runner := &recordingRunner{block: make(chan struct{})}
	agent := NewAgent(
		NewMasterClient(master.URL, 5*time.Second),
		stubRegistry{runner}, stubSnapshots{}, fixedPressure(0.1),
		AgentConfig{WorkerID: "a", Heartbeat: 100 * time.Millisecond, Timeout: 30 * time.Second},
	)
	srv := workerTestServer(t, agent)
	agent.address = srv.URL
	agent.Start()
	t.Cleanup(agent.Stop)

	require.Eventually(t, func() bool {
		return len(registry.Available()) == 1
	}, 3*time.Second, 50*time.Millisecond)

	_, handle, err := coordinator.Distribute(context.Background(),
		domexec.Plan{RunID: "run-1", Kind: domexec.KindHTTP, LoadValue: 100}, 60)
	require.NoError(t, err)
	require.NotNil(t, handle)
	defer handle.Release()

	require.Eventually(t, func() bool {
		_, busy := agent.CurrentRun()
		return busy
	}, 3*time.Second, 50*time.Millisecond, "worker should pick up the shard")

	coordinator.Cancel("run-1")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	merged, missing, err := handle.Wait(ctx)

	require.NoError(t, err)
	assert.Empty(t, missing, "the cancelled shard still reported back")
	// A cancelled run is not a passing run at the requested load.
	assert.Equal(t, domanalytics.RunStatusFailed, merged.Status)
}

func TestFleetEndToEnd_WorkerReRegistersAfterMasterLosesItsRegistry(t *testing.T) {
	// Simulates a master restart: the registry is in-memory, so the worker must
	// notice it is unknown and announce itself again rather than heartbeating
	// into a void forever.
	registry := NewWorkerRegistry(30 * time.Second)
	coordinator := NewCoordinator(registry, NewHTTPDispatcher(5*time.Second), fixedPressure(0.1),
		CoordinatorConfig{LoadShare: 0.5, PressureCeiling: 0.95,
			MasterTimeout: 30 * time.Second, Heartbeat: 100 * time.Millisecond})

	master := masterTestServer(t, coordinator)

	agent := NewAgent(
		NewMasterClient(master.URL, 5*time.Second),
		stubRegistry{&recordingRunner{}}, stubSnapshots{}, fixedPressure(0.1),
		AgentConfig{WorkerID: "a", Heartbeat: 50 * time.Millisecond, Timeout: 30 * time.Second},
	)
	agent.address = "http://127.0.0.1:1"
	agent.Start()
	t.Cleanup(agent.Stop)

	require.Eventually(t, func() bool {
		return len(registry.Available()) == 1
	}, 3*time.Second, 25*time.Millisecond)

	// Wipe the registry the way a master restart would.
	registry.mu.Lock()
	registry.workers = map[string]*domfleet.Worker{}
	registry.mu.Unlock()

	require.Eventually(t, func() bool {
		return len(registry.Available()) == 1
	}, 3*time.Second, 25*time.Millisecond, "worker should re-register itself")
}
