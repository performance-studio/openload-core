package fleet

import "time"

// ShardRecord is the durable trace of one dispatched shard.
//
// Everything else about the fleet is deliberately in-memory: worker membership
// re-establishes itself because workers re-register, so persisting it would only
// create a way for the database to disagree with reality.
//
// Shard *assignments* are the exception. They are the one fact a restarted
// master cannot rediscover: the workers holding them abort themselves after
// MASTER_TIMEOUT and never report, so without a record the master comes back
// with no idea that a run was ever distributed — and the run's row sits at
// RUNNING forever, with orphaned ClickHouse rows behind it.
type ShardRecord struct {
	ID           uint      `gorm:"primaryKey" json:"-"`
	RunID        string    `gorm:"size:255;index:idx_shard_records_run_id" json:"run_id"`
	ShardIndex   int       `json:"shard_index"`
	ShardCount   int       `json:"shard_count"`
	WorkerID     string    `gorm:"size:255" json:"worker_id"`
	Status       string    `gorm:"size:32;index:idx_shard_records_status" json:"status"`
	DispatchedAt time.Time `json:"dispatched_at"`
	// DeadlineAt is when this shard must be finished by. A restarted master
	// uses it to tell a run that is still legitimately in flight (some other
	// process may own it) from one that is certainly abandoned.
	DeadlineAt time.Time `json:"deadline_at"`
	UpdatedAt  time.Time `json:"updated_at"`

	// --- per-shard outcome, filled in when the shard reports ---------------
	//
	// This is the attribution the merged run deliberately destroys. Merging
	// unions every shard's samples and recomputes true percentiles, which is
	// right for the run as a whole but leaves no way to ask afterwards "which
	// pod was slow" — precisely the question you have when one shard drags the
	// run. A handful of summary numbers per shard answers it for a few rows
	// per run, rather than multiplying every route and every second by the
	// shard count.
	Requests int     `json:"requests"`
	Failures int     `json:"failures"`
	P50MS    float64 `json:"p50_ms"`
	P95MS    float64 `json:"p95_ms"`
	P99MS    float64 `json:"p99_ms"`
	// Error is the shard's failure reason, empty when it completed.
	Error string `gorm:"size:1024" json:"error,omitempty"`
}

// IsMaster reports whether this record describes the master's own shard.
// The master has no worker ID — it is not a fleet member, it is the fleet.
func (s ShardRecord) IsMaster() bool { return s.WorkerID == "" }

func (ShardRecord) TableName() string { return "shard_records" }

// ShardOutcome is what a finished shard reports about itself.
type ShardOutcome struct {
	Status   string
	Requests int
	Failures int
	P50MS    float64
	P95MS    float64
	P99MS    float64
	Error    string
}

// ShardRepository persists shard assignments so orphaned distributed runs can be
// reaped after a master restart.
type ShardRepository interface {
	// RecordShard stores or updates a dispatched shard.
	RecordShard(rec ShardRecord) error
	// MarkShardStatus updates one shard's terminal status.
	MarkShardStatus(runID string, shardIndex int, status string) error
	// RecordShardOutcome stores a finished shard's status and summary metrics.
	RecordShardOutcome(runID string, shardIndex int, outcome ShardOutcome) error
	// UnfinishedRunIDs returns run IDs with at least one shard still marked
	// running whose deadline has passed.
	UnfinishedRunIDs(now time.Time) ([]string, error)
	// DeleteShards drops every record for a run.
	DeleteShards(runID string) error
	// ShardsForRun returns the recorded shards of a run, for diagnostics.
	ShardsForRun(runID string) ([]ShardRecord, error)
}
