// Package fleet holds the domain vocabulary for distributed load generation:
// one master that owns run state and the database, plus X stateless workers
// that each generate a slice of the load.
//
// Why a fleet exists at all: one pod IP has ~28k ephemeral ports (64k with a
// widened ip_local_port_range) and every WebSocket VU holds one for the whole
// run, so a single process cannot exceed that ceiling no matter how much CPU
// it is given. Horizontal distribution is the only unbounded lever.
package fleet

import "time"

// Role selects which half of the binary boots. Same image, same code paths for
// load generation — only the wiring differs.
const (
	RoleMaster = "master"
	RoleWorker = "worker"
)

// Worker lifecycle states as seen by the master.
const (
	// WorkerIdle — registered and heartbeating, no shard assigned.
	WorkerIdle = "idle"
	// WorkerBusy — executing an assigned shard.
	WorkerBusy = "busy"
	// WorkerLost — heartbeats stopped arriving. Kept in the registry (not
	// deleted) so a run that lost a worker can report which one, rather than
	// silently reporting a shard that never came back.
	WorkerLost = "lost"
)

// Shard execution states reported by workers.
const (
	ShardRunning   = "running"
	ShardCompleted = "completed"
	ShardFailed    = "failed"
	ShardAborted   = "aborted" // worker gave up: master went silent
)

// Worker is one load-generating pod as tracked by the master.
type Worker struct {
	ID            string    `json:"id"`
	Address       string    `json:"address"` // internal base URL, e.g. http://10.1.2.3:9090
	Hostname      string    `json:"hostname"`
	Status        string    `json:"status"`
	RegisteredAt  time.Time `json:"registered_at"`
	LastHeartbeat time.Time `json:"last_heartbeat"`

	// Current assignment, empty when idle.
	RunID      string `json:"run_id,omitempty"`
	ShardIndex int    `json:"shard_index"`

	// Last reported self-measurements, for the /app-info fleet table.
	Pressure float64 `json:"pressure"` // 0..1+, from the same sampler the autoscaler uses
	VUCount  int     `json:"vu_count"` // live VUs on this worker
	Requests int     `json:"requests"` // requests generated so far in the current shard
	Failures int     `json:"failures"`
}

// Stale reports whether the worker has gone quiet for longer than timeout.
func (w Worker) Stale(now time.Time, timeout time.Duration) bool {
	return now.Sub(w.LastHeartbeat) > timeout
}

// ShardAssignment is the master's instruction to run one slice of a plan.
//
// PlanJSON carries a domexec.Plan already narrowed to this shard's slice
// (see execution.ApplyShard). It travels as JSON rather than as a typed field
// so the wire format stays decoupled from the domain struct — a worker running
// a slightly older image will simply ignore plan fields it does not know.
type ShardAssignment struct {
	RunID      string `json:"run_id"`
	ShardIndex int    `json:"shard_index"`
	ShardCount int    `json:"shard_count"`
	PlanJSON   []byte `json:"plan_json"`

	// StartedAt is the run's shared wall-clock origin. Every shard ramps from
	// this instant, not from the moment it happened to receive the assignment,
	// so the shards superimpose into one linear ramp instead of N staggered
	// ones. Dispatch latency then costs a little ramp accuracy rather than
	// smearing the load profile.
	StartedAt time.Time `json:"started_at"`

	// DeadlineSec bounds execution even if the master never speaks again.
	DeadlineSec int `json:"deadline_sec"`
}

// Digest is a worker's periodic progress report for its current shard.
// It carries aggregates, never raw samples: at 200k VUs the raw latency arrays
// would swamp the master's network and heap, which is precisely the resource
// the master needs to keep the UI responsive.
type Digest struct {
	WorkerID     string  `json:"worker_id"`
	RunID        string  `json:"run_id"`
	ShardIndex   int     `json:"shard_index"`
	ElapsedSec   int     `json:"elapsed_sec"`
	DurationSec  int     `json:"duration_sec"`
	Requests     int     `json:"requests"`
	Failures     int     `json:"failures"`
	VUCount      int     `json:"vu_count"`
	Pressure     float64 `json:"pressure"`
	SnapshotJSON []byte  `json:"snapshot_json"` // domexec.RunSnapshot, already aggregated
}

// ShardResult is the final per-shard outcome, sent once when a shard ends.
// ResultJSON is a domexec.Result including its raw latency arrays — needed
// exactly once, at merge time, so the merged run reports true percentiles
// rather than an average of per-shard percentiles.
type ShardResult struct {
	WorkerID   string `json:"worker_id"`
	RunID      string `json:"run_id"`
	ShardIndex int    `json:"shard_index"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
	ResultJSON []byte `json:"result_json"`
}

// RegisterRequest is a worker announcing itself at boot.
type RegisterRequest struct {
	WorkerID string `json:"worker_id"`
	Address  string `json:"address"`
	Hostname string `json:"hostname"`

	// What the worker is doing RIGHT NOW; empty when idle.
	//
	// A worker re-registers for two very different reasons, and the master
	// cannot tell them apart from a bare announcement:
	//
	//   * it restarted, and the shard it held is genuinely lost;
	//   * it is alive and still generating, but lost contact with the master
	//     for longer than the timeout — a rolling restart, or simply a
	//     saturated worker missing heartbeat deadlines.
	//
	// Treating the second case as the first fails a shard that is running
	// fine, and since a run needs every shard, that discards the whole run.
	// Observed on the x2.5 rung (run 588): a worker re-registered ~15 min in
	// with a container restart count of 0, and the master dropped all three
	// shards — the report said 0 requests for a run that had been generating
	// load the whole time.
	ActiveRunID      string `json:"active_run_id,omitempty"`
	ActiveShardIndex int    `json:"active_shard_index,omitempty"`
}

// RegisterResponse confirms registration and hands back the master's cadence
// so workers need no configuration of their own beyond MASTER_URL.
type RegisterResponse struct {
	Accepted         bool `json:"accepted"`
	HeartbeatSec     int  `json:"heartbeat_sec"`
	MasterTimeoutSec int  `json:"master_timeout_sec"`
}

// HeartbeatRequest doubles as the worker's liveness poll: it carries the
// worker's status and self-measurements up, and queued cancellations ride the
// response back down. Assignments do not travel this path — the master pushes
// those straight to the worker's internal API — but the poll is what keeps the
// registry honest about which pods are alive, and it is how a worker notices a
// master that restarted and must be re-registered with.
type HeartbeatRequest struct {
	WorkerID string  `json:"worker_id"`
	Status   string  `json:"status"`
	RunID    string  `json:"run_id,omitempty"`
	Pressure float64 `json:"pressure"`
	VUCount  int     `json:"vu_count"`
	Requests int     `json:"requests"`
	Failures int     `json:"failures"`
}

// HeartbeatResponse answers a poll.
//
// CancelRunID is how a user-initiated stop reaches the workers: the master has
// no open channel to them, so cancellation rides the next heartbeat.
type HeartbeatResponse struct {
	Known       bool   `json:"known"` // false => worker must re-register
	CancelRunID string `json:"cancel_run_id,omitempty"`
}
