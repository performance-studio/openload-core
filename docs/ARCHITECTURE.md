# OpenLoad — Architecture

One page. Read this before the code, then read `cmd/openload/main.go`.

> Подробная версия на русском: [`architecture-ru.md`](architecture-ru.md) — архитектура, эксплуатация, что
> проверено вживую и какие долги остались.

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
polling). That is narrow on purpose — swapping the UI is one build context (`UI_CONTEXT`, which
defaults to the sibling checkout), not a change to the backend.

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
| **core** — the vocabulary | `core/**` | Entities, sentinel errors, and **ports** (interfaces). | Imports nothing outside the standard library and other `core` packages. |
| **app** — the use cases | `app/**` | Orchestration: it knows the sequence of steps a business action takes, and nothing about how I/O happens. | Imports `core` only. **Never** imports `adapters`. |
| **adapters** — the implementations | `adapters/**`, `adapters/**` | Postgres/ClickHouse repositories, protocol runners, the fleet coordinator, the S3 archiver, the HTTP API, the scheduler. | May import `core` and `platform`. Never imports another adapter's internals. |
| **platform** — the shared kit | `platform/config/**`, `platform/**`, `platform/database/**` | Config loading, logging setup, DB connection helpers, small utilities. | Used by adapters and `cmd`. |

`cmd/openload/main.go` is the **composition root** and the product's table of contents: it is the only
file allowed to construct concrete implementations. That is what makes the rest swappable.

Two directories sit outside the four kinds, and both are load-bearing. `cmd/openload/` is the
composition root. `tools/checks/` is the alarm system: one Go program that checks the rules in the
table above, run as `go run ./tools/checks`, `./scripts/verify.sh`, `scripts/verify.ps1` or
`make verify`. It imports nothing from this module, so it can still tell you what is wrong when the
tree itself is broken.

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
| a domain type, a port, an error | `core/<concept>/` |
| the steps of a business action | `app/<concept>/` |
| how a protocol generates load | `adapters/execution/<protocol>/` |
| how records are stored | `adapters/persistence/` |
| how a run is spread across workers | `adapters/fleet/` |
| an HTTP endpoint or its request/response shape | `adapters/http/{router,handlers}/` |
| the API contract itself | `adapters/http/openapi/spec/openapi.yaml` |
| config or environment variables | `platform/config/config.go` |
| what is wired to what | `cmd/openload/main.go` |
| the architecture rules themselves | `tools/checks/` |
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

- **No HTTP layer of its own for the fleet's internal API** - it is a private control plane on its
  own port, and it is intentionally **not** in the public OpenAPI spec: a UI author should not be
  able to call it. It is documented separately, in `docs/fleet-api.md`.
- **No separate API module** — handlers sit next to the use cases they serve. Splitting them across
  repositories would mean one feature touches several repositories for no isolation gain.
- **In-process composition, not services.** `core`'s ports would allow turning the engine into a
  remote service, but nothing needs that yet. The fleet already is a service boundary.

## Known debts (in priority order)

1. **Four overlapping compose files** (root `docker-compose.yaml`, `.override`, `.prod`,
   `deployment/docker-compose.yaml`). Collapsing them to one base plus explicit overrides is part of
   settling this.
2. **The UI's Pydantic models still mirror backend DTOs by hand.** Generating them from
   `openapi.yaml` would remove the last drift risk between the two repositories, but generation is
   blocked on the spec rather than on tooling: only 5 of the 51 operations name a response schema, so
   a generator would emit almost nothing. Enrich the responses first - a schema under
   `components/schemas`, then a `$ref` instead of the bare `type: object`.
3. **`internal/` visibility is gone.** The Go tree is no longer under an `internal/` directory, so Go
   no longer stops other modules from importing these packages. Irrelevant while this is an application
   module; it matters if any of it is ever published as a library.
4. **The fleet control plane has no authentication.** See `docs/fleet-api.md` - the deployment must
   keep it on a private network until that changes.
5. **The k8s UI container builds itself at pod start, duplicating the UI repository's `Dockerfile`.**
   `deployment/kubectl-deploy.yaml` clones `openload-ui-reflex` over SSH, installs pip packages,
   downloads bun and runs `reflex init`/`compile` before starting - which is the same recipe as that
   repository's `Dockerfile`, written a second time. Two definitions of how the UI is built will drift,
   and every pod start pays for the build. With no image published, removing the duplication means
   either a cluster-side build once (BuildKit/kaniko) instead of per pod, or revisiting publishing.
   That container also disables TLS verification (`GIT_SSL_NO_VERIFY`, `http.sslVerify false`) to get
   through its clone and install.

6. **The bundled object store has no pullable image.** `docker-compose.yaml` keeps a MinIO service for
   local archival testing, but MinIO retired its registry images: `docker.io/minio/minio` no longer
   exists, `quay.io/minio/minio` answers 401 to anonymous pulls, and `bitnami/minio` has gone the same
   way. The image is a variable (`MINIO_IMAGE`) so a mirror is one line, but the real choice is whether
   to keep bundling an object store at all or point `S3_ENDPOINT` at one the operator runs -
   `scality/s3server` and `dxflrs/garage` both resolve today if a replacement is wanted.

7. **The projects and services list endpoints answer with two shapes.** Without a `page` query
   parameter they return a bare array; with one, a paginated object. Both are documented (the spec
   uses `oneOf`), and both have real callers - the UI's dropdowns take the array, its tables take the
   page - but a client has to handle two shapes for one operation, and a generator produces a union
   type. Normalising it would break the bare-array callers, so it is recorded rather than changed.

Settled, for the record: the tree was renamed to `core/` / `app/` / `adapters/` / `platform/`, and the
Go module now sits at the repository root; the k8s manifests build from the new repositories; the
internal fleet API is documented in `docs/fleet-api.md`; the stale tracked binary and the duplicate
`.gitignore` are deleted; and `AGENTS.md` is tracked rather than gitignored.
