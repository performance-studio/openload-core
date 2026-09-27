# Distributed Load Generation — Master/Worker Fleet

> **Status:** Implemented (2026-08-16, rev 5) — branch `feat/distributed-load-generation`.
> Phases 0–2 complete, including the frontend. Phase 3 optional/unstarted.
>
> ✅ **Deployed and validated** on sputnik-load-testing, 2026-08-16.
> 1 master (coordinator-only, 3 cores) + 3 workers (3 cores each).
>
> | | single pod | fleet (3 workers) |
> |---|---|---|
> | max N, clean | **1.35** | **2.0** |
> | x1.5 | 37 551–64 966 failures | **0** failures / 1 000 677 requests |
> | x2.0 | never reached | **completed, 111/111 SLA, 57 failures (0.005%)** |
> | ports per pod at x1.5 | 100% (exhausted) | 40% |
> | ports per pod at x2.0 | — | 54% |

## Why

Constant linear growth of WS + HTTP hits the ephemeral-port ceiling: one pod IP has
≈ 28 k ports (64 k with `ip_local_port_range=1024 65535`, a k8s-safe sysctl), and
each WS VU holds one port for the whole run. Horizontal distribution is the only
unbounded lever: **N pods ⇒ N × port space**.

Quick wins today (no code): the port-range sysctl above, a privileged initContainer
with `tcp_tw_reuse=1`, verify `RLIMIT_NOFILE` / `nf_conntrack`, and enable HTTP/2 if
the target supports it (makes HTTP port-neutral, freeing the whole budget for WS).

### The ceiling is ports, measured (run 579, 2026-08-16)

An earlier revision of this doc claimed the generator was CPU-bound and that the
fleet therefore would not help. That was inferred from `kubectl top` alone and
is **wrong**. Profiled properly:

| signal | measurement | reading |
|---|---|---|
| ephemeral ports | peak **63 518 of 63 488** (`2048 65535`) | **100% — exhausted** |
| CPU, average | 2.73 cores of a 9-core limit | 30% — not the constraint |
| CPU, composition | `net.(*netFD).connect` = **93%** of samples | the CPU burn *is* the port scan |
| CFS throttling | 26.9% of periods, bursty | downstream of the connect storms |

The port timeline pins at 100% from t≈510s and stays there. TIME_WAIT is the
dominant consumer — up to **54 000 of the 63 500** — because every socket
rotation (`conn_lifetime_s` 81 s) leaves a port unusable for `tcp_fin_timeout`
60 s. So the binding resource is *connection churn*, not concurrent sockets.

High CPU was the symptom: with the range exhausted, every `connect()` scans it
for a free port, which is why 93% of cycles sit in one syscall while real
WebSocket work is ~6%.

⚠️ `tcp_tw_reuse` is **2** on the stand, which means "loopback only" — it is
*not* recycling TIME_WAIT for outbound traffic to the target. Setting it to `1`
is the single cheapest lever available and could reclaim most of those 54 000
ports. It is an unsafe sysctl in Kubernetes (needs kubelet
`--allowed-unsafe-sysctls` or a privileged initContainer), which is why the
fleet — N pods × 63 488 ports, no privileges — is the portable answer.

---

## Architecture: master + worker fleet

- **Master (1 pod)** — today's process plus orchestration: UI API, scheduler, run
  state, in-memory `ProgressRegistry` (stays exactly where it is).
  - **Only DB writer** — workers never touch Postgres/ClickHouse.
  - Runs a **dynamic load share ≤ 50%** (`MASTER_LOAD_SHARE`), backed down by the
    existing `autoscale` AIMD when **CPU or RAM hits 95%** of its own limits, so
    the API stays responsive.
  - Plans shards, dispatches `StartShard`, merges per-shard `Result`s via the
    existing `CreateHistory` path, expires dead workers, reaps dead runs.
- **Worker (X pods)** — same binary, `OPENLOAD_ROLE=worker`: runner registry +
  internal API only. Auto-registers at boot (scaling = change `replicas`, apply),
  runs its VU slice, streams per-second digests + the final `Result`.
- **Sharding is plan-level** — HTTP, gRPC, WS, composite all work unchanged; each
  shard ramps its slice from the shared `started_at`, so the combined traffic is
  the exact requested linear ramp.

### Topology

```mermaid
flowchart LR
    UI["UI (Reflex)"] --> MA["Master pod<br/>public API · run state · orchestration"]
    MA --> PG[("Postgres<br/>runs · progress")]
    MA --> CH[("ClickHouse<br/>merged history")]
    MA -- "shard plans · heartbeats" --> W1["Worker 1<br/>shard 0"]
    MA --> WX["Worker X<br/>shard X-1"]
    MA -. "capped own shard" .-> TGT["Target app"]
    W1 --> TGT
    WX --> TGT
    W1 -- "per-second digest + result" --> MA
    WX -- "per-second digest + result" --> MA
```

### Master loss policy

- Workers keep generating and **polling** the master. After `MASTER_TIMEOUT` of
  silence they abort their shard and drop local state — short blips don't kill
  the run.
- A restarted master answers unknown heartbeats with `Known: false`, and the
  worker re-registers rather than heartbeating into a void.
- A restarted master reaps runs it no longer remembers: shard assignments are
  persisted to `shard_records`, and at boot any run with a shard still marked
  running **past its deadline** is marked FAILED and its ClickHouse data
  dropped. The deadline filter is the safety catch — a run still inside its
  deadline may legitimately be in flight, and reaping it would kill a healthy
  run that merely outlived a restart.
- The run row is marked FAILED rather than deleted: someone launched it and
  deserves to see that it died, not to find it silently missing.

### Worker loss policy

Not in the original draft, and it turned out to matter more than master loss:
without it the master waits for a result that can never arrive, right up to the
run deadline. A worker silent past `MASTER_TIMEOUT` is marked lost, its shard is
recorded as failed, and the run is unblocked immediately and reported failed —
because a run that generated three quarters of its requested load is not a
passing run at the requested load.

### Failure flow: master loss and recovery

```mermaid
sequenceDiagram
    participant MA as Master pod
    participant W as Worker
    participant DB as Postgres + ClickHouse

    Note over MA,W: master dies (pod evicted / crash)
    W->>MA: heartbeat / digest (poll)
    W->>MA: retry polls … no response
    Note over W: MASTER_TIMEOUT elapsed
    W->>W: abort shard, delete local stale data
    Note over MA: k8s restarts master
    MA->>DB: detect run: all workers stopped while down
    MA->>DB: mark run dead + delete ClickHouse run data
    MA-->>W: ready again (workers re-register)
```

### Deployment (as shipped)

Live manifests: `deployment/kubectl-fleet.yaml` (workers + fleet ConfigMap +
internal Service), applied alongside the existing `deployment/kubectl-deploy.yaml`
which stays the master. Local: `deployment/fleet.yaml` adds an `openload-worker`
service to the base compose stack.

```bash
kubectl -n sputnik-load-testing apply -f deployment/kubectl-fleet.yaml
kubectl -n sputnik-load-testing scale deploy/openload-worker --replicas=8
curl .../api/v1/app-info | jq .fleet     # confirm the fleet assembled

docker compose -f docker-compose.yaml -f deployment/fleet.yaml up -d --scale openload-worker=4
```

**The fleet is opt-in.** A master with no `OPENLOAD_INTERNAL_ADDR` runs every
plan in-process exactly as before; a master with the listener but no workers is
a fleet of one and behaves identically. Nothing about an existing single-pod
deployment changes until workers are added.

### Concurrency: one run at a time per fleet

A second run started while the fleet is busy is **refused** (`ErrNoCapacity`),
not silently run on the master. The distinction the planner makes is between
"no workers registered" (a lone-master deployment — run it in-process, as
before the fleet) and "workers exist but all busy" (refuse). Without it, a
second concurrent run would put 100% of its load on a pod sized for a quarter
of it, breaking the share cap invisibly.

### Configuration sketch (original design draft, superseded by the files above)

```yaml
# openload-fleet.yaml
kind: ConfigMap
apiVersion: v1
metadata: { name: openload-cfg }
data:
  OPENLOAD_ROLE: master              # worker pods override this in their Deployment
  OPENLOAD_INTERNAL_ADDR: ":9090"
  MASTER_LOAD_SHARE: "0.5"           # master takes at most 50% of the load
  MASTER_PRESSURE_CEILING: "0.95"    # never exceed 95% of own CPU or RAM
  MASTER_TIMEOUT_SECONDS: "30"       # workers keep polling; abort after this silence
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: openload-master }
spec:
  replicas: 1                  # exactly one — the API and state owner
  template:
    spec:
      securityContext:
        sysctls:
          - name: net.ipv4.ip_local_port_range
            value: "1024 65535"
      containers:
        - name: master
          image: openload-backend
          envFrom: [{ configMapRef: { name: openload-cfg } }]
          resources:
            requests: { cpu: "1", memory: "1Gi" }
            limits: { cpu: "2", memory: "2Gi" }
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: openload-worker }
spec:
  replicas: 4                  # X — fleet scaling = change this one line + apply
  template:
    spec:
      securityContext:
        sysctls:
          - name: net.ipv4.ip_local_port_range
            value: "1024 65535"
      containers:
        - name: worker
          image: openload-backend
          env:
            - { name: OPENLOAD_ROLE, value: worker }
            - { name: MASTER_URL, value: "http://openload-master:9090" }
```

Local dev uses the same topology: `docker compose up openload` +
`docker compose up --scale worker=4 worker`. Fleet scaling is always a one-line
change (k8s `replicas` or compose `--scale`) because workers auto-register at boot
— no per-pod configuration.

### Capacity

`connsPerPod ≈ 58 k` (64 512 ports × 0.9 safety), `M ≤ 0.5·C`,
`X = ⌈(C − M) / 58 k⌉`. Example: 200 k WS → master 100 k + 2–3 workers. HTTP needs
extra workers only if it cannot use h2/pooling.

---

## Codebase mapping

| Layer | Change | Status |
|---|---|---|
| `domain/execution/shard.go` | `Shard{Index,Count,WorkerID}` on `Plan`; `ApplyShard` divides every load dimension (top level + per sub-run); `MaxShardsFor`; hook ownership. | done |
| `domain/fleet/` | Worker, ShardAssignment, Digest, ShardResult, register/heartbeat messages, sentinel errors. | done |
| `config/config.go` | `OPENLOAD_ROLE`, `OPENLOAD_INTERNAL_ADDR`, `MASTER_URL`, load share, pressure ceiling, timeouts. | done |
| `cmd/main/{main,worker}.go` | Role switch. A worker builds the runner registry and its listener — no DB, no scheduler, no public API. | done |
| `infrastructure/fleet/` | Registry, planner, coordinator, agent, HTTP transport, result/snapshot merge. | done |
| `delivery/http/internal_server.go` | Separate Fiber app per role on the internal port. No CORS/compression/cache — the response cache would serve a stale heartbeat. | done |
| `delivery/http/handlers/{fleet,worker}.go` | `register`, `heartbeat`, digest, result (master); `StartShard`, `CancelShard`, status (worker). | done |
| `delivery/http` AppInfoHandler | `/app-info` → `.fleet`: workers, heartbeat age, per-worker load/pressure/status. | done |
| `application/analytics` | `execute()` distributes when a coordinator is wired; merged live progress; cancel propagates to workers. | done |
| `infrastructure/execution/autoscale` | `CPUSampler` (cgroup v1/v2) + `CombinedSampler`; master backs off at 95% of CPU **or** RAM. | done |
| `infrastructure/scheduler` | Untouched — scheduled runs already route through `executeRun`, so they distribute for free. | n/a |
| `infrastructure/execution/{websocket,http}` | Untouched — sharding is plan-level by design. | n/a |
| `domain/fleet/shard_record.go` + `postgres/shard_repo.go` | Persisted shard assignments and per-shard outcomes; boot-time reaping of orphaned runs. | done |
| `GET /runs/{id}/shards` | Per-shard breakdown API. | done |
| `infrastructure/apimetrics` | `shard_id` / `worker_id` columns. | **superseded** — see Per-shard analytics |
| Frontend | `app_info` worker table, `analytics_run` shard grid. | done |
| Frontend | `create_test` distribution panel. | **not done** |
| Deployment | `deployment/kubectl-fleet.yaml` + compose `openload-worker`; sysctls; anti-affinity. | done |

Per-pod ceiling stays ≈64 k until the goroutine-per-VU WS runner is rewritten —
explicitly out of scope for this feature.

---

## Roadmap

- **Phase 0 — partly done.** Port-range sysctl on master and workers, pod
  limits. ⚠️ `tcp_tw_reuse` was skipped on the reasoning that "the widened
  range already covers the measured ceiling" — run 579 disproves that: the
  range is exhausted 100%, and `tcp_tw_reuse=2` (loopback only) is leaving
  ~54 000 TIME_WAIT ports unrecyclable. Worth doing, needs an unsafe-sysctl
  allowlist.
- **Phase 1 — done.** `OPENLOAD_ROLE` switch, internal endpoints, CPU sampler.
  (The h2 toggle is **not** done — see Not built below.)
- **Phase 2 — done.** `Plan.Shard` + planner, `StartShard`, digests,
  master-loss policy, worker-loss reaping, restart reaping via persisted shard
  records, `/app-info` fleet section, per-shard analytics, frontend panels.
- **Phase 3 — not started.** HPA mid-run scaling, DaemonSet pinning, master HA.

### Per-shard analytics

`GET /api/v1/runs/{run_id}/shards` returns the per-shard breakdown — which
shard ran where, how much it generated, its p50/p95/p99 and its failure reason.
`{"distributed": false, "shards": []}` for a single-process run.

This deliberately does **not** live in `apimetrics`, despite the draft's
mapping row saying so: that table logs calls to OpenLoad's *own* API (the UI's
traffic), where a `shard_id` would always be empty because workers never call
it. The attribution that matters belongs to the run, so it lives on
`shard_records` alongside the assignment.

Why it needs storing at all: the merge unions every shard's raw samples and
recomputes true run percentiles. That is correct, and it erases the answer to
"which pod dragged it" — the question you have precisely when one shard lags.

### Not built (deliberate, needs a decision)

- **`create_test` distribution panel.** The run page and app dashboard both
  show the fleet; choosing shard counts up front is a different feature and
  the planner sizes itself automatically today.
- **HTTP/2 toggle.** Depends on open question 2 (does the target support h2),
  which is unanswered.

## What was measured, not assumed

Two things in this design were verified against the implementation rather than
reasoned about:

- **Load conservation.** `PlanShards` + `ApplyShard` are property-tested to sum
  back to exactly the requested load for every fleet size and every load value —
  a run asked for 25 000 connections dials 25 000, not 24 999 or 25 004.
- **Merged percentiles.** Shard results carry raw latency samples and the merge
  recomputes from their union. Averaging per-shard percentiles was rejected: the
  mean of four p99s is not the p99 of the union, and the error is largest
  exactly when one pod is overloaded — the case you most need to see.

A deadlock was found by the end-to-end test and fixed: the digest streamer keyed
its exit off the shard context, which outlives a normally-finished shard, so
results were held back until the run deadline instead of being reported in
seconds.

---

## Risks

| Risk | Mitigation |
|---|---|
| Master dies mid-run | Poll timeout → workers abort + local cleanup; restarted master reaps the run (dead + ClickHouse cleanup) |
| Master CPU/RAM starvation | Dynamic share ≤ 50%, AIMD back-off at 95%, pod limits |
| Metrics volume on master | Digests are per-second aggregates; workers never touch the DBs |
| Ramp skew across shards | All shards derive from `run.started_at` |
| Node contention / conntrack | Anti-affinity; pod-IP dialing or raised `nf_conntrack_max` |

---

## Open questions

Answered by building it:

5. **One logical merged run?** Yes, implemented that way. Scheduled runs go
   through the same `executeRun` path and distribute identically.
7. **Defaults.** Shipped as `MASTER_LOAD_SHARE=0.5`,
   `MASTER_PRESSURE_CEILING=0.95`, `MASTER_TIMEOUT_SECONDS=30`,
   `WORKER_HEARTBEAT_SECONDS=2`, internal port `9090`. All overridable via the
   `openload-fleet-config` ConfigMap. A heartbeat >= the timeout is clamped
   rather than rejected — that combination would declare every worker lost
   between two beats.

Still open, and they gate the next step:

1. **Target scale — max WS and HTTP RPS at the end of the ramp?** Determines
   the worker replica count. Current evidence from the chats-api ladder: one
   generator pod saturates at ~9 000m CPU driving ~33 000 sockets, so ~4
   workers per 100 k sockets.
2. **Does the target support HTTP/2 (and TLS)?** Blocks the h2 toggle, which
   would make HTTP port-neutral and free the whole port budget for WebSocket.
3. **Which nodes can host the worker fleet?** The manifest uses soft
   anti-affinity; if generator nodes are a fixed pool it should become a
   `nodeSelector`, since node hardware varies enough to skew shards by ~2×.
4. **Test through Service/Ingress or directly against pod IPs?** Through a
   Service, every shard's traffic is NAT'd by the same conntrack table, which
   can reimpose a shared ceiling the fleet exists to escape.
6. **Expected ramp profiles / durations?** Ramp handling is implemented
   (all shards ramp their slice over the full window from a shared
   `started_at`), but nothing has been validated against a real long ramp.

