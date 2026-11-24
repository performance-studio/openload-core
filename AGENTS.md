# AGENTS.md — openload-core

> Русская версия, подробнее: [`docs/architecture-ru.md`](docs/architecture-ru.md) — архитектура, развёртывание,
> флот, что проверено вживую и какие долги остались. Русские пользовательские руководства: [`docs/ru/README.md`](docs/ru/README.md).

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
| migrate databases | `go run ./cmd/openload migrate` |
| run master | `go run ./cmd/openload serve` |
| standalone CLI | `go run ./cmd/openloadctl run --config openload-run.json` |
| run worker | `OPENLOAD_ROLE=worker go run ./cmd/openload` |
| integration image pair | `make integration` |
| standalone CLI integration | `make integration-cli` |
| compose, release images | `docker compose up -d` |
| compose, local source | `docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build` |
| compose, a different UI | `UI_CONTEXT=../openload-my-ui docker compose -f docker-compose.yaml -f docker-compose.dev.yaml up -d --build` |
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

- **Go files are LF in Git.** `.gitattributes` normalises text to LF in the index; a Windows checkout
  with `core.autocrlf=true` writes CRLF to the working tree. Do not commit CRLF Go files.
- **About 50 older Go files are not `gofmt`-clean.** Do **not** run `gofmt -w .` on the tree. Keep the
  lines you add `gofmt`-clean, leave unrelated formatting alone, and use `go vet` for linting.
- **GORM does not insert an underscore before a digit.** `Errors4xx` maps to `errors4xx`, not
  `errors_4xx`. Raw SQL aliases and `gorm:"column:..."` tags must match.
- **No C toolchain on the development machine** → `go test -race` cannot run locally.
- **Go 1.27** is required; `GOTOOLCHAIN=auto` downloads it on demand.
- `Last7DaysStats()` uses PostgreSQL-specific SQL (`date_trunc`, `INTERVAL`) and must stay wired to
  the Postgres handle.
- The UI uses Python 3.14 in local development, CI, and its container image.
- `cmd/openloadctl` generates load locally. It never delegates execution to the backend or worker fleet.
- MCP uses a separate opt-in listener on port 8183 and remains read-only by default.

## Before opening a PR

Run one command:

```sh
./scripts/verify.sh          # Linux and macOS
.\scripts\verify.ps1         # Windows
make verify                  # any platform with make
```

They all run the same program, `go run ./tools/checks`: `go build ./...`, `go vet ./...` and
`go test ./...`, then the three architecture checks - layering, ports and contract. The rules are Go
source in `tools/checks` rather than one script per platform, so Linux, macOS and Windows cannot drift
into enforcing subtly different things, and CI (`.github/workflows/ci.yaml`) calls `scripts/verify.sh`
so that a local pass and a green check mean the same thing.

One of the checks is a contract gate: routes, request bodies, and success response bodies must be
documented in `adapters/http/openapi/spec/openapi.yaml`. The UI lives in another repository, and the
spec is the only part of this one it can read. To run one rule on
its own: `go run ./tools/checks layering` (or `ports`, or `contract`).

The shebang in `scripts/verify.sh` requires LF line endings, which `.gitattributes` enforces: the
Windows default is to check out text as CRLF, and a CRLF shebang dies on Linux with
"bad interpreter: /bin/sh^M".