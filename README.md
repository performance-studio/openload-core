# OpenLoad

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

## Quick Start

**Note**: This project uses Reflex 0.9.0+. See [Development Requirements](#development-requirements) below for compatibility notes on icon naming, component API changes, and port configuration.

### Option 1: Docker Compose (Recommended)

Works on Linux, macOS, and Windows. Requires only Docker Desktop — no language runtimes needed.

```bash
# 1. Copy the environment template (one-time)
cp .env.example .env          # Linux / macOS
copy .env.example .env        # Windows cmd / PowerShell

# 2. Start the full stack (builds images on first run)
docker compose up -d --build
```

Services:

- **Frontend**: [http://localhost:8180](http://localhost:8180) (Reflex UI)
- **Backend API**: [http://localhost:8182](http://localhost:8182) (Fiber server)
- **Backend Health Check**: [http://localhost:8182/health](http://localhost:8182/health)
- **PostgreSQL**: `localhost:5432` (dev only — not exposed in production)
- **ClickHouse TCP**: `localhost:9001` (dev only — not exposed in production)
- **MinIO S3 API**: `localhost:9000` (`local-storage` profile only — use as `S3_ENDPOINT`)
- **MinIO Console**: [http://localhost:9002](http://localhost:9002) (`local-storage` profile only — default login: `openload` / `openload123`)

The backend auto-migrates the database schema on every start.

**Stop services**:
```bash
docker compose down
```

**Rebuild after code changes**:
```bash
docker compose up -d --build
```

**Production deployment** (adds resource limits, log rotation, `restart: always`):
```bash
docker compose -f docker-compose.yaml -f docker-compose.prod.yaml up -d --build
```

**With bundled S3-compatible storage (MinIO)**:
```bash
# Start the full stack + local MinIO instance (S3-compatible object store)
docker compose --profile local-storage up -d --build
```

MinIO services (only active with the `local-storage` profile):

- **MinIO API**: `localhost:9000` (S3-compatible endpoint — use as `S3_ENDPOINT`)
- **MinIO Console**: [http://localhost:9002](http://localhost:9002) (browser UI — default login: `openload` / `openload123`)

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
> docker compose --profile local-storage up minio-init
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
docker compose up -d --build
```

---

### Option 3: Docker Databases + Local Code

```bash
# Start only databases (exposes ports for local tooling)
docker compose up -d postgres clickhouse

# Backend — from openload_back/
go run ./cmd/main

# Frontend — from openload_front/
pip install -r requirements.txt
reflex run
```

---

### Option 4: Fully Local Development

#### Backend (Go) — from `openload_back/`
```bash
go run ./cmd/main       # Run
go test ./...           # Tests
go build -o bin/openload-backend ./cmd/main   # Build binary
```

The Fiber server listens on [http://localhost:8182](http://localhost:8182).

#### Frontend (Python/Reflex) — from `openload_front/`

```bash
pip install -r requirements.txt
reflex init      # One-time setup
reflex run       # Start dev server (auto-compiles on change)
```

The Reflex dev server listens on [http://localhost:8180](http://localhost:8180).

---

## Development Requirements

### Runtime Versions

| Component | Version | Notes |
|-----------|---------|-------|
| Go | **1.27** | Uses `log/slog`, `slices`, `cmp`, and built-in `max`/`min` |
| Python | **3.14** | Uses `match`/`case` structural pattern matching |
| Reflex | **0.9.0+** | See compatibility notes below |

### Reflex 0.9.0+ Compatibility

This project uses **Reflex 0.9.0+**. The upgrade introduced breaking changes:

- **Icon naming**: Icon names use underscores per [Lucide convention](https://reflex.dev/docs/library/data-display/icon/#icons-list) (e.g., `message_circle_check` not `check-circle`)
- **Callout component**: Requires named parameters: `rx.callout(text=..., icon=..., color_scheme=...)`
- **Port configuration**: In dev mode, frontend and backend must run on different ports — use `--env dev` in Docker, not `--env prod`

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
- **Architecture**: 4-layer clean architecture (domain → application → infrastructure → delivery)
- **Protocols**: HTTP, WebSocket, and gRPC fully implemented; GraphQL/SOAP stubs registered
- **Scheduling**: Background cron scheduler (`infrastructure/scheduler/`) for automated test execution and daily retention archival
- **API telemetry**: `infrastructure/apimetrics/` — buffered collector logs every non-diagnostic request asynchronously; batched inserts (200 entries / 5 s), daily 7-day retention cleanup
- **Location**: `openload_back/`

### Frontend (Python/Reflex) — Layered Modular Architecture
- **Framework**: Reflex 0.9+ (reactive Python → compiled React)
- **Location**: `openload_front/openload/`
- **Layers**:
  - `core/api/` — per-domain HTTP clients returning typed Pydantic models
  - `core/services/` — thin wrappers over API clients
  - `core/protocols/` — load-test protocol plugin system (HTTP, WebSocket, gRPC)
  - `shared/models/` — Pydantic models for all API types (entities, responses)
  - `shared/components/` — common UI (sidebar, charts, cards, badges)
  - `core/api/app_info_client.py` — typed client for the `/api/v1/app-info` endpoint
  - `states/` — one state class per feature (includes `app_info_state.py`)
  - `pages/` — thin routing layer, one subdirectory per route group (includes `app_info/`)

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

**Local development**: use the `local-storage` Docker Compose profile to spin up a bundled MinIO instance as a drop-in S3 replacement — no AWS account needed.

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
├── docker-compose.yaml         # Base Compose (all environments)
├── docker-compose.override.yaml # Dev overrides (auto-loaded — exposes DB ports)
├── docker-compose.prod.yaml    # Prod overrides (resource limits, log rotation)
├── .env.example                # Environment template — copy to .env
├── deployment/                 # Dockerfiles
│
├── openload_back/              # Go backend (Fiber + Clean Architecture)
│   ├── cmd/main/               # Entry point
│   ├── internal/
│   │   ├── domain/             # Pure business logic (no external deps)
│   │   │   ├── dataset/        # Dataset entity, repo interface, status constants
│   │   │   ├── execution/      # Runner interface, plan, injector
│   │   │   ├── project/        # Project aggregate, errors
│   │   │   └── scheduled/      # Scheduled run entity
│   │   ├── application/        # Use cases, DTOs, orchestration
│   │   │   ├── analytics/      # Run creation, progress, error events
│   │   │   ├── dataset/        # Dataset CRUD, execution, extraction, SSRF guard
│   │   │   ├── project/        # Project/service use cases
│   │   │   └── scheduled/      # Scheduled run use cases
│   │   ├── infrastructure/
│   │   │   ├── execution/      # Protocol runners (HTTP ✅, WebSocket ✅, gRPC ✅, GraphQL/SOAP stubs)
│   │   │   ├── apimetrics/     # Buffered API telemetry collector (batched inserts, 7-day cleanup)
│   │   │   ├── persistence/    # PostgreSQL + ClickHouse repositories
│   │   │   ├── scheduler/      # Cron-based background scheduler + daily retention tick
│   │   │   └── storage/s3/     # S3 archiver (gzip NDJSON, fakeS3 for tests, s3API interface)
│   │   └── delivery/http/      # Fiber handlers, router (thin adapter layer)
│   └── Makefile
│
├── openload_front/             # Python frontend (Reflex)
│   ├── openload/
│   │   ├── core/
│   │   │   ├── api/            # Per-domain HTTP clients (_base, analytics, project, scheduled, prepare_data)
│   │   │   ├── services/       # Service wrappers (analytics, project, scheduled)
│   │   │   └── protocols/      # Load-test protocol plugins (HTTP, WebSocket, gRPC)
│   │   ├── shared/
│   │   │   ├── components/     # Common UI (sidebar, charts, cards, badges, text)
│   │   │   ├── models/         # Pydantic models (entities, responses, prepare_data, load_test_config)
│   │   │   ├── utils/          # format_date, parse_query_param, validation helpers
│   │   │   └── constants/      # Routes, filter values, run statuses
│   │   ├── states/             # One state class per feature
│   │   │   ├── analytics_state.py
│   │   │   ├── app_info_state.py   # 1-second auto-refresh loop; process + API telemetry vars
│   │   │   ├── compare_state.py / compare_selection_state.py
│   │   │   ├── dataset_state.py
│   │   │   ├── load_test_state.py
│   │   │   ├── prep_data_state.py / prep_data_wizard_state.py
│   │   │   ├── project_state.py
│   │   │   ├── run_analytics_state.py
│   │   │   ├── scheduled_state.py
│   │   │   └── sidebar_state.py
│   │   └── pages/              # Thin routing layer
│   │       ├── analytics/      # Run list
│   │       ├── analytics_run/  # Single run detail + live polling
│   │       ├── app_info/       # Admin dashboard (health, live load, resources, 7-day telemetry)
│   │       ├── compare/        # Side-by-side comparison
│   │       ├── create_test/    # Load-test wizard (HTTP, WebSocket, gRPC tabs)
│   │       ├── prepare_data/   # Dataset list, detail, create wizard, route editor
│   │       ├── project_detail/ / service_detail/
│   │       └── scheduled_runs/ # List, detail, edit
│   └── requirements.txt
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
- ✅ **MinIO dev integration**: `local-storage` Docker Compose profile spins up MinIO + auto-creates the bucket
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
1. Follow clean architecture: Domain → Application → Infrastructure → Delivery
2. Keep domain layer free of external dependencies
3. Implement repository interfaces in infrastructure layer
4. Add protocol runners to `internal/infrastructure/execution/` (implement `domain.execution.Runner`)
5. Register new runners in `cmd/main/main.go`
6. Use status constants from domain packages (e.g., `domdataset.StatusDraft`) — never string literals
7. Use `log/slog` for structured logging — `slog.Info/Warn/Error("message", "key", value)`, never `log.Printf`
8. Use `slices.Sort` / `slices.SortFunc` / `slices.Contains` from the `slices` package instead of the `sort` package
9. Use `cmp.Compare` in `slices.SortFunc` comparators — never subtract integers (overflow risk)
10. Use the built-in `max`/`min` functions (Go 1.21+) — no manual helpers needed
11. Return `WriteError(c, err)` from handlers for consistent HTTP error responses — no ad-hoc `c.Status(...).JSON(...)` on error paths
12. For new external clients (S3, email, etc.) extract a narrow Go interface and provide a `fake*` in-memory implementation for tests — never depend on concrete SDK types in domain or application layers
13. Run `make test` before committing; ensure `go build ./...` passes

### Frontend (Python/Reflex)
1. Add new state classes to `states/` following existing patterns
2. Add new API methods to the appropriate client in `core/api/`; return typed Pydantic models, never raw dicts
3. Add new protocol UI plugins to `core/protocols/` (implement `ProtocolPlugin` base class)
4. Use `shared/models/` for new Pydantic entity and response models
5. Use `shared/` for truly cross-feature components
6. All imports must be at module level (enforced by Ruff E402)
7. Use `match`/`case` for dispatching on string values — replace `if/elif` chains on `active_tab`, `kind`, `sort_by`, etc.
8. Use `rx.match()` instead of nested `rx.cond()` for pattern matching in templates
9. Follow copy-mutate-reassign for list state mutations (`deepcopy` for nested structures)
10. Run `reflex compile` and `./fix-python.bat --check` before committing

### Code Quality

**Python (Frontend):**
```bash
cd openload_front
./fix-python.bat --check  # Windows
./fix-python.sh --check   # macOS/Linux
```

**Go (Backend):**
```bash
cd openload_back
make test    # All tests must pass
make build   # Must compile without errors
```
