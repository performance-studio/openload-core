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

### With Docker (Recommended)
```bash
cd deployment/
docker compose up -d
```

Then open your browser:
- **Frontend**: http://localhost:8180
- **Backend Health**: http://localhost:8182/health

### Local Development (Manual)

**Backend** (from `openload_back/`):
```bash
make run  # Starts Fiber server with live reloading
```

**Frontend** (from `openload_front/`):
```bash
pip install -r requirements.txt
reflex run  # Starts Reflex dev server (auto-compiles on change)
```

See [CLAUDE.md](CLAUDE.md) for detailed build/test commands.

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

### Backend (Go)
- **Framework**: Fiber v3 HTTP server
- **Database**: PostgreSQL for metadata, ClickHouse for analytics
- **Architecture**: Clean architecture (entity → usecase → repository → handler)
- **Location**: `openload_back/`

### Frontend (Python/Reflex)
- **Framework**: Reflex (reactive Python web framework)
- **State Management**: Centralized state classes in `states/`
- **API Client**: Synchronous httpx wrapper for backend endpoints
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
├── deployment/            # Docker Compose setup
├── openload_back/         # Go backend (Fiber API)
│   ├── cmd/main/          # Entry point
│   ├── internal/
│   │   ├── entity/        # Domain models
│   │   ├── usecase/       # Business logic
│   │   └── controller/    # HTTP handlers & routes
│   └── Makefile           # Build commands
│
├── openload_front/        # Python frontend (Reflex)
│   ├── states/            # State management
│   ├── pages/             # Routed pages
│   ├── service/           # API client layer
│   └── components/        # Reusable UI
│
└── CLAUDE.md              # Detailed dev guide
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

### Current State (MVP)
- ✅ Project and service management
- ✅ Basic load test creation and execution
- ✅ Response time analytics with percentiles
- ✅ Single-run metrics dashboard

### In Progress / Planned
- 🚧 **Run History**: Browse and compare past test executions
- 📅 **Service URL Editing**: Modify HTTP URLs and gRPC methods without recreating services
- 📊 **Advanced Filtering**: Filter analytics by time range, error type, endpoint
- 📈 **Trend Analysis**: Automatic anomaly detection and performance degradation alerts
- 🔐 **Authentication**: User accounts and team management
- 📤 **Data Export**: CSV/JSON export of analytics
- 🔄 **Scheduled Tests**: Automated periodic load testing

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

## API Overview

**Base URL**: `http://localhost:8182/api/v1`

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/projects` | GET/POST | List or create projects |
| `/projects/:id` | GET/PUT/DELETE | Get, update, or delete a project |
| `/projects/:id/services` | GET/POST | List or create services |
| `/projects/:id/services/:sid` | GET/PUT/DELETE | Manage a service |
| `/runs` | GET/POST | List or create test runs |
| `/runs/:id` | GET | Get run details |
| `/runs/:id/request-stats` | GET | Get detailed request statistics |

See [CLAUDE.md](CLAUDE.md) for full API contract.

---

## Contributing

1. Read [CLAUDE.md](CLAUDE.md) for architecture and coding patterns
2. Follow the clean architecture structure (entity → usecase → repo → handler)
3. Write tests for new features
4. Use Docker Compose for local testing

---

## Support

For detailed architectural decisions, patterns, and troubleshooting, see [CLAUDE.md](CLAUDE.md).

For build issues and fixes, check `docs/` directory.
