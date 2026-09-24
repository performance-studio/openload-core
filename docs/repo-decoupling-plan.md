# OpenLoad — Repo Decoupling Plan

> **SUPERSEDED (v1) — read `pluggable-architecture.md` instead.**
>
> The goal changed: substitutability and legibility, not maximum distribution. This document is kept
> as the record of (a) the measurements in §1 — still valid and still cited by the successor plan —
> and (b) the **rejected alternative**, so the 7-repo tradeoff is not re-litigated later.
>
> Still-valid content: §1 measurements, §3 dependency rules, §6.1 routing table, §6.2 cross-repo
> runbook (kept for the day a real service boundary appears). Everything about the 7-repo target,
> the umbrella repo, `go.work` and the pin matrix is superseded.

> Original goal: split the current monorepo into small, independently versioned repos
> (frontend / load mechanisms / APIs / CRUDs) plus one **integration repo** that
> pins and wires everything.

Status: superseded proposal. Nothing in this document has been executed.

---

## 0. TL;DR

| Decision | Recommendation |
|---|---|
| Repo count | **7** (6 code + 1 umbrella). Not 12. |
| Cut axis | **Vertical slices** (own your handlers + use cases + repos), *not* horizontal layers |
| "APIs as a repo" | Realize it as an **API platform** repo (`openload-core/platform`) + per-slice handlers. A per-endpoint API repo is a distributed monolith — see §4 |
| Runtime topology | **Unchanged in Stage A**: one master binary + N worker binaries, one Postgres, one ClickHouse. Multi-repo is a *source* split, not a *deployment* split |
| Migration | **Strangler, incremental**, using `go.work` so monorepo and new modules coexist per-package. No big-bang cut |
| Agent enablement | 20 concrete artifacts (§6) — routing table, `repos.yaml`, guardrail checks, runbook. Without them, N repos fragments an agent's context instead of focusing it |
| Effort | ~3–5 weeks single dev + agent; ~2 weeks if the phases are parallelized |

---

## 1. Current state (measured, not assumed)

Facts collected from the working tree on `feat/distributed-load-generation`:

| Fact | Value |
|---|---|
| Git remote | `github.com/performance-studio/openload` (single repo, no submodules) |
| Backend module | `openload-backend`, Go 1.27.0, Fiber v3.5.0, GORM (Postgres + ClickHouse) |
| Backend size | ~41k LOC Go / ~180 files |
| Frontend | Reflex `0.9.8.post1`, Python 3.11, ~24k LOC / ~100 files |
| Binary roles | Already **two roles, one binary**: `cfg.IsWorker()` → `runWorker()` (`cmd/main/worker.go`) |
| HTTP surfaces | **Two already**: public `:8182` (53 routes) and fleet control plane `:9090` (`internal_server.go`) |
| API contract | `internal/delivery/http/openapi/spec/openapi.yaml`, 1053 lines, hand-written, `//go:embed`-ed, served at `/swagger` behind `ENABLE_SWAGGER` |
| Fleet API | 8 endpoints (`register`, `heartbeat`, `digest`, `result`, `fleet-info`, `start-shard`, `cancel-shard`, `status`) — **absent from the OpenAPI spec** |
| Frontend↔backend coupling | HTTP only, `BACKEND_URL` env (default `http://openload-backend:8182`), sync `httpx` behind `asyncio.to_thread` |
| Contract duplication | Backend DTOs and frontend models are maintained **by hand** in both (`shared/models/`, `core/entities/`) — no generator, no drift check |
| CI | **None.** Only `.pre-commit-config.yaml` (ruff) |
| Agent config today | `.github/copilot-instructions.md` (graphify-first), `.github/instructions/{go,python}.instructions.md`, `CLAUDE.md` |
| Knowledge graph | `graphify-out/` — 4796 nodes, 10510 edges, 331 communities |
| Deployment | root `docker-compose*.yaml` + `deployment/{docker-compose,Dockerfile.backend,Dockerfile.frontend,kubectl-*.yaml}` |

### 1.1 Measured internal dependency graph

From `go list -f '{{.ImportPath}}|{{range .Imports}}...'` (internal edges only):

```
domain/{analytics,dataset,execution,fleet,project,scheduled,sequence}   >> (nothing)   ✅ pure
pkg/randutil, pkg/storage/db/*                                          >> (nothing)   ✅ pure

infrastructure/execution        >> domain/execution
infrastructure/execution/http   >> domain/*, execution, autoscale, helpers/*, sequence
infrastructure/execution/grpc   >> domain/*, execution, helpers/{injector,ramp}, sequence
infrastructure/execution/ws     >> domain/*, execution, helpers/*, execution/http, sequence
infrastructure/execution/composite >> domain/*, execution, helpers/injector, execution/http
infrastructure/fleet            >> domain/{analytics,execution,fleet}, execution, execution/http

application/analytics   >> domain/*, infrastructure/execution, infrastructure/fleet     ⚠️
application/dataset     >> domain/{dataset,project}, pkg/randutil
application/project     >> domain/project
application/sequence    >> domain/{project,sequence}
application/scheduled   >> application/analytics, domain/{project,scheduled}            ⚠️

infrastructure/persistence/postgres >> domain/*, infrastructure/apimetrics               ⚠️
infrastructure/persistence/clickhouse >> domain/analytics
infrastructure/scheduler >> application/{analytics,scheduled}, domain/scheduled
infrastructure/storage/s3 >> config, domain/analytics
config                  >> domain/fleet                                                 ⚠️
delivery/http/handlers  >> 5 use cases + apimetrics + execution + fleet + scheduler      ⚠️ god package
```

**What this proves:** the *load mechanisms* (`infrastructure/execution/**`, `infrastructure/fleet`) already depend on nothing but `domain/*` and each other. That cut is free. The CRUD slices are also already clean. The four ⚠️ edges are the only things standing between this monorepo and a clean split — and they are small, fixable leaks (§5 Phase 0).

### 1.2 Where the size actually is

| Area | LOC | Share |
|---|---|---|
| `infrastructure/execution` (runners, helpers, registry, autoscale) | 15 865 | 38% |
| `infrastructure/fleet` | 3 841 | 9% |
| `application/analytics` | 4 148 | 10% |
| `application/dataset` | 2 990 | 7% |
| `delivery/http` (+handlers) | 3 241 | 8% |
| `infrastructure/persistence` | 2 670 | 6% |
| everything else | ~13 200 | 32% |

The engine is nearly half the backend. It is also the most isolated. That is why it is Phase 3 and not Phase 6.

---

## 2. Target topology

```
                       ┌──────────────────────────┐
                       │  openload-contract       │  no code, no deps
                       │  OpenAPI + fleet API +   │  semver-tagged
                       │  WS progress JSON Schema │  generated Go/Py clients
                       └────────────┬─────────────┘
                                    │ (generated clients only)
        ┌───────────────────────────┴───────────────────────────┐
        │                                                       │
┌───────▼──────────────┐                            ┌───────────▼────────────┐
│ openload-core        │  domain types, ports,      │ openload-frontend      │
│ (Go module)          │  config, platform kit      │ (Reflex app)           │
│                      │  (fiber bootstrap, zap,    │ pages/ states/ core/api│
│                      │   db open/migrate, paging, │ consumes generated Py  │
│                      │   error envelope)          │ models + BACKEND_URL   │
└───────┬──────────────┘                            └────────────────────────┘
        │
┌───────▼──────────────┐        ┌──────────────────────┐
│ openload-engine      │◄───────┤ openload-catalog     │
│ LOAD MECHANISMS      │        │ CRUDs                │
│ runners: http/grpc/  │        │ projects, services,  │
│ ws/sequence/composite│        │ datasets, sequences  │
│ injector, ramp,      │        │ + their postgres     │
│ autoscale, progress  │        │ repos + migrations   │
│ registry, fleet      │        │ + their handlers     │
│ coordinator + worker │        └──────────┬───────────┘
│ cmd/openload-worker  │                   │
└──────────────────────┘                   │
        ▲                                  │
        │      ┌───────────────────────────▼───────────┐
        └──────┤ openload-controlplane                 │
               │ ANALYTICS / RUNS / SCHEDULER / API    │
               │ application/{analytics,scheduled}     │
               │ persistence/{clickhouse, runs+shards} │
               │ scheduler, s3 archiver, apimetrics    │
               │ delivery/http (public surface)        │
               │ cmd/openload-master   ← composition   │
               └───────────────────────────────────────┘

               ┌──────────────────────────────────────────┐
               │ openload-workspace  (THE UMBRELLA)       │
               │ repos.yaml, go.work, submodules/pins,    │
               │ compose, k8s, e2e/, contract-tests/,     │
               │ scripts/, merged graphify graph,         │
               │ AGENTS.md + ADRs + runbooks              │
               └──────────────────────────────────────────┘
```

### 2.1 Repo spec sheets

#### R1 `openload-contract` — the artifact everything else agrees on
- **Owns:** `openapi.yaml` (public API), `fleet-api.yaml` (internal control plane), `schemas/` (JSON Schema for Run, Project, Service, Dataset, Sequence, ScheduledRun, ExecutionPlan, ProgressSnapshot), `breaking/` (machine-readable breaking-change flags), `CODEOWNERS`.
- **Publishes:** semver tags `v1.x.y` + generated `clients/go/`, `clients/python/` (pydantic v2) as release artifacts, plus a conformance test suite.
- **Depends on:** nothing.
- **Why separate:** it is the only file both sides of the system must agree on. Today the fleet API is *undocumented* and the DTOs are hand-duplicated — that class of bug is the #1 source of cross-repo waste.

#### R2 `openload-core` — shared kernel
- **Owns:** all 7 `internal/domain/*` packages, `pkg/randutil`, `config/`, plus a new `platform/` (extracted from `delivery/http/server.go`: middleware stack, zap bootstrap, `fiber.ListenConfig{DisableStartupMessage}`, db open/migrate helpers, pagination, error envelope).
- **Depends on:** R1 (generated types where they overlap wire format).
- **Rule:** may never import engine, catalog or controlplane.

#### R3 `openload-engine` — load mechanisms (your point 2: "apart load mechanisms")
- **Owns:** `infrastructure/execution/**` (registry, progress registry, context manager, helpers/{injector,ramp,status}, http, grpc, websocket, sequence, composite, autoscale), `infrastructure/fleet/**`, `cmd/openload-worker`.
- **Depends on:** R2 only. Verified: execution imports only `domain/*` + siblings.
- **Exports:** `Registry`, `Runner` port, `Coordinator`, `Worker`, `ProgressRegistry`, `RunContextManager`.
- **Why separate:** it is 48% of the backend, it is the only part that must scale horizontally, and it already has its own binary role and its own network protocol.

#### R4 `openload-catalog` — CRUDs (your point 2: "CRUDS")
- **Owns:** `application/{project,dataset,sequence}`, their postgres repositories, their HTTP handlers, `migrations/postgres/catalog/`.
- **Depends on:** R2.
- **Exports:** repositories that satisfy *consumer-defined* interfaces (`ProjectReader`, `DatasetReader`, `SequenceStore`).

#### R5 `openload-controlplane` — APIs + orchestration
- **Owns:** `application/{analytics,scheduled}`, `infrastructure/persistence/{clickhouse, postgres runs+shards}`, `infrastructure/scheduler`, `infrastructure/storage/s3`, `infrastructure/apimetrics`, `delivery/http/{server,router,handlers}`, `cmd/openload-master`.
- **Depends on:** R2, R3, R4 (composition root only — see §4.2).
- **Why it holds the public API:** handlers are 1:1 with use cases. Splitting them apart means every feature touches two repos for zero isolation gain.

#### R6 `openload-frontend`
- **Owns:** the whole Reflex app (`openload/`), `rxconfig.py`, `ruff.toml`, `requirements*.txt`, `tests/`, heroku-style deploy files.
- **Depends on:** R1 generated Python models (replaces hand-written `shared/models` + `core/entities` duplication).
- **Note:** a Reflex app is *not* a static SPA — it ships its own Python event backend and websocket. "Frontend repo" still means a running service.

#### R7 `openload-workspace` — the integration repo (your point 3)
- **Owns:** `repos.yaml`, `go.work`, `scripts/`, `docker-compose*.yaml`, `deployment/`, `e2e/`, `contract-tests/`, `docs/{adr,runbooks}`, `.github/workflows/`, merged `graphify-out/`, `AGENTS.md`, `.devcontainer/`.
- **Contains no product code.** It contains *pins, glue and verification*.

---

## 3. Dependency rules (enforced, not aspirational)

| # | Rule | Enforced by |
|---|---|---|
| 1 | `core` must not import `engine`, `catalog`, `controlplane` | `scripts/check-layering.sh` |
| 2 | `engine` must not import `catalog`, `controlplane`, or any `persistence/*` | same |
| 3 | `catalog` must not import `engine` or `controlplane` | same |
| 4 | Only `controlplane/cmd/*` may import `catalog`'s concrete repos | same |
| 5 | Only generated code may import `contract/clients/*` | same |
| 6 | `frontend` may only reach the backend over HTTP | contract-tests |
| 7 | No repo may hand-edit generated clients | CI regenerates + diffs (§6 A11) |

Rule 3 is the one that keeps the graph acyclic: `catalog` will *want* a runner from `engine` ("save then run a dataset") — the answer is that `controlplane` orchestrates that, not `catalog`.

---

## 4. The honest tradeoff: slices vs layers

You asked for **"apart load mechanisms, apart APIs, apart CRUDS"**. Two of those three are clean cuts. The third needs a decision.

### 4.1 Why a cross-repo *layer* split is a trap
Splitting by layer — `handlers` in repo A, `use cases` in repo B, `repositories` in repo C — turns **one** code change into **three** coordinated releases. Adding a field to `CreateRunRequest` would touch: contract → DTO mapping repo → use case repo → repository repo. Every one of those hops is a version bump, a CI run, and a place to get stuck half-migrated. This is a distributed monolith: distribution costs paid, isolation benefits not received.

### 4.2 What we do instead

| Your requirement | How it is honored | Where |
|---|---|---|
| "apart load mechanisms" | ✅ literal — `openload-engine`, its own repo, own binary, own protocol | R3 |
| "apart CRUDS" | ✅ literal — `openload-catalog` owns project/service/dataset/sequence end-to-end | R4 |
| "apart APIs" | ⚠️ reinterpreted — the **API platform** is its own module (`core/platform`: middleware, error envelope, pagination, OpenAPI serving, request logging, DTO mapping helpers); the **API surface** stays with the slice that owns the resource | R2 + R4/R5 |

If you truly want a standalone API repo, it is only coherent as a **BFF/gateway**: `openload-api` holds router + auth + rate limiting + request/response mapping and *no* business logic, with all use cases injected as interfaces. That is a legitimate architecture — but it requires Stage B (catalog and controlplane become real HTTP services, §5.7), because otherwise the "API repo" is importing every other repo's use cases anyway. Cost: 2 of 7 repos touched for every new endpoint. Recommendation: **don't, unless you also want Stage B.**

### 4.3 Library split vs service split

| | **Stage A — library split** (recommended) | **Stage B — service split** (optional, later) |
|---|---|---|
| What ships | Same 2 binaries: `openload-master`, `openload-worker` | 4+ services, independent deployment |
| Cross-repo calls | In-process, via ports wired in `cmd/openload-master` | gRPC/HTTP between services |
| Gains | Independent evolution, ownership, CI, graph scoping, agent focus | Independent scaling/deploy of CRUD vs analytics vs engine |
| Costs | Repos must move together at wire time | Network failure modes, distributed transactions, N deploy pipelines, tracing |
| When | Now | Only when a specific service needs to scale/deploy independently — the engine already does (workers) |

**Recommendation: Stage A now.** The engine gets Stage B for free *already* (the fleet protocol is a service boundary — workers are separate processes). The CRUD/analytics read paths do not need it.

---

## 5. Migration plan (strangler, no big bang)

The single most important technique: `go.work` lets the monorepo and the new modules coexist **per package**. You do not need a freeze window, a squash, or a rewrite. Each phase below leaves `master` green.

> Shared prerequisite for extracting history: use `git filter-repo` on a **scratch clone** (never on the live repo). `git subtree split` is the built-in fallback if `filter-repo` isn't installed.

### Phase 0 — make the split possible (in the current repo, 2–3 days)
Nothing leaves yet. This phase removes the four ⚠️ edges from §1.1 — without it, the split just relocates the tangle.

- **0.1 Extract the contract.** Move `openapi.yaml` to `contract/openapi.yaml`; **add the 8 fleet endpoints** to a second spec (`contract/fleet-api.yaml` — they are undocumented today); add `schemas/progress_snapshot.schema.json`; document the versioning policy.
- **0.2 Kill `application/analytics → infrastructure/*`.** Declare consumer ports in the application package (`PlanRunner`, `RunCoordinator`, `DatasetReader`) and move the concrete wiring to `main.go`. This is the single most valuable prep step.
- **0.3 Kill `persistence/postgres → apimetrics`.** Move the metrics table model into the collector package or into a shared `schema` package.
- **0.4 Relax `config → domain/fleet`.** Move the fleet config struct into `domain/fleet`, or have config return a plain struct.
- **0.5 Stand up CI in the monorepo.** There is *no* workflow today. A multi-repo split without CI is unmanageable — this must exist before Phase 1.
- **0.6 Land the guardrail scripts** (`check-layering`, `check-contract-drift`, `check-pins`). They work on package prefixes inside a single module too, so they are already meaningful here.
- **0.7 Write `docs/adr/0001-split-boundaries.md`** capturing §2–§4, including the rejected layer-split alternative.

**Exit criteria:** `go build ./...`, `go test ./...`, `go vet`, `ruff`, `pytest`, layering check, drift check — all green. **Rollback:** revert the branch; no repos created, no history touched.

### Phase 1 — `openload-contract` + `openload-core` (3–4 days)
- Create `openload-contract` from `contract/`; tag `v0.1.0`; add `openapi-generator` config producing a Go client + pydantic v2 models; CI regenerates and fails on diff.
- Create `openload-core` from `openload_back/internal/domain`, `openload_back/pkg`, `openload_back/config`, plus the newly extracted `platform/`. Module path `github.com/performance-studio/openload-core`.
- **Adopt it in the monorepo immediately** via `go.work` with a `use ../openload-core` directive; delete the duplicated directories from the monorepo one package at a time; import paths rewritten mechanically.
- Publish `v0.1.0` tags for both.

**Exit criteria:** monorepo builds with `use` directives and no `internal/domain` directory; both repos have CI + `AGENTS.md`. **Rollback:** drop the `go.work` `use` line, restore the local dirs from git.

### Phase 2 — `openload-frontend` (1–2 days, proves the pipeline)
- Extract `openload_front/` + `deployment/Dockerfile.frontend` with history.
- Replace hand-written `shared/models` + `core/entities` with the generated models from R1. This is where drift stops.
- Create `openload-workspace` as a skeleton here — it must exist to hold the first pins.

**Exit criteria:** frontend CI green in its own repo; contract-tests pass against the monorepo backend; compose in the umbrella boots frontend + backend. **Rollback:** the frontend repo is additive; the monorepo copy still builds.

### Phase 3 — `openload-engine` — the load mechanisms (3–5 days)
- Extract `internal/infrastructure/execution/**`, `internal/infrastructure/fleet/**`, `cmd/main/worker.go` → `cmd/openload-worker`.
- Verify against §3 rules 1–2; the measured graph says this is mechanical.
- Publish `v0.1.0`; monorepo adopts via `go.work` and drops the local copies.

**Exit criteria:** `openload-worker` builds from the engine repo alone; fleet e2e (master + 2 workers, one composite run with sub-runs) passes from the umbrella. **Rollback:** same `go.work` unwind as Phase 1.

### Phase 4 — `openload-catalog` + `openload-controlplane` — CRUDs vs API (5–8 days)
The hard phase. Two repos in one step, because they are the two halves of one composition root.

- `catalog` = project/service/dataset/sequence: use cases, postgres repos, handlers, migrations. Tag `v0.1.0`.
- `controlplane` = analytics, runs, scheduled, scheduler, clickhouse, s3, apimetrics, public HTTP surface, `cmd/openload-master`. Depends on catalog **only at the composition root**.
- **Migration ownership decision (must be written down):** catalog owns the SQL for its tables and ships it as an embeddable package (`catalog/migrations`); controlplane owns the single migration *runner* and executes catalog's embedded set. One runner, clean ownership, no migration race. Publish a table-ownership table in `openload-contract`.
- Delete `openload_back/` from the monorepo. This is the cutover: the monorepo's `master` branch is now empty — decide then whether the monorepo is archived or becomes the umbrella (recommended: **archive it read-only**, and let the umbrella be a fresh repo, so history stays clean and the "where do I look?" question has one answer).

**Exit criteria:** full e2e suite green from the umbrella with all deps pinned *by tag* (not by `go.work` — prove the released path works). **Rollback:** keep the monorepo branch until this passes; it is the last irreversible step.

### Phase 5 — complete the umbrella (2–3 days)
`repos.yaml`, `go.work`, `scripts/bootstrap.*`, compose, k8s manifests, `contract-tests/`, `e2e/`, merged graphify graph, ADRs, runbooks, CI pin matrix (§6).

### Phase 6 — release engineering (2–3 days)
Per-repo tag → build → release workflow. Go modules consumed by tag. Frontend consumed by pinned git ref or published package. Umbrella nightly job: build the whole pin matrix + run e2e + contract-tests, and open an auto-bump PR when a repo tags.

### 5.7 Stage B, if you ever want it
Only these two are worth it:
1. **Engine as a service** — already true (workers). The master's *coordinator* could move into a standalone `openload-orchestrator` so the public API can be restarted without touching running load tests.
2. **Analytics read path as a service** — heavy ClickHouse queries behind `/api/v1/runs*` are the one thing likely to need independent scaling.
Everything else stays in-process. Put a gRPC port behind the existing `core` ports; the call sites do not change.

---

## 6. What the AI agent needs (the core of this plan)

A 7-repo split **without** the artifacts below makes an agent *worse*, not better: the agent can no longer `grep` once, and it burns its context window discovering which repo owns what. The rule of thumb:

> Every repo boundary adds a question the agent must answer *before* it can work. Each such question must be answerable by **one file read or one command**, or the boundary is a net loss.

### A. The 20 artifacts

#### Navigability — "where does this live?"

| # | Artifact | Path (umbrella) | Why the agent needs it |
|---|---|---|---|
| A1 | **Routing table** `AGENTS.md` | `AGENTS.md` (+ mirrored in every repo) | Maps *task → repo → glob → command*. This is the highest-leverage file in the whole plan. Must be ≤200 lines and exhaustive. See template in §6.1. |
| A2 | **`repos.yaml`** machine-readable map | `repos.yaml` | Name, remote, pinned ref, module path, language, `owns:`, `consumes:`, `commands:`. `repos.yaml` is the *source of truth*; A1 is its prose view. Scripts read it; the agent greps it. |
| A3 | **Per-repo `AGENTS.md`** | `<repo>/AGENTS.md` | Local: own/never-import, exact build/test commands, quirks (CRLF + no `gofmt -w`, `errors4xx` GORM quirk, no `-race` — no C toolchain locally, no node/bun so `reflex compile` is Docker-only). |
| A4 | **Per-repo `docs/architecture.md`** | `<repo>/docs/` | ≤1 page: this repo's exported ports, its consumers, its tables. Cheaper than making the agent infer it from code. |
| A5 | **Merged cross-repo knowledge graph** | `graphify-out/` | graphify merges multiple repos into one graph (`/graphify <url1> <url2> …`). Keep the existing `graphify-first` rule from `.github/copilot-instructions.md` and extend it: *"query the merged graph before reading source"*. Also `graphify-out/wiki/index.md` for broad navigation. Per-repo graphs stay in each repo. |
| A6 | **graphify MCP server** | umbrella config | `graphify <path> --mcp` exposes the graph as tool calls, so the agent does not shell out for every "where is X". |

#### Executability — "can I build and run it?"

| # | Artifact | Path | Why |
|---|---|---|---|
| A7 | **`go.work`** | `go.work`, `go.work.sum` | The single most important enabler: all 4 Go modules resolve to sibling checkouts, so one `go build ./...` compiles the whole system across repo boundaries with **no publish round-trip**. The agent can make a cross-repo change and verify it in one step. |
| A8 | **One command per intent** | root `Makefile` / `Taskfile` | `make bootstrap`, `make test`, `make lint`, `make e2e`, `make brief`. Agents guess badly; give them exactly one entry point. |
| A9 | **`scripts/bootstrap.ps1` + `.sh`** | `scripts/` | Clones/checkouts every repo at its pinned ref into a **fixed layout** (`~/src/openload/{workspace,core,engine,…}`) and verifies it. Deterministic paths mean compose `build.context` and `go.work` never guess. Windows needs junctions/symlinks for compose contexts — script it once. |
| A10 | **Pinned toolchain** | `.devcontainer/`, `.tool-versions`, `GOTOOLCHAIN`, `.python-version` | Go 1.27 (auto-downloaded), Python 3.11. An agent that cannot install the toolchain silently degrades to guessing. |

#### Falsifiability — "is my change safe?"

| # | Artifact | Path | Why |
|---|---|---|---|
| A11 | **`scripts/check-contract-drift.sh`** | `scripts/` | Regenerates Go + Python clients from `openload-contract`, `git diff --exit-code`. Turns "did I forget the frontend?" into a pass/fail. |
| A12 | **`scripts/check-layering.sh`** | `scripts/` | Encodes §3's 7 rules as executable facts. **Highest-value guardrail**: an agent cannot hold a 7-repo dependency matrix in context, but it can run one script that says "you just created an illegal edge". |
| A13 | **`contract-tests/`** | `contract-tests/` | Asserts every documented route exists on a running stack with the documented schema. Catches backend↔frontend drift and stale specs — the failure mode this whole plan exists to prevent. |
| A14 | **`e2e/`** | `e2e/` | compose up + real load run + assertions on the *merged* result (fleet aggregation, sub-run percentiles, archive/restore ordering from `CLAUDE.md`). This is the only thing that proves a cross-repo pin bump didn't break the invariants. |
| A15 | **`scripts/check-pins.sh`** | `scripts/` | Every repo's `go.mod`/`requirements.txt` matches `repos.yaml`. Catches the "bumped one repo, forgot the other three" state. |
| A16 | **JSON tool output** | Makefile flags | `go test -json`, `ruff --output-format json`, `docker compose ps --format json`. Machine-parseable output = fewer round-trips to understand failure. |

#### Procedure — "do it right the first time"

| # | Artifact | Path | Why |
|---|---|---|---|
| A17 | **`docs/runbooks/cross-repo-change.md`** | `docs/runbooks/` | The ordered recipe with a worked example. Without it, agents create half-migrated multi-repo states that are expensive to unwind. See §6.2. |
| A18 | **`docs/adr/`** | `docs/adr/` | Why the boundaries are where they are + rejected alternatives. Stops the agent (and humans) from re-litigating or "improving" the split. |
| A19 | **`scripts/agent-brief.sh`** | `scripts/` | One command printing: current pins per repo, dirty repos, each consumer's contract version, graph stats, failing checks. = cheap context bootstrap for a fresh session. |
| A20 | **"Do not touch" list** | per-repo `AGENTS.md`, `CODEOWNERS` | Generated clients, `graphify-out/`, `.web/`, `.states/`, `*.pb.go`. Agents will hand-edit generated files unless told not to — and then the drift check confuses them. |

### 6.1 Routing table template (A1)

```markdown
# OpenLoad — agent routing

## Layout
All repos are siblings under one parent (see repos.yaml). `openload-workspace/` is the root.

## Where does X live?
| I need to change… | Repo | Typical paths | Verify with |
|---|---|---|---|
| a wire format / endpoint / DTO | openload-contract | openapi.yaml, fleet-api.yaml, schemas/ | scripts/check-contract-drift.sh |
| a domain type, port, env var | openload-core | internal/domain/**, config/ | make test-core |
| an HTTP/gRPC/WS/sequence runner, injection, ramp, fleet | openload-engine | internal/execution/**, internal/fleet/** | make test-engine |
| project / service / dataset / sequence CRUD | openload-catalog | internal/application/{project,dataset,sequence}/** | make test-catalog |
| runs, history, progress, archive, scheduler, public API | openload-controlplane | internal/application/{analytics,scheduled}/**, delivery/** | make test-controlplane |
| a page, state, API client, model | openload-frontend | openload/pages/**, openload/states/** | make test-frontend |
| compose, k8s, pins, e2e | openload-workspace | repos.yaml, deployment/, e2e/ | make e2e |

## Rules
- Cross-repo change? Read docs/runbooks/cross-repo-change.md FIRST.
- Architecture question? Graphify query before reading source.
- Never edit generated clients, graphify-out/, .web/.
- Verify with ONE command: `make verify` (runs A11–A15).
```

### 6.2 Cross-repo change runbook (A17) — worked example

Adding a field to `CreateRunRequest` (the most common cross-repo task):

```
1. openload-contract      : edit openapi.yaml, add to CHANGELOG (MINOR), commit, tag v1.3.0
2. openload-workspace     : scripts/check-contract-drift.sh  → regenerate + diff (must be clean)
3. openload-controlplane  : bump contract dep, add field to use case, `make test-controlplane`
4. openload-frontend      : bump contract dep, model regenerated, `make test-frontend`
5. openload-workspace     : bump pins in repos.yaml, `make verify` then `make e2e`
6. one umbrella PR        : links all five commits via `Change-Id: <id>` trailers
Revert order is the exact reverse. Never skip step 1; never hand-edit a DTO on either side.
```

**Cross-repo atomicity:** with plain sibling checkouts there is no single atomic commit. Use `scripts/one-change.sh` to branch/commit/push all repos with a shared `Change-Id:` trailer, and one umbrella PR that links them. Using **submodules for pinning only** (workspace pinned to SHAs, dev via `go.work`) gets you atomicity in one commit at the cost of stale-HEAD pain — if you go that route, the bootstrap script must run `git submodule update --init --recursive` and warn on detached HEAD, because that is exactly the failure an agent will hit silently.

---

## 7. Risks and anti-patterns

| Risk | Mitigation |
|---|---|
| **Repo sprawl** — 7 repos for a small team | Hard cap at 7. Every new repo must pass: *"can this be a package?"* If yes, it's a package. The engine and the worker binary are the only genuinely independent runtimes. |
| **Change amplification** | Vertical slices (§4.2). The only cross-repo churn should be contract changes. |
| **Version skew** — pins drift, nobody notices | Nightly pin-matrix build + `make e2e` + auto-bump PRs (Phase 6). `check-pins.sh` in every PR. |
| **Shared-database ownership** | One migration runner (controlplane), per-repo migration namespaces, published table-ownership table in `openload-contract`. |
| **Access-path coupling that looks fine, isn't** | `catalog` will want to trigger runs. Rule 3 forbids it. `controlplane` orchestrates. Write this in the ADR. |
| **Stale knowledge graph** | Graph rebuild in CI per repo; staleness check in `agent-brief.sh`. The graph is only useful if it's current. |
| **Generated code hand-edited** | A11 drift check fails the build; A20 says don't. Enforce in `CODEOWNERS`. |
| **Frontend mistaken for a static SPA** | The Reflex app is a Python service. Its repo needs Go-free CI, its own Dockerfile, and the `.web/` exclusion in ruff/pre-commit. |
| **Secrets leaking into many repos** | `.env.example` lives only in the umbrella. Secrets live only in the deployment platform. |
| **Quirks lost in the split** | Port `.github/instructions/*.instructions.md` + the quirks list (CRLF/`gofmt`, `errors4xx`, no `-race` locally, `reflex compile` Docker-only) into every relevant repo's `AGENTS.md` — Phase 0. Otherwise agents re-discover them by breaking things. |
| **The cutover itself** | Phase 4 is the only irreversible step. Keep the monorepo branch until the tagged-pin e2e passes. Archive it read-only afterwards. |

---

## 8. Success criteria

1. No repo exceeds ~15k LOC — a repo fits in an agent's context cheaply.
2. `make bootstrap && make verify && make e2e` from a clean machine, in under 15 minutes.
3. `scripts/check-layering.sh` makes an illegal cross-repo edge impossible to merge.
4. A contract change propagates to all consumers by **one** scripted sequence, verified by drift check + e2e.
5. Nightly: the whole pin matrix builds, contract-tests pass, e2e passes.
6. A fresh agent session can answer "where do I change X?" and "how do I verify it?" by reading exactly two files (`AGENTS.md`, `repos.yaml`) and running exactly one command.

---

## 9. Open decisions needed from you

| # | Decision | Recommendation |
|---|---|---|
| D1 | Library split (Stage A) vs service split (Stage B)? | Stage A now; Stage B only for engine + analytics read path, later |
| D2 | Standalone API/gateway repo — yes or no? | No. Build `core/platform` instead. Yes only if D1 = Stage B |
| D3 | CRUD repo count: one `openload-catalog`, or split per resource (projects / datasets / sequences)? | One. Per-resource repos multiply CI and pins for no isolation gain |
| D4 | Umbrella pinning: `repos.yaml` + sibling checkouts, or git submodules? | `repos.yaml` + `go.work` for dev; submodules optional for release pinning |
| D5 | Keep the existing repo's history for the umbrella, or archive it and start the umbrella fresh? | Archive read-only; fresh umbrella. Cleaner answers to "where do I look?" |
| D6 | Do you want me to start Phase 0 now? | It is in-place, reversible, and valuable even if the split is later abandoned |
