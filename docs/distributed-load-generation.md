# Distributed Load Generation — Master/Worker Fleet

> **Status:** Design draft (2026-08-16, rev 3) — branch `feat/distributed-load-generation`.

## Why

Constant linear growth of WS + HTTP hits the ephemeral-port ceiling: one pod IP has
≈ 28 k ports (64 k with `ip_local_port_range=1024 65535`, a k8s-safe sysctl), and
each WS VU holds one port for the whole run. Horizontal distribution is the only
unbounded lever: **N pods ⇒ N × port space**.

Quick wins today (no code): the port-range sysctl above, a privileged initContainer
with `tcp_tw_reuse=1`, verify `RLIMIT_NOFILE` / `nf_conntrack`, and enable HTTP/2 if
the target supports it (makes HTTP port-neutral, freeing the whole budget for WS).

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
  silence they abort their shard and delete local stale data — short blips don't
  kill the run.
- Restarted master detects a run whose workers all stopped while it was down →
  marks the run dead and deletes its ClickHouse data.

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

### Configuration sketch (one fleet YAML: 1 master + X workers)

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

| Layer | Change |
|---|---|
| `domain/execution/plan.go` | Add `Shard { Index, Count, WorkerID }` to `Plan` (and `SubRun`). Protocol-agnostic. |
| `cmd/main/main.go` | `OPENLOAD_ROLE` switch: worker wires runner registry + internal API only. Same binary, two roles. |
| `delivery/http` (internal group) | Worker endpoints on the internal port: `register`, `heartbeat`, `StartShard`, digest push, `ShardResult`. |
| `delivery/http` AppInfoHandler | `/app-info` worker-fleet section: workers, heartbeats, per-worker load/status. |
| `application/analytics` | Master merges per-shard `Result`s via the existing `CreateHistory`; per-shard breakdown view. |
| `infrastructure/apimetrics` | `shard_id` / `worker_id` columns; collector otherwise unchanged. |
| `infrastructure/scheduler` | Scheduled runs hand plans to the shard planner instead of executing inline. |
| `internal/execution/autoscale` | Master samples CPU **and RAM** (cgroup metrics) and backs off at 95% of either. |
| `infrastructure/execution/{websocket,http}` | VU slice = shard share + `MaxConnsPerShard` guard; optional h2 toggle. |
| Frontend | `create_test` distribution panel (auto worker count); `analytics_run` per-shard grid; `app_info` worker table. |
| Deployment | Master Deployment (1) + worker Deployment (X) + ConfigMap + headless Service; sysctls; anti-affinity. |

Per-pod ceiling stays ≈64 k until the goroutine-per-VU WS runner is rewritten —
explicitly out of scope for this feature.

---

## Roadmap

- **Phase 0 (no code):** port-range sysctl + `tcp_tw_reuse` initContainer + pod
  limits; verify ~60 k WS/pod.
- **Phase 1 (small code):** `OPENLOAD_ROLE` switch + internal endpoints; apimetrics
  `shard_id`/`worker_id`; h2 option; port-budget guard.
- **Phase 2 (the feature):** `Plan.Shard` + planner, `StartShard`, digests,
  master-loss policy, dead-run reaping, `/app-info` workers, frontend panels.
  **Acceptance:** 200 k-WS ramp on 1 master + 4 workers → merged analytics,
  responsive UI; killing the master ends in a clean dead run + ClickHouse cleanup.
- **Phase 3 (optional):** HPA mid-run scaling, DaemonSet pinning, master HA.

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

1. Target scale — max WS and HTTP RPS at the end of the ramp?
2. Does the target support HTTP/2 (and TLS)?
3. How is OpenLoad deployed today, and which nodes can host the worker fleet?
4. Test through Service/Ingress or directly against pod IPs?
5. One logical merged run (incl. scheduled runs)? — assumed yes.
6. Expected ramp profiles / durations?
7. Defaults: `MASTER_LOAD_SHARE` 0.5, the 95% ceiling, heartbeat and
   `MASTER_TIMEOUT`, internal port?

