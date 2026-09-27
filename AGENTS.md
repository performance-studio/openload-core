# AGENTS.md — openload-core

**Read `docs/ARCHITECTURE.md` first.** It is one page, and it explains the four kinds of code, the
complete list of ports, and where everything lives. This file is the short version for working in
the repo.

## Two repositories

| Repository | Role | Touch it when |
|---|---|---|
| **openload-core** (this one) | backend, API contract, deployment | the task is about load generation, the API, storage, scheduling or deployment |
| **openload-ui-reflex** | the web UI | the task is about the UI. It is a *replaceable consumer* — never put backend logic there |

## Routing table

| I need to change… | Path |
|---|---|
| a domain type, a port, a sentinel error | `core/<concept>/` |
| the steps of a business action | `app/<concept>/` |
| a protocol's load generation (HTTP/gRPC/WS/sequence/composite) | `adapters/execution/<protocol>/` |
| how run records or history are stored | `adapters/persistence/` |
| how a run is spread across workers | `adapters/fleet/` |
| an endpoint or its request/response shape | `adapters/http/{router,handlers}/` |
| the published API contract | `adapters/http/openapi/spec/openapi.yaml` |
| config / environment variables | `platform/config/config.go` |
| what is wired to what | `cmd/openload/main.go` |
| deployment | `deployment/` |

## Commands

All commands run from the repository root, where the Go module now lives.

| Intent | Command |
|---|---|
| build | `go build ./...` |
| test | `go test ./...` |
| lint | `go vet ./...` |
| run master | `go run ./cmd/openload` |
| run worker | `OPENLOAD_ROLE=worker go run ./cmd/openload` |
| compose, local dev (sibling UI checkout) | `docker compose -f docker-compose.yaml -f deployment/ui.reflex.yaml up -d --build` |
| compose, published UI image | `docker compose up -d` |
| compose, with a fleet | `docker compose -f docker-compose.yaml -f deployment/fleet.yaml up -d --scale openload-worker=4` |

Full suite is ~2 minutes; `platform/database` and `platform/storage/db/postgres` are ~27 s each.

## Architectural rules — these are the point of the repo

1. **Nothing constructs a concrete implementation outside `cmd/openload/main.go`.** No `init()`, no
   package-level singletons. If replacing a component needs edits anywhere else, the seam is wrong.
2. **`app/**` must never import `adapters/**`.** It depends on `core` ports only. This was made true
   deliberately — keep it true.
3. **`core/**` imports nothing but the standard library and other `core` packages.**
4. **Only `cmd/` may import more than one adapter.**
5. **`adapters/apimetrics` owns the `api_request_logs` table** and its migration;
   `adapters/persistence/postgres` must not know that table or that package exists.

## Quirks — do not re-discover these the hard way

- **Every Go file in this repository is CRLF.** Therefore `gofmt -l` lists the entire tree — do **not**
  run `gofmt -w`, and make sure new Go files are CRLF too. Use `go vet` for linting.
- **GORM does not insert an underscore before a digit.** `Errors4xx` maps to `errors4xx`, not
  `errors_4xx`. Raw SQL aliases and `gorm:"column:..."` tags must match.
- **No C toolchain on the development machine** → `go test -race` cannot run locally.
- **Go 1.27** is required; `GOTOOLCHAIN=auto` downloads it on demand.
- `Last7DaysStats()` uses PostgreSQL-specific SQL (`date_trunc`, `INTERVAL`) and must stay wired to
  the Postgres handle.
- The UI image is built on Python 3.14 while the UI's local dev environment is Python 3.11 — a known
  drift, documented in the UI repository.

## Before opening a PR

Run one command:

```pwsh
./scripts/verify.ps1
```

It runs `go build ./...`, `go vet ./...` and `go test ./...`, then the three architecture checks:
`check-layering.ps1`, `check-ports.ps1` and `check-contract-drift.ps1`. CI
(`.github/workflows/ci.yaml`) calls that same script, so a local pass and a green check mean the same
thing rather than being two lists that drift apart.

One of those checks is a contract gate: if you add a route, `check-contract-drift.ps1` fails until
`adapters/http/openapi/spec/openapi.yaml` documents it. That is deliberate - the UI lives in another
repository, and the spec is the only part of this one it can read.