# OpenLoad

[English](README.md) | [Русский](README.ru.md)

A full-stack load-testing analytics platform that helps teams measure, visualize, and optimize API performance under load.

## What is OpenLoad?

OpenLoad is a modern load-testing analytics tool designed to:

- **Create and manage load tests** for HTTP, WebSocket, and gRPC services (GraphQL/SOAP architecture in place)
- **Prepare reusable datasets** for parameterized load tests — collect rows from APIs and inject them as variables
- **Schedule automated tests** with cron expressions for continuous performance monitoring
- **Organize tests** by projects and services for better scalability tracking
- **Capture detailed metrics** from test runs (response times, throughput, error rates)
- **Visualize performance trends** with percentile-based analytics (p50, p75, p95, p99)
- **Track historical data** to compare performance across test runs

## Automation interfaces

- [MCP server](docs/mcp.md): private agent tools for managing and tracking backend runs.
- [Standalone CLI](docs/cli.md): load generation with GitLab runner resources, without backend services.

## Quick Start

**Note**: The UI uses Reflex 0.11.0. See [Development Requirements](#development-requirements) below for compatibility notes.

### Option 1: Docker Compose (Recommended)

Works on Linux, macOS, and Windows. Requires only Docker Desktop — no language runtimes needed.

The base stack pulls both application images from GitHub Container Registry (GHCR). For private
packages, authenticate with `docker login ghcr.io` first.

```bash
# 1. Copy the environment template (one-time)
cp .env.example .env          # Linux / macOS
copy .env.example .env        # Windows cmd / PowerShell

# 2. Start the full release stack
docker compose up -d
```

For local source development, clone `openload-core` and `openload-ui-reflex` as siblings. Then use
the development override:

```bash
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build
```

To build a different UI checkout, set `UI_CONTEXT`:

```bash
UI_CONTEXT=../openload-my-ui docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build
```

Services:

- **Frontend**: [http://localhost:8180](http://localhost:8180) (Reflex UI)
- **Backend API**: [http://localhost:8182](http://localhost:8182) (Fiber server)
- **Backend Health Check**: [http://localhost:8182/health](http://localhost:8182/health)
- **PostgreSQL**: `localhost:5432` (dev only — not exposed in production)
- **ClickHouse TCP**: `localhost:9001` (dev only — not exposed in production)
- **S3 API**: `localhost:9000` (`s3` profile only — use as `S3_ENDPOINT`)
- **S3 Console**: [http://localhost:9002](http://localhost:9002) (`s3` profile only — default login: `openload` / `openload123`)

The `openload-migrate` service migrates the databases before the backend starts.

**Stop services**:
```bash
docker compose down
```

**Rebuild local source after code changes**:
```bash
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build
```

**Production deployment** (adds resource limits, log rotation, `restart: always`):
```bash
# Set OPENLOAD_API_TOKEN and BACKEND_API_TOKEN to the same secret in .env first.
OPENLOAD_RELEASE_TAG=v0.1.0 docker compose -f docker-compose.yaml -f docker-compose.prod.yaml up -d
```

**With a load-generating fleet** (one master plus N workers — the same topology the k8s fleet uses):
```bash
# Set OPENLOAD_FLEET_TOKEN in .env before starting a fleet.
docker compose -f docker-compose.yaml -f deployment/fleet.yaml up -d --scale openload-worker=4
```
The master takes at most `MASTER_LOAD_SHARE` of a run and hands the rest to the workers. With no
workers alive it runs the whole plan itself, so turning the fleet on costs nothing.

**With bundled S3-compatible storage** (for trying archival without an AWS account):
```bash
# adds the object store to the stack; it has its own profile, so the stack runs without it
docker compose --profile s3 up -d
```

> **MinIO no longer publishes pullable images** (as of September 2026): `minio/minio` is gone from
> Docker Hub, `quay.io/minio/minio` refuses anonymous pulls, and `bitnami/minio` has gone the same way.
> Set `MINIO_IMAGE` (and `MINIO_MC_IMAGE`) in `.env` to a mirror you can pull, or skip this profile and
> point `S3_ENDPOINT` at any S3-compatible store you already run — the backend needs an endpoint, a
> bucket and credentials, and nothing else.

Object store services (only active with the `s3` profile):

- **S3 API**: `localhost:9000` (use as `S3_ENDPOINT`)
- **Console**: [http://localhost:9002](http://localhost:9002) (default login: `openload` / `openload123`)

Enable archival by setting the S3 block in `.env`:
```dotenv
S3_ENDPOINT=http://localhost:9000
S3_BUCKET=openload-runs
S3_REGION=us-east-1
AWS_ACCESS_KEY_ID=openload
AWS_SECRET_ACCESS_KEY=openload123
RETENTION_DAYS=7   # 0 = disabled; 7–14 recommended
```

> **After `docker compose down -v`** (volume deleted) the `minio-init` bucket-creation container does not re-run automatically. Re-create the bucket manually:
> ```bash
> docker compose --profile s3 up minio-init
> ```

---

### Option 2: External Databases

To connect OpenLoad to your own Postgres and ClickHouse instances instead of the bundled ones, edit `.env`:

```dotenv
# Disable bundled containers
COMPOSE_PROFILES=

# Point to your instances
DATABASE_URL=postgres://user:pass@your-host:5432/openload?sslmode=require
CLICKHOUSE_URL=tcp://your-clickhouse:9000/openload?username=user&password=pass
```

Then start only the application tier:
```bash
docker compose up -d
```

---

### Option 3: Docker Databases + Local Code

```bash
# Start only databases (exposes ports for local tooling)
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d postgres clickhouse

# Backend — from openload-core
go run ./cmd/openload migrate
go run ./cmd/openload serve

# UI — separate repository (openload-ui-reflex)
#   git clone https://github.com/performance-studio/openload-ui-reflex
#   cd openload-ui-reflex && pip install --require-hashes -r requirements.txt
#   BACKEND_URL=http://localhost:8182 reflex run
```

---

### Option 4: Fully Local Development

#### Backend (Go) — from `openload-core`
```bash
go run ./cmd/openload migrate  # Initialize or upgrade the databases
go run ./cmd/openload serve    # Run
go test ./...                  # Tests
go build -o bin/openload-backend ./cmd/openload   # Build binary
```

The Fiber server listens on [http://localhost:8182](http://localhost:8182).

#### UI (Python/Reflex) — in the separate `openload-ui-reflex` repository

The UI is its own repository and a replaceable consumer of this API:

```bash
git clone https://github.com/performance-studio/openload-ui-reflex
cd openload-ui-reflex
pip install -r requirements.txt
reflex init      # One-time setup
BACKEND_URL=http://localhost:8182 reflex run
```

The Reflex dev server listens on [http://localhost:8180](http://localhost:8180).
`BACKEND_URL` is the only coupling between the two repositories — see
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## Development Requirements

### Runtime Versions

| Component | Version | Notes |
|-----------|---------|-------|
| Go | **1.27** | Uses `log/slog`, `slices`, `cmp`, and built-in `max`/`min` |
| Python | **3.14** | Uses `match`/`case` structural pattern matching |
| Reflex | **0.11.0** | See compatibility notes below |

### Reflex 0.11.0 Compatibility

Reflex 0.11 enforces same-origin browser requests in production. OpenLoad keeps its single-port
production mode, so the backend serves the frontend on port 8180. Leave `deploy_url` unset unless
the public frontend uses a different origin. Set `REFLEX_DEPLOY_URL` and trusted proxy settings
when a deployment separates those origins.

---

## Architecture

```mermaid
graph TB
    Client["Browser Client"]
    Frontend["Reflex Frontend<br/>(Python)"]
    Backend["Fiber API Server<br/>(Go)"]
    PG["PostgreSQL<br/>(Projects, Services, Datasets)"]
    CH["ClickHouse<br/>(Hot Timeseries — fast)"]
    S3["S3 / MinIO<br/>(Cold Archive — cheap)"]

    Client -->|HTTP| Frontend
    Frontend -->|HTTP API| Backend
    Backend -->|SQL| PG
    Backend -->|Timeseries| CH
    Backend -->|Archive / Restore| S3

    style Client fill:#e1f5ff
    style Frontend fill:#fff3e0
    style Backend fill:#f3e5f5
    style PG fill:#e8f5e9
    style CH fill:#e8f5e9
    style S3 fill:#fce4ec
```

**Two-tier storage model**: ClickHouse holds *hot* timeseries (fast reads for live dashboards); S3 holds *cold* archives (cheap long-term storage). Individual runs or entire service backlogs can be archived on demand; archived runs are restored transparently before being viewed again.

### Backend (Go) — Clean Architecture with DDD
- **Framework**: Fiber v3 HTTP server
- **Database**: PostgreSQL for metadata, ClickHouse for hot analytics, S3 for cold archival
- **Architecture**: four kinds of code — `core` (entities + ports) → `app` (use cases) → `adapters` (implementations), wired in `cmd/openload`. See docs/ARCHITECTURE.md
- **Protocols**: HTTP, WebSocket, and gRPC fully implemented; GraphQL/SOAP stubs registered
- **Scheduling**: Background cron scheduler (`adapters/scheduler/`) for automated test execution and daily retention archival
- **API telemetry**: `adapters/apimetrics/` — buffered collector logs every non-diagnostic request asynchronously; batched inserts (200 entries / 5 s), daily 7-day retention cleanup
- **Location**: the repository root — the Go module lives at the top level

### UI (Python/Reflex) — separate repository

- **Framework**: Reflex 0.11 (reactive Python → compiled React)
- **Location**: `performance-studio/openload-ui-reflex`

The UI was part of this repository until it was split out. It is now an independent consumer of
this API: 27 REST endpoints under `/api/v1`, optional bearer authentication, configured CORS origins,
and no websocket between UI and backend — live progress is HTTP polling. `BACKEND_URL` and the
optional `BACKEND_API_TOKEN` are the only configuration coupling. Its layout,
conventions and CI live in that repository.

### Data Flow
```mermaid
sequenceDiagram
    User->>Frontend: Create/Run Test
    Frontend->>Backend: HTTP Request
    Backend->>PG: Store Project/Service Metadata
    Backend->>ClickHouse: Write Analytics Data
    Backend->>Frontend: Return Results
    Frontend->>User: Display Metrics & Charts
```

---

## Core Features

### 🏗️ Projects & Services
- Organize load tests by **projects** (e.g., "Mobile API")
- Define **services** within projects (e.g., "User Auth", "Payment Gateway")
- Editable service identifiers and metadata
- HTTP, WebSocket, and gRPC protocols fully supported; GraphQL/SOAP architecture in place
- **Service run history**: Filtered, paginated run history inline on the service detail page — search by name, filter by protocol/status, sort by date

### 🗄️ Prepare Data (Datasets)
- **Collect rows** from APIs using configurable routes and extractors (JSONPath or regex)
- **Two collection modes**: `repeat` (N iterations of main routes) or `batch` (fetch a JSON array, one row per element)
- **Pre/post routes**: Run setup/teardown HTTP calls around data collection (e.g., auth → collect → logout)
- **Preview**: Test collection with a single iteration before committing to a full run
- **Dataset injection**: Select a completed dataset in the load-test wizard; its columns become injectable variables in route templates
- **Versioning**: Each re-run increments the dataset version; previous runs are auditable
- **Scoping**: Global or project/service-scoped datasets with owner/team visibility
- **SSRF protection**: Two-layer defense — pre-flight DNS validation + DialContext re-validation at TCP connect

### 📊 Analytics & Metrics
- **Response time percentiles**: p50, p75, p95, p99
- **Throughput tracking**: Requests per second
- **Error analysis**: Failure rates and error categorization
- **Historical comparison**: Track performance across test runs

### 📈 Visualization
- Line charts for response time trends
- Throughput over time
- Error rate dashboards
- Run-to-run performance comparison

### ⚙️ Test Management
- Create and configure load tests
- Execute tests against multiple services
- View detailed run history
- Link runs to projects and services for better organization

### ⏰ Scheduled Testing
- **Automated execution**: Schedule load tests with cron expressions
- **Continuous monitoring**: Run tests automatically on defined schedules
- **Execution history**: Track all triggered runs and their results
- **Active/Inactive control**: Enable/disable without deleting configuration
- **Edit Scheduled Jobs**: Update run configurations without recreating the schedule

### 🔀 Scenarios, Variable Extraction & Injection
- **Pre/post scenarios**: Setup (extract tokens, login) → Main routes → Cleanup
- **Variable extraction**: JSONPath and regex-based extraction from response bodies/headers
- **Variable injection**: Inject extracted variables into path params, query params, headers, and request body
- **Per-VU isolation**: Each virtual user maintains its own variable scope across iterations
- **Template syntax**: `{{varname}}` placeholders in URLs, headers, and bodies; builtins: `{{uuid}}`, `{{timestamp}}`, `{{random_int:1:100}}`, `{{random_string:8}}`

### 🔌 gRPC Protocol Support
- **Server reflection**: Automatically discovers available services and methods at runtime — no `.proto` files needed
- **Variable extraction & injection**: JSONPath extraction from gRPC responses; inject variables into request payloads and metadata headers
- **Pre/post scenarios**: Run HTTP setup/teardown steps around gRPC main routes (e.g., auth token fetch → gRPC calls → logout)
- **Load profiles**: Same ramp-up/constant/step-down load shapes as HTTP tests
- **Per-VU isolation**: Each virtual user maintains its own gRPC connection and variable scope

### 🔌 WebSocket Protocol Support
- **Connection persistence**: Single WebSocket connection per VU for the entire test duration
- **Message throughput testing**: Configurable intervals and read timeouts for round-trip latency measurement
- **Response validation**: Exact string / regex / JSONPath validation per message
- **Variable support**: Extract from and inject variables into WebSocket messages
- **Mixed scenarios**: HTTP pre/post scenarios with WebSocket main routes
- **Connection pooling**: Reuse connections across routes with the same target URL
- **Failure tolerance**: Configurable failure percentage threshold (default 5%)
- **Warmup support**: RPS and Workers mode warmup for both HTTP and WebSocket tests

### 🗃️ S3 Run Archival & Retention

**S3 archival is disabled by default.** It is enabled automatically when all four credentials are present in the environment:

| Variable | Required | Notes |
|---|---|---|
| `S3_BUCKET` | yes | Bucket name (must exist) |
| `S3_REGION` | yes | e.g. `us-east-1` |
| `AWS_ACCESS_KEY_ID` | yes | IAM key or MinIO access key |
| `AWS_SECRET_ACCESS_KEY` | yes | IAM secret or MinIO secret key |
| `S3_ENDPOINT` | no | Only needed for non-AWS stores (MinIO, Cloudflare R2, etc.) |

If any required variable is missing the backend starts normally with a no-op archiver; archive/restore API calls return an error until credentials are provided.

Terminal runs (completed, failed, stopped) can be moved out of ClickHouse into S3-compatible object storage to keep the hot database lean without losing history.

**On-demand archival**:
- `POST /api/v1/runs/:run_id/archive` — archive a single run
- `POST /api/v1/runs/:run_id/restore` — restore a single run back into ClickHouse
- `POST /api/v1/projects/:project_iid/services/:service_iid/runs/archive` — batch-archive all eligible runs for a service (e.g., bulk-archive from the service history page)

**Automated retention** (scheduler-driven):
- Set `RETENTION_DAYS=7` (or 14) to enable; `0` disables
- The background scheduler runs a daily retention pass, archiving all terminal runs whose `ended_at` is older than the configured threshold
- Partial failures are counted and logged but never abort the batch — the next daily pass retries anything that was missed

**Storage safety**:
- ClickHouse data is never deleted unless the S3 upload is confirmed
- Archive format: gzip-compressed NDJSON per run (history + error events stored separately)
- Restore is idempotent — re-running it on already-present ClickHouse data is safe

**Local development**: use the `s3` Docker Compose profile to add a bundled S3-compatible store, so archival can be tried without an AWS account. (The bundled image may need `MINIO_IMAGE` pointed at a pullable mirror — see the caveat under Quick Start.)

### 🖥️ App Info Dashboard (`/app-info`)

A live admin dashboard that gives a real-time snapshot of the running deployment — refreshes every second automatically.

**System Health** — status strip for each backing service:
- **PostgreSQL** — live `SELECT 1` probe with round-trip latency
- **ClickHouse** — live `SELECT 1` probe with round-trip latency
- **S3 Storage** — `HeadObject` probe via the archiver (`disabled` when S3 is not configured)

**Live Load** — seven real-time metric tiles:
- Total / Running / Queued runs, Active Scheduled, Total Scheduled, Projects, Services

**Resource Usage** — process and connection-pool metrics without external dependencies:
- Heap alloc, heap in-use, sys memory, heap %, GC cycles, goroutine count, uptime
- PostgreSQL and ClickHouse connection-pool stats (open, in-use, idle, max-open)
- S3 active flag and last health-check latency

**System Activity (Last 7 Days)** — area chart of API request telemetry captured by the built-in collector:
- Daily counts: Successes (1xx–3xx), 4xx Errors, 5xx Errors
- Top HTTP error code breakdown rendered as colour-coded badge chips below the chart

**Scheduler & Retention** — last retention run timestamp, last S3 purge timestamp, enabled/disabled indicators

**Auto-refresh** — 1-second background loop using `asyncio.to_thread` (non-blocking); play/pause toggle persists through navigation; always on at first visit.

### 📄 Pagination & Filtering
- Server-side pagination with dynamic filtering (search, status, project, service)
- Smart sorting by date, name, or status

### 🔄 Comparative Analysis
- **Side-by-side run comparison**: Compare multiple runs to identify performance regressions
- **Delta metrics**: Percentage changes relative to a baseline (green = improved, red = degraded)
- **Baseline selection**: Set any run as baseline
- **Multi-metric trends**: avg, mean, max, min, p50/p75/p95/p99, req/s, error rates aggregated by date
- **Cross-page selection**: Select runs from analytics, scheduled runs, and service history pages
- **Optimized data fetching**: Batch API endpoint reduces N×2 sequential requests to 1

---

## Project Structure

```
openload/
├── docker-compose.yaml         # The stack: UI + backend + optional local storage
├── docker-compose.prod.yaml    # Prod overrides (resource limits, log rotation)
├── .env.example                # Environment template — copy to .env
├── deployment/                 # Dockerfiles, k8s manifests, compose fragments
│
├── cmd/openload/               # The composition root — read this first
├── core/                       # Entities + ports. Imports nothing.
│   ├── analytics/              # Run entity, repository + archiver ports
│   ├── dataset/                # Dataset entity, repository port
│   ├── execution/              # Plan, Result, Runner, and the ports the app layer uses
│   ├── fleet/                  # Worker, ShardRecord, Coordinator + RunHandle ports
│   ├── project/                # Project aggregate, service, errors
│   ├── scheduled/              # Scheduled run entity, repository port
│   └── sequence/               # Sequence entity, repository port
├── app/                        # Use cases. Imports core only, never adapters.
│   ├── analytics/              # Run creation, progress, error events, archival
│   ├── dataset/                # Dataset CRUD, execution, extraction, SSRF guard
│   ├── project/                # Project/service use cases
│   ├── scheduled/              # Scheduled run use cases
│   └── sequence/               # Sequence use cases
├── adapters/                   # Every implementation. Imports core + platform.
│   ├── execution/              # Protocol runners (HTTP ✅, WebSocket ✅, gRPC ✅, GraphQL/SOAP stubs)
│   ├── fleet/                  # Coordinator + worker agent
│   ├── http/                   # Fiber handlers, router, embedded OpenAPI (the public API)
│   ├── persistence/            # PostgreSQL + ClickHouse repositories
│   ├── scheduler/              # Cron-based background scheduler + daily retention tick
│   ├── storage/s3/             # S3 archiver (gzip NDJSON, fakeS3 for tests, s3API interface)
│   └── apimetrics/             # Buffered API telemetry collector (batched inserts, 7-day cleanup)
├── platform/                   # Shared kit: config, database, randutil, storage helpers
├── tools/checks/               # The architecture rules (layering, ports, contract) as Go source
├── scripts/                    # Entry points to them: verify.sh (POSIX), verify.ps1 (Windows)
├── go.mod, go.sum, Makefile    # The Go module lives at the repository root
│
├── (the UI that used to be listed here now lives in the separate repository
│    performance-studio/openload-ui-reflex)
│
└── docs/
```

---

## Key Concepts

| Concept | Purpose |
|---------|---------|
| **Project** | Top-level container (e.g., "E-Commerce Platform") |
| **Service** | API endpoint definition under a project (HTTP URL or gRPC method) |
| **Run** | A single load test execution with captured metrics |
| **Dataset** | A reusable collection of rows gathered from APIs, injected as variables during load tests |
| **Analytics** | Time-series data: response times, throughput, errors |
| **Hot storage** | ClickHouse — fast, indexed timeseries for live dashboards and recent runs |
| **Cold storage** | S3 / MinIO — compressed archives for runs past the retention window; restored on demand |
| **Archive** | A run whose ClickHouse data has been moved to S3; still queryable after restore |
| **Retention** | Automatic daily archival of terminal runs older than `RETENTION_DAYS` |
| **API telemetry** | Per-request log table (`api_request_logs`) capturing method, route, status code, and latency for every non-diagnostic call; 7-day rolling window |

---

## Roadmap

### Completed

- ✅ Project and service management
- ✅ Load test creation and execution (HTTP fully implemented)
- ✅ Response time analytics with percentiles (p50, p75, p95, p99)
- ✅ Single-run metrics dashboard and charts
- ✅ Clean architecture refactor (domain → application → infrastructure → delivery)
- ✅ Run-Project-Service Linking
- ✅ Improved Analytics Page with split-panel sidebar filters
- ✅ Server-Side Pagination with dynamic filtering and sorting
- ✅ Scheduled Tests with cron expressions and execution history
- ✅ Edit Scheduled Jobs
- ✅ Batch Run Fetching (87% faster comparative load)
- ✅ Database Performance: indexed queries, connection pooling
- ✅ Comparative Analysis with delta metrics, baseline selection, trend charts
- ✅ Cross-Page Run Selection
- ✅ Test Scenarios & Variable Extraction/Injection (pre/post scenarios, JSONPath/regex)
- ✅ Per-VU Variable Isolation
- ✅ WebSocket Protocol Support (throughput, validation, extraction, warmup)
- ✅ gRPC Protocol Support (server reflection, variable extraction/injection, load profiles, per-VU isolation)
- ✅ Service Run History (filtered, paginated run history on service detail page)
- ✅ Real-Time Live Statistics (2s polling, auto-redirect, progress snapshots)
- ✅ **Prepare Data (Datasets)**: API-driven row collection, repeat/batch modes, dataset injection into load tests, SSRF protection, preview, versioning
- ✅ Frontend architecture refactor: states → `states/`, typed Pydantic API layer, split per-domain clients
- ✅ Runtime version bump: Go 1.27, Python 3.14
- ✅ Go modernization: `log/slog` structured logging, `slices` package, `cmp.Compare`, built-in `max`/`min`
- ✅ Python modernization: `match`/`case` pattern matching across state dispatchers
- ✅ Centralized HTTP error handling via `WriteError` across all handlers
- ✅ **S3 Run Archival**: gzip-compressed NDJSON archive/restore per run; safe fail-order (S3 confirmed before ClickHouse delete)
- ✅ **Batch Service Archival**: `POST /projects/:iid/services/:iid/runs/archive` bulk-archives all eligible runs for a service
- ✅ **Retention Policy**: `RETENTION_DAYS` config drives a daily scheduler pass; partial failures never abort the batch
- ✅ **S3 dev integration**: the `s3` Docker Compose profile adds a bundled S3-compatible store and auto-creates the bucket
- ✅ **App Info Dashboard** (`/app-info`): live admin panel — service health probes, live load tiles (projects, services, runs), resource usage (memory, goroutines, connection pools), 7-day API activity chart, scheduler/retention status; 1-second auto-refresh with play/pause toggle
- ✅ **API telemetry collector**: buffered async request logger — batched inserts, non-blocking channel drop on full, select/default drain on shutdown, daily 7-day cleanup; `errors4xx`/`errors5xx` GORM column-tag fix (fields were always 0 before)

### 2026 Roadmap

#### Analysis & Debugging
- **Export & Reports**: PDF/CSV export of complete run results
  - Backend: PDF generation with summary, histograms, error logs, timeseries charts
  - Frontend: Export buttons on run detail page

#### Intelligence & Automation
- **Performance Regression Detection**: Automatic detection of degradation vs baseline
  - Compare current run against median of last 5 successful runs
  - Flags response time, error rate, and throughput per route with % delta
  - Essential for scheduled runs continuous monitoring

#### Multi-Tenancy & Security
- **Multi-user / Teams with RBAC**: Team-based project management
  - Backend: User table, JWT auth, granular project permissions
  - Frontend: Login page, team selector, project sharing, audit trail
  - Note: Breaking API change; requires database migration planning

---

## Contributing

### Backend (Go)
1. Follow the four kinds of code — `core` → `app` → `adapters`, wired in `cmd/openload`. See docs/ARCHITECTURE.md
2. Keep `core/` free of external dependencies: entities and ports only
3. Implement ports in `adapters/`; `app/` must never import `adapters/`
4. Add protocol runners to `adapters/execution/` (implement `core/execution.Runner`)
5. Register new runners in `cmd/openload/main.go`
6. Use status constants from domain packages (e.g., `domdataset.StatusDraft`) — never string literals
7. Use `log/slog` for structured logging — `slog.Info/Warn/Error("message", "key", value)`, never `log.Printf`
8. Use `slices.Sort` / `slices.SortFunc` / `slices.Contains` from the `slices` package instead of the `sort` package
9. Use `cmp.Compare` in `slices.SortFunc` comparators — never subtract integers (overflow risk)
10. Use the built-in `max`/`min` functions (Go 1.21+) — no manual helpers needed
11. Return `WriteError(c, err)` from handlers for consistent HTTP error responses — no ad-hoc `c.Status(...).JSON(...)` on error paths
12. For new external clients (S3, email, etc.) extract a narrow Go interface and provide a `fake*` in-memory implementation for tests — never depend on concrete SDK types in domain or application layers
13. Run `make test` before committing; ensure `go build ./...` passes

### Frontend (Python/Reflex) — moved out

Those conventions belong to `performance-studio/openload-ui-reflex`, which documents them in its
own `AGENTS.md`. Nothing in this repository is written in Python any more.

### Code Quality

**Go (backend)** — from the repository root, where the Go module now lives:
```bash
make test    # All tests must pass
make build   # Must compile without errors
```

**Python / UI** — in `performance-studio/openload-ui-reflex`, which owns its `ruff` and `pytest`
setup and its own CI.