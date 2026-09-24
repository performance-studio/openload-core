# OpenLoad — Architecture

One page. Read this before the code, then read `openload_back/cmd/main/main.go`.

## What the product is

OpenLoad is a load-testing platform: you define a project, its services (HTTP or gRPC), a
scenario of routes with extractors/injections/validators, and run it at a chosen concurrency.
The platform generates the load, collects per-route metrics, and stores run history for
comparison over time.

## Two repositories

| Repository | Role |
|---|---|
| **openload-core** (this one) | The product: backend, contracts, deployment. |
| **openload-ui-reflex** | The web UI. A *replaceable consumer* of this API — not part of the product's internals. |

The only coupling between them is `BACKEND_URL` and the REST contract: 27 endpoints under
`/api/v1`, no auth, CORS `*`, and **no websocket between UI and backend** (live progress is HTTP
polling). That is narrow on purpose — swapping the UI is a change to one image reference in
`deployment/`, not a change to the backend.

## Four kinds of code

The backend is organised by *what a thing is*, not by which framework it uses. These are the four
kinds, and the rule is that dependencies only ever point one way:

```
core  →  (nothing)
app   →  core
adapters → core, platform
cmd   →  everything        ← the only place that wires things together
```

| Kind | Current path | What belongs here | Rule |
|---|---|---|---|
| **core** — the vocabulary | `openload_back/internal/domain/**` | Entities, sentinel errors, and **ports** (interfaces). | Imports nothing outside the standard library and other `core` packages. |
| **app** — the use cases | `openload_back/internal/application/**` | Orchestration: it knows the sequence of steps a business action takes, and nothing about how I/O happens. | Imports `core` only. **Never** imports `adapters`. |
| **adapters** — the implementations | `openload_back/internal/infrastructure/**`, `openload_back/internal/delivery/**` | Postgres/ClickHouse repositories, protocol runners, the fleet coordinator, the S3 archiver, the HTTP API, the scheduler. | May import `core` and `platform`. Never imports another adapter's internals. |
| **platform** — the shared kit | `openload_back/config/**`, `openload_back/pkg/**`, `openload_back/internal/database/**` | Config loading, logging setup, DB connection helpers, small utilities. | Used by adapters and `cmd`. |

`cmd/main/main.go` is the **composition root** and the product's table of contents: it is the only
file allowed to construct concrete implementations. That is what makes the rest swappable.

## The ports

A port is an interface in `core` that an adapter implements. This is the complete list — if you
can hold these in your head you understand the backend's seams:

| Port | Declared in | Implementations today |
|---|---|---|
| `Runner` — executes a plan for one protocol | `core/execution` (`runner.go`) | `adapters`: http, grpc, websocket, sequence, composite |
| `RunnerLookup` — resolves protocol → `Runner` | `core/execution` (`ports.go`) | `infrastructure/execution.Registry` |
| `RunController` — tracks live runs so they can be cancelled | `core/execution` (`ports.go`) | `infrastructure/execution.RunContextManager` |
| `ProgressSource` — reads live progress | `core/execution` (`ports.go`) | `infrastructure/execution.ProgressRegistry` |
| `SnapshotProvider` — one run's live state | `core/execution` (`snapshot.go`) | each runner, via the progress registry |
| `Repository` / `TimeSeriesRepository` — run records and history | `core/analytics` (`repository.go`) | postgres / clickhouse |
| `RunArchiver` — archival to object storage | `core/analytics` (`archiver.go`) | S3, and `NoopArchiver` when unconfigured |
| `Repository` — CRUD per resource | `core/{dataset,project,scheduled,sequence}/repository.go` | postgres |
| `ShardRepository` — per-shard records | `core/fleet` (`shard_record.go`) | postgres |
| `Coordinator` — spreads one run across workers | `core/fleet` (`coordinator.go`) | `infrastructure/fleet.Coordinator` |
| `RunHandle` — the master's view of a distributed run | `core/fleet` (`coordinator.go`) | `infrastructure/fleet` |

`RunArchiver` is the clearest example of the pattern working end to end: one interface, two
implementations, chosen at boot from whether S3 credentials are present.

## Where do I change X?

| I want to change… | Go to |
|---|---|
| a domain type, a port, an error | `openload_back/internal/domain/<concept>/` |
| the steps of a business action | `openload_back/internal/application/<concept>/` |
| how a protocol generates load | `openload_back/internal/infrastructure/execution/<protocol>/` |
| how records are stored | `openload_back/internal/infrastructure/persistence/` |
| how a run is spread across workers | `openload_back/internal/infrastructure/fleet/` |
| an HTTP endpoint or its request/response shape | `openload_back/internal/delivery/http/{router,handlers}/` |
| the API contract itself | `openload_back/internal/delivery/http/openapi/spec/openapi.yaml` |
| config or environment variables | `openload_back/config/config.go` |
| what is wired to what | `openload_back/cmd/main/main.go` |
| how anything is deployed | `deployment/` |

## How a run flows

```
POST /api/v1/runs
  → handlers.AnalyticsHandler.CreateRun
  → app/analytics.Usecase.CreateRun
      → core/analytics.Repository          (persist the run row: postgres)
      → core/execution.RunnerLookup        (pick a runner by plan kind)
      → core/execution.Runner.Execute      (generate load — http/grpc/ws/sequence/composite)
         └ or core/fleet.Coordinator.Distribute when a worker fleet is configured
      → core/analytics.TimeSeriesRepository (persist history: clickhouse)
  ← run id; the UI then polls GET /api/v1/runs/:id/progress
```

Two execution paths share one code path by design: with no fleet configured, `Coordinator` is nil
and the run executes in-process exactly as it did before the fleet existed. The distributed path
is the exception, not the default.

## Runtime topology

| | |
|---|---|
| Binaries | **one image, two roles** — master and worker, selected by `OPENLOAD_ROLE` |
| Public API | `:8182` (53 routes) |
| Fleet control plane | `:9090` (private; separate listener, no CORS/compression) |
| UI | `:8180` (its own repository) |
| Storage | PostgreSQL (runs, projects, schedules, shards, API telemetry), ClickHouse (time series), S3-compatible (archival) |

## Deliberate simplifications

- **No HTTP layer of its own for the fleet's internal API** — it is a private control plane on its
  own port, and it is intentionally **not** in the public OpenAPI spec. Documenting it is an open
  item: a UI author reading `openapi.yaml` cannot currently see `/runs/:id/shards`' data source.
- **No separate API module** — handlers sit next to the use cases they serve. Splitting them across
  repositories would mean one feature touches several repositories for no isolation gain.
- **In-process composition, not services.** `core`'s ports would allow turning the engine into a
  remote service, but nothing needs that yet. The fleet already is a service boundary.

## Known debts (in priority order)

1. **The tree is organised by layer, not by the four kinds.** `internal/domain`, `internal/application`,
   `internal/infrastructure`, `internal/delivery` say which *pattern* a package follows, not what the
   product does. Renaming the top level to `core/`, `app/`, `adapters/`, `platform/` is the single
   biggest legibility win available. A script for it lives in `scripts/`.
2. **The internal fleet API is undocumented.** Eight endpoints, no schema; the payload types are in
   `core/fleet/fleet.go` and `core/execution/snapshot.go`.
3. **`openload_back/` is a redundant directory level** — this repository *is* the backend. Folding it
   up to the root is part of step 1.
4. **Four overlapping compose files** (root `docker-compose.yaml`, `.override`, `.prod`,
   `deployment/docker-compose.yaml`). Collapsing them to one base plus explicit overrides is part of
   step 1.
5. **No Python/UI code here anymore**, but the UI's Pydantic models still mirror backend DTOs by hand.
   Generating them from `openapi.yaml` would remove the last drift risk.
