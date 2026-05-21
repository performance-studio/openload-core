---
description: "Use when writing, editing, or reviewing Go code in openload_back/. Covers clean-architecture conventions, handler patterns, repository patterns, error handling, testing patterns, and common pitfalls."
applyTo: "openload_back/**/*.go"
---

# Go Conventions — openload-backend

## Module & Layer Imports

Module name: `openload-backend`. Import alias convention — use a short domain prefix:

```go
domanalytics "openload-backend/internal/domain/analytics"
appanalytics  "openload-backend/internal/application/analytics"
infrapgres    "openload-backend/internal/infrastructure/persistence/postgres"
infraexec     "openload-backend/internal/infrastructure/execution"
```

Layer dependency direction: `delivery` → `application` → `domain` ← `infrastructure`.
Never import a higher layer from a lower one (e.g., no application imports from delivery).

## Domain Layer

- Define **only** interfaces, model structs, sentinel errors, and constants — no logic, no DB deps.
- Sentinel errors: `var ErrXxx = errors.New("...")` in `domain/<pkg>/errors.go`.
- Typed validation errors implement `error` interface: `type ValidationError struct { Detail string }`.
- Protocol/mode constants live in `domain/execution/plan.go` — add new ones there, not in infra.

## Application Layer (Use Cases)

Constructor pattern:
```go
func New(repo domX.Repository, ...) *Usecase {
    return &Usecase{repo: repo, ...}
}
```
(`New` for primary use-cases, `NewUseCase` also acceptable — be consistent within a package.)

- Use cases receive domain interfaces, never concrete infra types.
- Return domain model types or DTOs from `application/<pkg>/dto.go`; don't expose infra structs upward.

## Infrastructure Layer

### Repositories (PostgreSQL / GORM)

Constructor: `func New<Name>Repository(db *gorm.DB) *<Name>Repository`.

- Use `gorm.ErrRecordNotFound` → translate to domain sentinel (`domX.ErrNotFound`).
- Omit associations on `Save` to avoid accidental overwrites: `db.Omit("RequestStats", "History").Save(run)`.
- Batch IID resolution: collect unique IDs first, then run 2 queries — never N+1 in a loop.
- Raw indexes: `CREATE INDEX IF NOT EXISTS` in `migrations.go`; GORM `AutoMigrate` will not add them retroactively.

### ClickHouse

Use `infraclickhouse` package (separate from GORM). Never query ClickHouse through GORM.
ClickHouse stores **analytics time-series only**; all metadata stays in PostgreSQL.

- Map rows with a local struct + `gorm:"column:name"` tags (GORM is used as a query builder, not ORM).
- Schema evolution: `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` — not `AutoMigrate`.
- MergeTree tables are always ordered by `(run_id, timestamp)`; don't add secondary indexes unless necessary.
- Use `Nullable(String)` / `Nullable(Float64)` for optional columns; avoid `NULL` for numeric aggregations.

### Runner Registry

Register new protocol runners in `cmd/main/main.go`:
```go
runners.Register("myprotocol", myrunner.New(progressRegistry))
```
Implement `domexec.Runner` interface (`Execute(ctx, plan) (Result, error)`) under
`internal/infrastructure/execution/<protocol>/runner.go`.

## Delivery Layer (HTTP Handlers)

Handler struct pattern:
```go
type FooHandler struct { usecase *appfoo.Usecase }
func NewFooHandler(uc *appfoo.Usecase) *FooHandler { return &FooHandler{usecase: uc} }
```

**Always** route errors through `WriteError(c, err)` — never return raw `fiber.StatusXxx` inline:
```go
result, err := h.usecase.DoThing(id)
if err != nil {
    return WriteError(c, err)   // ← always this
}
return c.JSON(result)
```

To support a new error type, add a case to `internal/delivery/http/handlers/errors.go`; don't handle it in the handler itself.

Register new routes in `internal/delivery/http/router/router.go` (single file, all routes live there).

## Adding a New Domain

1. `internal/domain/<name>/` — interfaces, models, errors
2. `internal/application/<name>/` — usecase, dto
3. `internal/infrastructure/persistence/postgres/<name>_repo.go`
4. `internal/delivery/http/handlers/<name>.go`
5. Wire everything in `cmd/main/main.go` following the existing sequence

## IID vs UUID

- **Projects and services** use sequential human-readable `iid` strings (URL path param: `:project_iid`).
- All other entities use UUID (`run_id`, `dataset_id`, `sequence_id`, `scheduled_run_id`).

## SSRF Protection

Any feature that makes outbound HTTP calls **must** validate the target URL twice:
1. Pre-flight DNS lookup — reject private/loopback IPs.
2. Re-validate at `DialContext` to close the TOCTOU window.

See `internal/application/dataset/usecase.go` → `isSafeURL` + `newSafeHTTPClient` for the reference implementation.

## Response Cache

The 15 s response cache in `server.go` is bypassed for:
- All `/api/v1/runs/*` paths (change during active tests)
- Paths ending in `/progress`
- `/health`

Do not cache endpoints that return live/mutable state. Add a `Next` guard in the cache middleware config if needed.

## Graceful Shutdown

`cmd/main/main.go` stops the cron scheduler first, then calls `server.ShutdownWithTimeout(5s)`.
New background workers must hook into the same signal handler — don't add `os.Exit` calls.

## Testing

- Always call `t.Parallel()` at the top of every test function.
- **Stubs over mocks**: implement domain interfaces as minimal in-file stubs (no mocking library). See `internal/application/analytics/usecase_test.go` for the pattern.
- **Table-driven** for data-coverage cases (e.g., IP validation in `dataset/usecase_test.go`); plain named tests for single-scenario behaviour.
- Keep fixtures inline in the test file; no shared test-data files.
- Test files live next to the source file (`foo_test.go` beside `foo.go`).
