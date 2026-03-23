# OpenLoad Backend (Go)

Go analytics API for OpenLoad, structured in a clean-architecture style.

## Layout

- `cmd/main` - application bootstrap
- `config` - environment-driven configuration
- `internal/controller/http` - Fiber handlers, routes, and server wiring
- `internal/entity` - domain entities and domain errors
- `internal/usecase` - business logic and repository interfaces
- `internal/usecase/repo/gorm` - GORM-backed repository implementation
- `internal/importer` - CSV import logic for load-test results
- `pkg/storage/db` - database driver adapters

## API Contract

The backend preserves the Python API used by the Reflex frontend:

- `GET /health`
- `GET /api/v1/analytics`
- `GET /api/v1/runs`
- `GET /api/v1/runs/:run_id`
- `GET /api/v1/runs/:run_id/history`
- `GET /api/v1/runs/:run_id/request-stats`

## Stack

- Fiber v3
- GORM
- PostgreSQL

## Configuration

- `HOST` default: `0.0.0.0`
- `PORT` default: `8182`
- `DATABASE_URL` default: `postgres://openload:openload@localhost:5432/openload?sslmode=disable`
- `RESULTS_DIR` default: `../results`


## Quick Start

```bash
make tidy
make test
make run
```

For Docker deployment, `docker compose up -d --build` now starts Postgres automatically.

## Notes

- On startup the backend auto-migrates the schema.
- If the database is empty, it imports Locust-style CSV data from `RESULTS_DIR`.
- Empty `results/` is valid; the API returns empty arrays.
- The analytics list response keeps `has_report` because the current Reflex UI uses it.
