# OpenLoad

A full-stack load-testing analytics platform that helps teams measure, visualize, and optimize API performance under load.

## What is OpenLoad?

OpenLoad is a modern load-testing analytics tool designed to:

- **Create and manage load tests** for HTTP and WebSocket services (gRPC, GraphQL, SOAP architecture in place)
- **Schedule automated tests** with cron expressions for continuous performance monitoring
- **Organize tests** by projects and services for better scalability tracking
- **Capture detailed metrics** from test runs (response times, throughput, error rates)
- **Visualize performance trends** with percentile-based analytics (p50, p75, p95, p99)
- **Track historical data** to compare performance across test runs

## Quick Start

**Note**: This project uses Reflex 0.9.0+. See [Development Requirements](#development-requirements) below for compatibility notes on icon naming, component API changes, and port configuration.

### Option 1: Docker Compose (Recommended for QAs)

The easiest way to get everything running locally:

```bash
cd deployment/
docker compose up -d
```

Services will be available at:

- **Frontend**: [http://localhost:8180](http://localhost:8180) (Reflex UI)
- **Backend API**: [http://localhost:8182](http://localhost:8182) (Fiber server)
- **Backend Health Check**: [http://localhost:8182/health](http://localhost:8182/health)
- **PostgreSQL**: localhost:5432
- **ClickHouse**: localhost:9000

The frontend auto-migrates the database schema and loads sample data on first run.

**Stop services**:
```bash
docker compose down
```

**Rebuild after code changes**:
```bash
docker compose build --no-cache
docker compose up -d
```

---

### Option 2: Local Development (For Backend/Frontend Changes)

#### Backend (Go)
From `openload_back/`:
```bash
make build       # Compile binary
make run         # Run with live reloading
make test        # Run all tests
make clean       # Clean build artifacts
```

The Fiber server listens on [http://localhost:8182](http://localhost:8182).

#### Frontend (Python/Reflex)

From `openload_front/`:

```bash
pip install -r requirements.txt
reflex init      # One-time setup
reflex run       # Start dev server (auto-compiles on change)
```

The Reflex dev server listens on [http://localhost:8180](http://localhost:8180) and auto-reloads when you save code.

---

### Option 3: Docker with Local Code Changes
For developing while using containerized databases:

```bash
# Start only databases
cd deployment/
docker compose up -d postgres clickhouse

# Then run backend/frontend locally as in Option 2
```

---

### Verify Everything Works

1. Open [http://localhost:8180](http://localhost:8180) in your browser
2. Create a test project
3. Check Backend health: [http://localhost:8182/health](http://localhost:8182/health) should return `{"status": "ok"}`

---

## Development Requirements

### Reflex 0.9.0+ Compatibility

This project uses **Reflex 0.9.0+**. The upgrade introduced breaking changes:

- **Icon naming**: Icon names use underscores and follow the [Lucide icon naming convention](https://reflex.dev/docs/library/data-display/icon/#icons-list) (e.g., `message_circle_check` instead of `check-circle`)
- **Callout component**: Requires named parameters: `rx.callout(text=..., icon=..., color_scheme=...)` instead of positional arguments
- **Port configuration**: In dev mode, frontend and backend must run on different ports — use `--env dev` in Docker, not `--env prod`

When running locally or developing the frontend, ensure `requirements.txt` specifies `reflex>=0.9.0`.

---

## Architecture

```mermaid
graph TB
    Client["Browser Client"]
    Frontend["Reflex Frontend<br/>(Python)"]
    Backend["Fiber API Server<br/>(Go)"]
    PG["PostgreSQL<br/>(Projects, Services, Metadata)"]
    CH["ClickHouse<br/>(Timeseries Analytics)"]

    Client -->|HTTP| Frontend
    Frontend -->|HTTP API| Backend
    Backend -->|SQL| PG
    Backend -->|Timeseries| CH

    style Client fill:#e1f5ff
    style Frontend fill:#fff3e0
    style Backend fill:#f3e5f5
    style PG fill:#e8f5e9
    style CH fill:#e8f5e9
```

### Backend (Go) — Clean Architecture with DDD
- **Framework**: Fiber v3 HTTP server
- **Database**: PostgreSQL for metadata, ClickHouse for analytics
- **Architecture**: 4-layer clean architecture (domain → application → infrastructure → delivery)
- **Protocols**: HTTP (fully implemented), WebSocket (fully implemented with message throughput and validation), gRPC/GraphQL/SOAP (stubs registered)
- **Scheduling**: Background cron scheduler for automated load test execution
- **Location**: `openload_back/`

### Frontend (Python/Reflex) — Feature-Based Modular Architecture
- **Framework**: Reflex (reactive Python web framework)
- **Architecture**: Feature modules own state + API + components (projects, services, analytics, load_test, scheduled)
- **Shared Layer**: Common UI components, utilities, constants
- **Protocols**: Plugin system for HTTP, gRPC, GraphQL, SOAP, WebSocket (extensible)
- **Location**: `openload_front/`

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
- **Editable service identifiers** and metadata for better organization
- **HTTP and WebSocket protocols fully supported**; gRPC, GraphQL, SOAP architecture in place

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
- **Active/Inactive control**: Enable/disable scheduled tests without deleting configuration
- **Edit Scheduled Jobs**: Update run configurations, target URLs, load shapes, and routes without recreating scheduled tests

### 🔀 Scenarios, Variable Extraction & Injection

- **Pre/post scenarios** (Phase 1 ✅): Setup (extract tokens, login) → Main routes → Cleanup operations with inline editing and management
- **Scenario role filtering** (Phase 1 ✅): Filter analytics metrics by phase—view all phases or main route metrics only; setup/cleanup metrics tracked separately
- **Variable extraction**: JSONPath and regex-based extraction from response bodies/headers
- **Variable injection**: Inject extracted variables into path params, query params, headers, and request body
- **Per-VU isolation**: Each virtual user maintains its own variable scope across iterations
- **Parameterized bodies**: Template syntax `$varname` for dynamic request bodies with auto-detected types (numbers/booleans unquoted, strings auto-quoted)
- **Stateful workflows**: Support for multi-step flows that depend on extracted data (e.g., login → extract token → use token in operations → cleanup with token)

### 🔌 WebSocket Protocol Support

- **Connection persistence**: Each virtual user maintains a single WebSocket connection for the entire test duration
- **Message throughput testing**: Configurable message intervals and read timeouts to measure message round-trip latency
- **Response validation**: Three validation modes (exact string match, regex pattern, JSONPath expression) to verify message correctness
- **Variable support**: Extract values from WebSocket messages and inject variables into subsequent messages
- **Mixed scenarios**: Pre/post scenarios can be HTTP (auth, setup) or WebSocket (connection init)
- **Connection pooling**: Reuse connections across multiple routes targeting the same URL
- **Failure tolerance**: Configurable failure percentage threshold for test status determination (default 5%)
- **Warmup support**: Configurable warmup phase for both RPS and Workers modes to establish connections before metrics collection

### 📄 Pagination & Filtering

- **Server-side pagination** for analytics runs with dynamic filtering (search, status, project, service)
- **Responsive pagination** for projects and services
- **Centered controls** with intuitive Previous/Next navigation
- **Smart sorting** by date, name, or status with ascending/descending order

### 🔄 Comparative Analysis

- **Side-by-side run comparison**: Compare multiple load test runs to identify performance regressions
- **Delta metrics**: View percentage changes in response time, throughput, and error rates relative to a baseline
- **Baseline selection**: Set any run as baseline; all other runs compute deltas against it
- **Run reordering**: Reorder runs with up/down buttons or set as baseline with crown icon
- **Multi-metric trends**: Line charts showing avg time, mean, max, min, p50/p75/p95/p99, requests/sec, and error rates aggregated by date
- **Cross-page selection**: Select and compare runs from both analytics and scheduled runs pages with validation
- **Optimized data fetching**: Batch API endpoint reduces N×2 sequential requests to 1 request for faster comparisons

---

## Project Structure

```
openload/
├── deployment/                 # Docker Compose setup
│
├── openload_back/              # Go backend (Fiber + Clean Architecture)
│   ├── cmd/main/               # Entry point
│   ├── internal/
│   │   ├── domain/             # Pure business logic (no external deps)
│   │   ├── application/        # Use cases, DTOs, orchestration
│   │   ├── infrastructure/     # Repos, runners, persistence
│   │   │   ├── execution/      # Protocol runners (HTTP ✅, WebSocket ✅, gRPC, GraphQL, SOAP)
│   │   │   ├── persistence/    # PostgreSQL, ClickHouse repos
│   │   │   └── scheduler/      # Cron-based scheduler for automated test execution
│   │   └── delivery/http/      # HTTP handlers, router, thin adapter
│   └── Makefile                # Build, test, run commands
│
├── openload_front/             # Python frontend (Reflex + Feature Modules)
│   ├── openload/
│   │   ├── core/               # Shared infrastructure
│   │   │   ├── entities/       # Data models
│   │   │   ├── api/            # HTTP clients
│   │   │   └── services/       # Service layer
│   │   ├── shared/             # Shared across features
│   │   │   ├── components/     # Common UI (base_page, sidebar, charts)
│   │   │   ├── utils/          # Helpers (format_date, etc.)
│   │   │   └── constants/      # Routes, colors, sizes
│   │   ├── features/           # Feature modules
│   │   │   ├── projects/       # Project management
│   │   │   ├── services/       # Service management
│   │   │   ├── analytics/      # Analytics & runs
│   │   │   ├── compare/        # Comparative analysis (side-by-side run comparison)
│   │   │   ├── scheduled/      # Scheduled runs management
│   │   │   ├── sequences/      # Reusable workflow sequences (Phase 2)
│   │   │   └── load_test/      # Load testing (with protocol plugins, scenarios, variable extraction/injection)
│   │   └── pages/              # Thin routing layer
│   └── requirements.txt        # Python dependencies
│
└── docs/                       # Documentation
    ├── None yet
```

---

## Key Concepts

| Concept | Purpose |
|---------|---------|
| **Project** | Top-level container (e.g., "E-Commerce Platform") |
| **Service** | API endpoint definition under a project (HTTP URL or gRPC method) |
| **Run** | A single load test execution with captured metrics |
| **Analytics** | Time-series data: response times, throughput, errors |

---

## Roadmap

### Completed (v1.0)
- ✅ Project and service management
- ✅ Load test creation and execution (HTTP protocol fully implemented)
- ✅ Response time analytics with percentiles (p50, p75, p95, p99)
- ✅ Single-run metrics dashboard and charts
- ✅ **Backend refactored** to clean architecture with DDD (domain → application → infrastructure → delivery)
- ✅ **Frontend refactored** to modular feature-based architecture (core → shared → features)
- ✅ **Protocol plugin system** for extensible protocol support (HTTP fully working)
- ✅ **Run-Project-Service Linking**: Link test runs to projects and services for better organization and filtering
- ✅ **Improved Analytics Page**: Split-panel layout with sidebar filters (search, project, service, status, sort)
- ✅ **History Runs**: View test run history directly from service detail pages with prefilled filters
- ✅ **Scheduled Tests**: Automated load testing with cron expressions and execution history tracking
- ✅ **Numeric Formatting**: Response times and metrics displayed with 2 decimal place precision
- ✅ **Timestamp Formatting**: Readable timestamp display (HH:MM:SS DD mon YYYY)
- ✅ **Server-Side Pagination**: Backend pagination for runs with dynamic filtering and sorting
- ✅ **Pagination UI**: Responsive pagination controls on analytics, projects, and services pages with centered alignment
- ✅ **Comparative Analysis**: Side-by-side run comparison with delta metrics, baseline selection, and trend visualization
- ✅ **Edit Scheduled Tests**: Update cron expressions, load configurations, routes, and project/service links on existing scheduled runs
- ✅ **Batch Run Fetching**: Optimized API endpoint for comparing multiple runs in a single request (vs N×2 sequential requests)
- ✅ **Database Performance**: Indexed queries on runs and request_stats tables; connection pooling (25 max connections, 10 idle)
- ✅ **Cross-Page Run Selection**: Select and compare runs from analytics, scheduled runs, and service history pages with validation
- ✅ **Phase 2: Test Scenarios & Variable Extraction/Injection**: Pre/post scenarios with JSONPath and regex-based data extraction, variable substitution in paths/headers/body
- ✅ **Parameterized Request Bodies**: Template syntax with `$varname` and auto-detected types (integers unquoted, strings auto-quoted, booleans/null as literals)
- ✅ **Per-VU Variable Isolation**: Each virtual user maintains isolated variable scope across iterations for stateful flows
- ✅ **Sequence Management API**: CRUD operations for reusable workflow sequences with step-level control
- ✅ **Regex & ReDoS Protection**: Validates extractor rules at test creation time (fail-fast); prevents pathological regex patterns
- ✅ **WebSocket Protocol Support**: Full WebSocket load testing with message throughput, response validation (exact/regex/jsonpath), variable extraction/injection, connection pooling, mixed HTTP/WebSocket scenarios, failure tolerance, and warmup support (RPS and Workers modes)
- ✅ **Scenario-Based Test Orchestration** (Phase 1): Pre/main/post scenario management with inline editing, backend execution tracking with role differentiation, and analytics filtering by phase
- ✅ **Real-Time Live Statistics**: Live progress tracking during test execution with 2-second polling, smart state management, auto-redirect to live analytics page, and graceful degradation for stub runners
- ✅ **Code Quality & Architecture**:
  - Refactored nested conditionals from `rx.cond` to `rx.match` for 40% cleaner code
  - Enforced strict import placement with Ruff E402 rule configuration
  - Improved snapshot caching strategy with documented 500ms TTL tradeoff analysis
  - Enhanced error handling and graceful degradation for non-streaming protocol runners
  - Optimized final data reload timing (continues polling 1-2x after completion before DB reload)

---

## Infrastructure & Maintenance

- ✅ **Reflex 0.9.0 Upgrade**: Updated frontend to latest Reflex version with icon naming and component API compatibility fixes
- ✅ **Code Quality Refactoring**: 
  - Replaced 9 files with deeply nested `rx.cond` conditionals with cleaner `rx.match` pattern matching (~40% LOC reduction)
  - Added strict import placement enforcement to Ruff configuration (E402 rule)
  - Moved all module-level imports outside of functions for better code clarity
  - Enhanced code comments for stub runner graceful degradation
- ✅ **Real-Time Statistics Architecture**:
  - Created domain-layer snapshot types for clean separation (DDD principles)
  - Implemented reusable snapshot helper utilities to eliminate code duplication
  - Added efficient snapshot caching with automatic TTL-based invalidation
  - Optimized retry logic for final data reload after test completion

---

### 2026 Strategic Roadmap

#### 1: Real-Time Visibility ✅ (Completed)
- ✅ **Live Progress Tracking**: Real-time metrics while tests execute (requests/sec, errors, response times, percentiles)
  - Backend: ProgressRegistry with snapshot caching (500ms TTL) and efficient polling support
  - Frontend: 2-second polling loop with smart state management and auto-redirect to live analytics
  - Graceful Fallback: Stub runners (gRPC, GraphQL, SOAP) show status-based progress
  - Optimization: Final data reload waits 1-2 more polls after test completion to ensure ClickHouse writes complete
  - Live Updates: Toggle to pause polling while keeping test visible; auto-resume on completion

#### 2: Analysis & Debugging

- **Export & Reports**: PDF/CSV export of complete run results for stakeholder review
  - Backend: PDF generation with summary, histograms, error logs, timeseries charts
  - Frontend: Export buttons (PDF/CSV options) on run detail page
  - Share: Results with non-technical teams, management, and external stakeholders
  - Use: Post-test reporting, compliance documentation, performance reviews

#### 3: Advanced Protocol Support (Phase 2 ✅ Completed)

- **✅ WebSocket Load Testing**: Full implementation with message throughput testing, response validation (exact/regex/jsonpath), variable extraction/injection
- **✅ Connection Persistence**: Per-VU WebSocket connections maintained across entire test duration
- **✅ Connection Pooling**: Reuse connections across multiple routes with same target URL
- **✅ Mixed Scenarios**: Support for both HTTP and WebSocket in pre/post scenarios
- **✅ Failure Tolerance**: Configurable failure percentage threshold for test status determination
- **✅ Warmup Support**: RPS and Workers mode warmup for both HTTP and WebSocket tests

#### 4: Intelligence & Automation

- **Performance Regression Detection**: Automatic detection of performance degradation vs baseline
  - Comparison: Current run against median of last 5 successful runs
  - Flags: Response time, error rate, and throughput per route with % delta
  - Storage: Regression analysis on Run record; visual badge on run cards
  - Alerts: Catches performance bugs early; essential for scheduled runs
  - Use: Continuous monitoring, early warning system, automated alerting

#### 5: Multi-Tenancy & Security

- **Multi-user / Teams with RBAC**: Team-based project management with role-based access control
  - Backend: User table, Team/TeamMember tables, JWT auth, granular project permissions
  - Frontend: Login page, team selector, project sharing dialogs, audit trail UI
  - Collaboration: Enable team members to work on shared projects with defined roles
  - Security: Access control, permission inheritance, audit logging
  - Enterprise: Unlocks team and enterprise use cases; required for production deployment
  - Note: Breaking API change; plan database migration carefully

**Feature Dependencies**: Real-time Dashboard → Regression Detection (uses comparative analysis infrastructure) → Test Sequences unlock advanced testing scenarios → Multi-user enables team collaboration at scale

---

## Development

### Tech Stack
- **Backend**: Go 1.21+, Fiber v3, GORM, PostgreSQL, ClickHouse
- **Frontend**: Python 3.10+, Reflex 0.9.0+, httpx
- **Infrastructure**: Docker, Docker Compose

### Common Commands

**Backend:**
```bash
cd openload_back
make build      # Compile
make run        # Run with hot reload
make test       # Run tests
make clean      # Clean artifacts
```

**Frontend:**
```bash
cd openload_front
reflex compile  # Compile to JS
reflex run      # Start dev server
```

### Code Quality Tools

**Python Linting (Frontend)**
```bash
cd openload_front

# Check all issues
./fix-python.sh --check

# Auto-fix all issues
./fix-python.sh

# Rules enforced:
# - E402: Imports must be at module level (not inside functions/classes)
# - Unused imports detection (Pyflakes)
# - Import sorting and organization (isort)
# - Naming conventions (pep8-naming)
# - Code simplification suggestions
# - Line length: 120 characters
```

**Go Quality (Backend)**
```bash
cd openload_back

# Run tests
make test

# Build and check compilation
make build

# Tests must pass; code must compile without warnings
```

### Testing & Deployment
- Unit tests in both backend and frontend
- Docker Compose for local integration testing
- Auto-migration of database schemas on startup
- Pre-commit code quality checks (Ruff for Python, `go build` for Go)

---

## Contributing

### Backend (Go)
1. Follow clean architecture: Domain → Application → Infrastructure → Delivery
2. Keep domain layer free of external dependencies
3. Implement repository interfaces in infrastructure layer
4. Add protocol runners to `internal/infrastructure/execution/` (implement `domain.execution.Runner`)
5. For scheduled features, implement repos in `internal/domain/scheduled/` and use cases in `internal/application/scheduled/`
6. Register new protocol runners in `cmd/main/main.go`
7. Write tests for domain and application logic
8. Run `make test` before committing; ensure `go build ./...` passes

### Frontend (Python/Reflex)
1. Keep features self-contained: each has state + API + components
2. Add new features under `openload/features/` following the established pattern (e.g., `features/scheduled/`)
3. Add new protocols via `features/load_test/protocols/` (implement `ProtocolPlugin` base class)
4. For scheduled runs, implement list filtering, detail views, and execution history in state and components
5. Use `shared/` for truly shared components (not feature-specific)
6. **All imports must be at module level** (enforced by Ruff E402 rule) — no imports inside functions or classes
7. Use `rx.match()` instead of nested `rx.cond()` for cleaner pattern matching (reduces nesting, improves readability)
8. Run `reflex compile` before committing; must pass with no errors
9. Run `ruff check` before committing; all code quality rules must pass (use `./fix-python.sh --check`)
10. Follow copy-mutate-reassign pattern for list state mutations (use `deepcopy` for nested structures)

---

## Frontend Performance Optimizations

### Memoization Strategy

The frontend uses Reflex's `@rx.memo` decorator to prevent unnecessary re-renders of components. This is critical for performance, especially in lists and heavily-used components.

**What is memoization?**
- Caches component output based on input props
- Skips re-renders when props haven't changed
- Requires type annotations and keyword argument usage
- ⚠️ Only beneficial for components with stable props; avoid for frequently-changing state

**Memoized Components:**
- `action_card()` - Index page cards (stable props)
- `stat_cell()`, `run_card_header()`, `run_card_metadata()`, `run_card_stats_grid()` - Analytics list items
- `formatted_time_cell()`, `main_title()`, `main_description()` - Text/helper components

**Performance Impact:**
- **Analytics List**: Prevents 48-64 stat cell re-renders per page (6-8 cells × 8 cards)
- **Index Page**: Prevents 4 unnecessary card re-renders
- **Note**: Sidebar components intentionally not memoized to avoid flickering (state changes frequently)

**Future Optimizations:**
1. **Strongly-typed Run models** - Would enable memoization of `run_card()` and `scheduled_run_card()`
2. **Chart prop extraction** - Refactor charts to accept data props for memoization of expensive Recharts components
3. **Sub-component extraction** - Further break down large components into independently memoizable pieces

See `MEMOIZATION_OPTIMIZATION.md` for detailed technical documentation.

