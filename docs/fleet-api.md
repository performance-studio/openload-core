# Fleet control-plane API

The master/worker protocol is a **private control plane**. It is served by a
second Fiber app on its own listener, never on the public port:

| | Listener | Serves | Default when |
|---|---|---|---|
| Master | `OPENLOAD_INTERNAL_ADDR` | registration, heartbeats, digests, results, fleet view | **off** (empty) |
| Worker | `OPENLOAD_INTERNAL_ADDR` | shard start/cancel, status | `:9090` |

`OPENLOAD_ROLE` selects the role (`master`, the default, or `worker`). A lone
master with no internal address behaves exactly as it did before the fleet
existed — coordination is opt-in, which is why the master's default is off and
the worker's is on (a worker with no listener could never be reached).

Everything below is JSON. Both listeners set a **64 MB** body limit, because a
shard plan carries every route of a composite scenario. Response bodies read by
the peer client are capped at **1 MiB** (`maxInternalResponseBytes`): fleet
responses are small control messages, and reading one unbounded would hand a
peer an OOM lever.

> **Not in `openapi.yaml` on purpose.** That document describes the API the UI
> consumes. This one is a private protocol between processes in the same
> deployment, so it is versioned and shipped with them. Keep it that way: the
> internal listener must never be published through an Ingress.

## Authentication

Every fleet endpoint except `/health` requires `Authorization: Bearer <OPENLOAD_FLEET_TOKEN>`.
The master and worker must use the same token. Fleet startup fails when the token is empty.
The token must come from the deployment secret store. Keep the listener on a private network.

## Wire format notes

Three fields are `[]byte` in Go, so **they are base64 strings in JSON**, not
nested objects:

| Field | Contains |
|---|---|
| `plan_json` | a `execution.Plan`, already narrowed to this shard's slice |
| `snapshot_json` | a `execution.RunSnapshot`, already aggregated |
| `result_json` | a `execution.Result`, including its raw latency arrays |

They travel as opaque JSON rather than typed fields deliberately: a worker
running a slightly older image ignores plan fields it does not know, instead of
failing to decode the message.

## Endpoints on the master

### `POST /internal/v1/register`

A worker announcing itself at boot, and after losing contact with a master
that restarted.

```json
{
  "worker_id": "worker-0",
  "address": "http://10.1.2.3:9090",
  "hostname": "openload-worker-0",
  "active_run_id": "run_abc",
  "active_shard_index": 1
}
```

`active_run_id` is what the worker is doing *right now*, and it is the whole
reason this endpoint is not a bare announcement. A worker re-registers for two
different reasons and the master cannot tell them apart otherwise:

- it **restarted**, and the shard it held is genuinely lost;
- it is **alive and still generating**, but lost contact with the master for
  longer than `MASTER_TIMEOUT` — a rolling restart, or a saturated worker
  missing heartbeat deadlines.

Treating the second as the first fails a shard that is running fine, and since
a run needs every shard, that discards the whole run.

Response `200`:

```json
{ "accepted": true, "heartbeat_sec": 2, "master_timeout_sec": 30 }
```

The cadence is handed back so a worker needs no configuration of its own beyond
`MASTER_URL`. `400` if `worker_id` or `address` is missing.

### `POST /internal/v1/heartbeat`

Liveness **and** the work poll. Status and self-measurements ride up;
queued cancellations ride back down.

```json
{
  "worker_id": "worker-0", "status": "busy", "run_id": "run_abc",
  "pressure": 0.62, "vu_count": 800, "requests": 120345, "failures": 3
}
```

Response `200`:

```json
{ "known": true, "cancel_run_id": "run_abc" }
```

`known: false` means the master restarted and lost its in-memory registry. The
worker's correct response is to **re-register**, not to treat this as an error
and start its abort clock. This is why an unknown worker gets `200` and not
`404`.

Assignments do **not** travel this path — the master pushes those straight to
the worker (below). The poll exists to keep the registry honest about which pods
are alive, and it is how cancellation reaches a worker the master has no open
channel to.

### `POST /internal/v1/digest`

Periodic progress aggregates for the shard this worker is running. Carries
aggregates, never raw samples: at 200k VUs the raw latency arrays would swamp
the master's network and heap — the exact resource the master needs to keep the
UI responsive.

```json
{
  "worker_id": "worker-0", "run_id": "run_abc", "shard_index": 1,
  "elapsed_sec": 42, "duration_sec": 300, "requests": 120345,
  "failures": 3, "vu_count": 800, "pressure": 0.62,
  "snapshot_json": "<base64 RunSnapshot>"
}
```

- `204 No Content` — accepted.
- `202 Accepted` — the run is no longer tracked. This is a straggler from a run
  that already ended, acknowledged rather than rejected so the worker does not
  retry something that can never land.

### `POST /internal/v1/result`

The final per-shard outcome, sent once when a shard ends. `result_json` carries
the raw latency arrays, which are needed exactly once, at merge time, so the
merged run reports true percentiles instead of an average of per-shard
percentiles.

```json
{
  "worker_id": "worker-0", "run_id": "run_abc", "shard_index": 1,
  "status": "completed", "error": "", "result_json": "<base64 Result>"
}
```

- `204 No Content` — accepted.
- `404` — the run is no longer tracked. Unlike a digest, this **is** an error
  the worker must see: it retries this message precisely because losing it would
  leave the master waiting, so it has to be able to tell "not delivered" from
  "delivered but no longer wanted".

`status` is one of `completed`, `failed`, `aborted` (the worker gave up because
the master went silent).

### `GET /internal/v1/fleet`

The current fleet, for `/api/v1/app-info` and for debugging a deployment by
hand.

```json
{
  "workers": [
    { "id": "worker-0", "address": "http://10.1.2.3:9090", "hostname": "openload-worker-0",
      "status": "busy", "run_id": "run_abc", "shard_index": 1,
      "pressure": 0.62, "vu_count": 800, "requests": 120345, "failures": 3,
      "registered_at": "2026-01-01T00:00:00Z", "last_heartbeat": "2026-01-01T00:02:11Z" }
  ],
  "live": 3, "busy": 2,
  "active_runs": ["run_abc"],
  "master_pressure": 0.41
}
```

### `GET /health`

Plain-text `ok`. Answers on both listeners and is what the k8s probes hit.

## Endpoints on the worker

A worker serves **nothing else** — no UI, no analytics API, no database. That is
the point of the role split: a worker is a load generator with a mailbox.

### `POST /internal/v1/shards/start`

The master's instruction to run one slice of a plan. Pushed directly rather than
waiting for the next heartbeat, because the poll interval would otherwise become
ramp-start skew between shards.

```json
{
  "run_id": "run_abc", "shard_index": 1, "shard_count": 4,
  "plan_json": "<base64 Plan>", "started_at": "2026-01-01T00:00:00Z",
  "deadline_sec": 330
}
```

`started_at` is the run's shared wall-clock origin. Every shard ramps from this
instant, not from the moment it happened to receive the assignment, so the
shards superimpose into one linear ramp instead of N staggered ones. Dispatch
latency then costs a little ramp accuracy rather than smearing the load profile.

`deadline_sec` bounds execution even if the master never speaks again. It is the
run duration plus a 30-second grace period. The runner stops itself when the
duration ends; the grace lets requests in flight finish and the result reach the
master. A shard that hits the deadline reports `aborted`, and the master records
the run `FAILED`.

- `202 Accepted` — the shard is running. **Not** `200`: execution is
  asynchronous, and the master must not block its dispatch loop on a shard that
  runs for ten minutes.
- `400` — `run_id` or `plan_json` missing.
- `409 Conflict` — this worker is already running a different shard. The master
  needs "refused" told apart from "accepted" so it can fail the shard now rather
  than wait out the run deadline for a result nobody is producing.

### `POST /internal/v1/shards/cancel`

```json
{ "run_id": "run_abc" }
```

Always `204 No Content`, whether or not a shard was running — the master has no
way to know which worker holds what after its own restart, and a cancel that
fails is worse than one that does nothing.

Cancellation reaches a worker by **two** paths, and both are needed:

| Path | Covers |
|---|---|
| this endpoint | the master knows which worker holds the shard, and wants it stopped now |
| `cancel_run_id` on the heartbeat response | the master is not currently tracking that shard (a worker that re-registered, say) but the run must still stop |

### `GET /internal/v1/status`

```json
{ "worker_id": "worker-0", "busy": true, "run_id": "run_abc" }
```

## Lifecycle

```mermaid
sequenceDiagram
    autonumber
    participant W as Worker
    participant M as Master

    W->>M: POST /internal/v1/register
    M-->>W: 200 accepted + heartbeat_sec + master_timeout_sec

    loop every heartbeat_sec
        W->>M: POST /internal/v1/heartbeat (status, pressure, vu_count)
        M-->>W: 200 known + optional cancel_run_id
    end

    Note over M: a run is distributed
    M->>W: POST /internal/v1/shards/start
    W-->>M: 202 Accepted (or 409 if already busy)

    loop while the shard runs
        W->>M: POST /internal/v1/digest (aggregates only)
        M-->>W: 204 No Content (202 if the run already ended)
    end

    W->>M: POST /internal/v1/result (raw latency arrays, sent once)
    M-->>W: 204 No Content
```

Two facts make the master recoverable. Worker membership is deliberately
in-memory only — workers re-register, so persisting it would only create a way
for the database to disagree with reality. Shard *assignments* are the
exception, and are persisted as `shard_records`: they are the one fact a
restarted master cannot rediscover, because the workers holding them abort
themselves after `MASTER_TIMEOUT` and never report. Without that record the
master comes back with no idea the run was ever distributed, and the run's row
sits at `RUNNING` forever with orphaned ClickHouse rows behind it.

## Transport security

Every fleet endpoint except `/health` requires the shared bearer token. The listener still has no
TLS of its own. `OPENLOAD_INTERNAL_ADDR` must bind to a private network and must never be published
through an Ingress or a Service of type `LoadBalancer`.

A private network limits token exposure and unauthorized access. Use a trusted service mesh or add
TLS before spanning an untrusted network.
