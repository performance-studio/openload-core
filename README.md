# OpenLoad

A full-stack load-testing analytics platform that helps teams measure, visualize, and optimize API performance under load.

## What is OpenLoad?

OpenLoad is a modern load-testing analytics tool designed to:
- **Create and manage load tests** for HTTP and gRPC services
- **Organize tests** by projects and services for better scalability tracking
- **Capture detailed metrics** from test runs (response times, throughput, error rates)
- **Visualize performance trends** with percentile-based analytics (p50, p75, p95, p99)
- **Track historical data** to compare performance across test runs

## Quick Start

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
- **Extensibility**: Plugin registry pattern for protocol runners (HTTP, gRPC, more can be added)
- **Location**: `openload_back/`

### Frontend (Python/Reflex) — Feature-Based Modular Architecture
- **Framework**: Reflex (reactive Python web framework)
- **Architecture**: Feature modules own state + API + components (projects, services, analytics, load_test)
- **Shared Layer**: Common UI components, utilities, constants
- **Plugins**: Protocol plugins for HTTP, gRPC (extensible for GraphQL, SOAP, etc.)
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
- Support for HTTP and gRPC testing protocols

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
- Export analytics data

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
│   │   │   ├── execution/      # Protocol runners (HTTP, gRPC, pluggable)
│   │   │   └── persistence/    # PostgreSQL, ClickHouse repos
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
│   │   │   └── load_test/      # Load testing (with protocol plugins)
│   │   └── pages/              # Thin routing layer
│   └── requirements.txt        # Python dependencies
│
└── docs/                       # Documentation
    ├── BACKEND_REFACTOR_COMPLETE.md    # Backend architecture details
    ├── FRONTEND_REFACTOR_COMPLETE.md   # Frontend architecture details
    └── FRONTEND_REFACTOR_PLAN.md       # Frontend refactor design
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
- ✅ Load test creation and execution (HTTP, gRPC protocols)
- ✅ Response time analytics with percentiles (p50, p75, p95, p99)
- ✅ Single-run metrics dashboard and charts
- ✅ **Backend refactored** to clean architecture with DDD (domain → application → infrastructure → delivery)
- ✅ **Frontend refactored** to modular feature-based architecture (core → shared → features)
- ✅ **Protocol plugin system** for extensible protocol support

### In Progress / Planned
- 🚧 **Run History**: Browse and compare past test executions
- 📅 **Service URL Editing**: Modify HTTP URLs and gRPC methods without recreating services
- 📊 **Advanced Filtering**: Filter analytics by time range, error type, endpoint
- 📈 **Trend Analysis**: Automatic anomaly detection and performance degradation alerts
- 🔐 **Authentication**: User accounts and team management
- 📤 **Data Export**: CSV/JSON export of analytics
- 🔄 **Scheduled Tests**: Automated periodic load testing
- 🔌 **New Protocols**: GraphQL, SOAP, WebSocket (plugin system ready)

---

## Development

### Tech Stack
- **Backend**: Go 1.21+, Fiber v3, GORM, PostgreSQL, ClickHouse
- **Frontend**: Python 3.10+, Reflex, httpx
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

### Testing & Deployment
- Unit tests in both backend and frontend
- Docker Compose for local integration testing
- Auto-migration of database schemas on startup

---

## Contributing

### Backend (Go)
1. Follow clean architecture: Domain → Application → Infrastructure → Delivery
2. Keep domain layer free of external dependencies
3. Implement repository interfaces in infrastructure layer
4. Add protocol runners to `internal/infrastructure/execution/` (implement `domain.execution.Runner`)
5. Write tests for domain and application logic
6. Run `make test` before committing; ensure `go build ./...` passes

### Frontend (Python/Reflex)
1. Keep features self-contained: each has state + API + components
2. Add new features under `openload/features/` following the established pattern
3. Add new protocols via `features/load_test/protocols/` (implement `ProtocolPlugin`)
4. Use `shared/` for truly shared components (not feature-specific)
5. Run `reflex compile` before committing; must pass with no errors
6. Follow copy-mutate-reassign pattern for list state mutations

