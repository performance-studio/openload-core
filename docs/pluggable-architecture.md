# OpenLoad — Pluggable Architecture Plan

> This supersedes the 7-repo target in `repo-decoupling-plan.md` (kept as the record of the
> measurements and of the rejected alternative). Same facts, different goal:
> **swappable parts and a product you can read**, not maximum distribution.

---

## 0. The real requirement

Three sentences in your message matter more than repo count:

1. *"if i wanted i.e. different frontend in REACT i would just write a new frontend and re-plug it in main repo with a few changes"*
2. *"redundancy, reliability, flexibility and simplicity in each way"*
3. *"i want to learn my product by code … i want to see architecture, not just a complete picture"*

That is a requirement for **substitutability** and **legibility**. It is not a requirement for
distribution. Those are different problems, and the earlier plan solved the second one.

## 1. The tradeoff, stated plainly

| Goal | 7 repos | 2 repos, modular internally |
|---|---|---|
| Swap the whole frontend | ✅ | ✅ **equally easy** — the boundary is the HTTP contract, not the repo |
| Swap a DB / storage / protocol | ✅ | ✅ equally easy — the port is in code, not in a repo |
| Add a second frontend | ✅ | ✅ one compose override |
| **Learn the product by reading code** | ❌ 7 clones, 7 graphs, no cross-repo search | ✅ one tree, one search, one graph |
| **Find where X lives** | ❌ 7 hops | ✅ `ls` |
| Change one feature end-to-end | often 2–4 repos + pins | 1 repo, 1 commit |
| CI you must maintain | ×7 | ×2 |

Substitutability comes from **ports + one wiring table**. Repos are a *consequence* of parts that
genuinely ship as separate artifacts — the UI is one, the worker binary is already one. Nothing else
in this codebase qualifies.

So: **build the plugs first. Split only the UI out.** 2 repos, not 7.

## 2. Target: 2 repos (+1 the day you write the React UI)

```
openload                     ← THE MAIN REPO. You learn the product from this tree.
  backend (1 Go module), contract, deployment, docs

openload-ui-reflex           ← the current UI. One *consumer* of the contract. Keeps Reflex.
openload-ui-<other>          ← only if a second UI is ever wanted. Same shape. Touches nothing in core.
```

- **No umbrella/integration repo.** The main repo's `deployment/` *is* the integration point. That
  was the single biggest complexity driver in the 7-repo plan — dropped.
- **No `go.work`.** One Go module means `go build ./...` already does what `go.work` existed for.
- **No `repos.yaml`, no pin matrix, no cross-repo runbook.** One module, one version.
- The contract lives in the main repo at `contracts/` and is published as generated artifacts
  (Go types + TypeScript/pydantic models). A React dev consumes the artifact, not the repo.

## 3. You already own most of the plug architecture (measured)

This is the encouraging part. The ports are **already in `internal/domain/`**, written as interfaces,
with the use cases depending on them:

| Port (interface) | File | Adapters today |
|---|---|---|
| `execution.Runner` | `domain/execution/runner.go` | **5**: http, grpc, websocket, sequence, composite |
| `analytics.Repository` | `domain/analytics/repository.go` | postgres, sqlmock (tests) |
| `analytics.TimeSeriesRepository` | `domain/analytics/repository.go` | clickhouse |
| `analytics.RunArchiver` | `domain/analytics/archiver.go` | **2**: S3, `NoopArchiver` |
| `dataset.Repository`, `project.Repository`, `scheduled.Repository`, `sequence.Repository` | `domain/*/repository.go` | postgres |
| `fleet.ShardRepository` | `domain/fleet/shard_record.go` | postgres |
| `execution.SnapshotProvider` | `domain/execution/snapshot.go` | progress registry |

And the runner registry is already the **plugin model this whole plan generalizes**. Its own comment:

```go
// Registry maps protocol names to Runner implementations.
// Add a new protocol by registering it: registry.Register("graphql", &GraphQLRunner{})
```

Today, adding GraphQL support is **one new package + one line in `main.go`**. That is the correct
shape. The frontend has the same pattern (`pages/__init__.py` is a page registry, `ProtocolPlugin`
has 5 implementations, `BaseAPIClient` has 5 subclasses).

### 3.1 The only 4 places that break the pattern

All of them are in the analytics use case — that is why it is the one hard file:

```
application/analytics/usecase.go  →  runners          *infraexec.Registry          concrete
                                  →  contextManager   *infraexec.RunContextManager concrete
                                  →  progressRegistry *infraexec.ProgressRegistry concrete
                                  →  coordinator      *infrafleet.Coordinator      concrete
```

Four fields. Give each a port (in `domain/`), move the wiring to the composition root, and the
architecture becomes uniformly pluggable. Plus two smaller ones already noted:
`persistence/postgres → apimetrics` and `config → domain/fleet`.

## 4. The composition root is the product's table of contents

`cmd/openload/main.go` is already 223 lines and already reads like a wiring list — that instinct is right.
It should become the **one file you read to understand the entire product**, ~110 lines, one block per
plug, each block naming its adapter:

```go
func main() {
	cfg := platform.LoadConfig()             // env → plain struct

	// ── storage ────────────────────────────────────────────────
	pg  := platform.MustOpenPostgres(cfg.DatabaseURL)
	ch  := platform.MustOpenClickHouse(cfg.ClickHouseURL)
	store := postgres.New(pg, ch)            // implements core/*.Repository ports

	// ── object storage (swap: s3 | localfs | noop) ────────────
	blobs := adapters.ObjectStore(cfg)       // core/archival.BlobStore

	// ── load engines (swap: inprocess | remote) ───────────────
	runners := runner.NewRegistry()          // core/load.Runner
	runners.Register("http",      httprunner.New(progress))
	runners.Register("grpc",      grpcrunners.New(progress))
	runners.Register("websocket", wsrunner.New(progress))
	runners.Register("sequence",  seqrunner.New(""))
	runners.Register("composite", composite.New(runners, progress))

	// ── fleet (swap: single-process | coordinator+workers) ────
	fleet := adapters.Fleet(cfg, runners)    // core/fleet.Coordinator

	// ── use cases ─────────────────────────────────────────────
	runs := runsapp.New(store, blobs, runners, fleet)

	// ── public HTTP surface (swap: fiber | chi | grpc-gateway) ─
	api := httpapi.New(runs, projects, datasets, sequences, scheduled, cfg)

	platform.Serve(api, cfg)                 // graceful shutdown, logging, pprof
}
```

**Rule: nothing is constructed outside this file.** No `init()`, no package-level singletons, no
`MustGetDefaultClient()`. If replacing a component requires editing anything other than this file and
adding one adapter folder, the plug is not real.

## 5. Let the tree show the architecture

The current `internal/{domain,application,delivery,infrastructure}` is layer-first: you cannot tell
from `ls` what the product *is* or which parts are swappable. Proposed top level — one folder per kind
of thing, and inside `adapters/`, **one folder per plug**:

```
openload/
  cmd/openload/main.go          ← READ THIS FIRST. The table of contents.
  contracts/                    ← the wire format: openapi.yaml, fleet-api.yaml,
                                  schemas/, CHANGELOG.md, generated/{go,ts}
  core/                         ← the vocabulary: entities + PORTS. Depends on nothing.
    runs/  projects/  datasets/  sequences/  scheduling/  load/  fleet/  archival/
      run.go                     ← entity
      ports.go                   ← the interface(s) for this concept
  app/                          ← use cases: orchestration only, no I/O
    runs/  projects/  datasets/  sequences/  scheduling/
  adapters/                     ← EVERY swappable implementation. One folder = one plug.
    httpapi/                    ← the public REST surface
    postgres/  clickhouse/      ← repositories
    objectstore/{s3,localfs,noop}/
    runner/{http,grpc,websocket,sequence,composite}/
    fleet/{inprocess,coordinator}/
    telemetry/apimetrics/
  platform/                     ← shared kit: config, logging, server bootstrap, paging, errors
  deployment/
    compose/base.yaml
    compose/frontends/{reflex,react}.yaml    ← pick one
    compose/storage/{local-storage,external}.yaml
  docs/
    ARCHITECTURE.md             ← 1 page, maps 1:1 to the tree above
    adr/
```

Practical note: only the **top level** needs to change. `git mv` the four folders, rewrite imports
mechanically, leave every deep file name alone. That is a few hours, not a rewrite.

## 6. Swap recipes — these are the acceptance tests for the architecture

Each row is the thing you said you want. "Files in core" is the number that matters.

| # | Swap | Work | Files in core |
|---|---|---|---|
| R1 | **Swap the UI** (any framework; Reflex is the current one) | new UI repo with a root Dockerfile; `UI_CONTEXT=../<ui> docker compose up -d --build` | **1** |
| R2 | Add a protocol (GraphQL) | `adapters/runner/graphql/` + 1 line in `main.go` | 1 |
| R3 | Postgres → MySQL | new `adapters/mysql/`, 1 line | ~1 (see caveat) |
| R4 | ClickHouse → Timescale / Parquet | new adapter folder, 1 line | ~1 |
| R5 | S3 → local filesystem | `adapters/objectstore/localfs/` | 0 — `NoopArchiver` already proves the pattern |
| R6 | In-process engine → **remote** engine service | `adapters/runner/remote/` implementing `core/load.Runner` over the wire | **0** |
| R7 | Single process → worker fleet | already done, env-flag gated | 0 |
| R8 | Compose → Kubernetes | already done (`deployment/kubectl-*.yaml`) | 0 |

### R1 in detail — the swap you want to keep available

**Reflex is not being replaced.** It stays. The point is that it should be *replaceable*, and today it
already almost is. Measured: the UI reaches the backend through **27 REST endpoints, no websocket, no
auth, CORS `*`**. No server-side session, no shared cookie, no Reflex-specific response shape. A
different UI framework is a **new repo with a new compose override** — not a change to core.

Four gaps to close so that stays a 10-minute job:

1. **Publish the contract.** `openapi.yaml` is hand-written and already 1053 lines. Every route the
   router registers is now documented (`go run ./tools/checks contract` fails otherwise), and the
   fleet control plane has its own document, `docs/fleet-api.md`, because it is private and a UI must
   not call it. What is still missing is **generated types**: the UI's models are hand-written
   mirrors of the backend DTOs, so a renamed field still needs a human to notice. Generation is
   blocked on the spec, not on tooling - only 5 of the 51 operations name a response schema, and the
   other 46 answer with a generic object, so a generator would emit the app-info and shard models and
   nothing else. Enriching responses is the prerequisite, and it is mechanical: read the Go struct,
   add the schema, replace the bare `type: object` with a `$ref`.
2. **One compose override per UI**, so re-plugging is swapping one `-f` flag rather than editing
   `docker-compose.yaml`.
3. **Keep `BACKEND_URL` the only coupling** — it already is (`core/api/_base.py`, default
   `http://openload-backend:8182`). Document it as *the* UI contract.
4. **Delete the duplicated models.** `shared/models/` and `core/entities/` re-declare backend DTOs by
   hand — drift waiting to happen, and the main reason a second UI would look expensive.

**Verified while checking this:** `deployment/Dockerfile.frontend` copies **only** from `openload_front/`
— `requirements.txt`, `rxconfig.py`, `openload/`. Nothing from the backend and nothing from the repo
root. The UI is already self-contained, so extracting it cannot break the backend image; the three `COPY`
lines just lose their `openload_front/` prefix once the UI repo *is* the build context root.

Verify with `make contract-check` → boots the stack and asserts every documented route answers with the
documented shape. **If a swap is not proven by a command, it is not real.**

### R6 is why the service split stays an option, not a prerequisite

Writing `adapters/runner/remote/` — a `Runner` that calls an engine over the network — is how you get
today's 7-repo "engine as a service" *later*, if you ever need it, **without touching core**. You do
not need to pre-split to preserve the option. That is the whole point of ports.

## 7. Learning the product in 10 minutes

Three hops, always the same three:

1. `cmd/openload/main.go` — every part of the product and its current implementation, one screen.
2. `core/<concept>/ports.go` — what that part promises (7 small files).
3. `adapters/<implementation>/` — how the current choice does it.

Add the folder-count test to your vocabulary:

> If you cannot point at the folder that implements a plug, the plug is hidden — and hidden plugs
> cannot be swapped. Fix that before adding a repo.

## 8. Guardrails (what keeps this honest)

One program replaces the entire cross-repo apparatus of the earlier plan. It is Go source in
`tools/checks`, run as `go run ./tools/checks` (`layering`, `ports` and `contract` for a single rule),
so every platform runs the same rules instead of a script each:

| Check | Rule |
|---|---|
`layering` | `core` imports nothing else in the module; `app` never imports `adapters/`; `platform` never imports `app/` or `adapters/`. Adapters may import each other and `app` (a driver calling a use case is normal), and `cmd/` may import anything, because it is the composition root.
`ports` | no `func init()` outside `cmd/` (one allow-listed gRPC codec registration); `core` imports no web framework, ORM, cloud SDK, database driver or `net/http`.
`contract` | every route the router registers is documented as METHOD + path, and every documented operation is registered.

Deliberately not built, having measured what is there: **client regeneration**, because the spec names
no response bodies for 46 of its 51 operations, so a regenerated client would be almost empty; and
`contract-tests/`, because a table that duplicates the routes is a second thing to keep in sync with
the two sources of truth the contract check already compares.

Still worth adding when the fleet matters operationally: `e2e/` - compose up, real run, assert the
fleet aggregation and the archive/restore invariants.

### Agent artifacts needed: 6, not 20

The earlier list was long because it had to manage 7 repos, pins and version skew. That burden
disappears with one module:

| # | Artifact | Why |
|---|---|---|
| 1 | `AGENTS.md` — routing table: *task → folder → port → command* | One file answers "where does this go" |
| 2 | The composition root (`cmd/openload/main.go`) | The agent's entry point; replaces `repos.yaml` + `go.work` |
| 3 | `docs/ARCHITECTURE.md` mirroring the tree | 1 page; stops re-discovery |
| 4 | `tools/checks` - the `layering` and `ports` rules | An agent cannot hold the boundary rules in context, but it can run one command that says "illegal edge" |
| 5 | `tools/checks contract` | Turns "did I forget the UI?" into pass/fail |
| 6 | `docs/adr/` incl. this document's rejected 7-repo alternative | Stops the plan being re-litigated |

## 9. Migration phases (small, each independently reversible)

**Phase 0 — remove the 4 leaks + extract the contract** *(in place, 1–2 days)*
Give the 4 concrete analytics fields ports; move `Last7DaysStats`'s Postgres-specific SQL behind the
repository port; fix `postgres → apimetrics` and `config → fleet`; split `openapi.yaml` into public +
fleet specs and add the progress schema. Nothing moves between repos. Valuable even if you stop here.

**Phase 1 — restructure the tree + composition root** *(2–3 days)*
Top-level `git mv` to `core/ app/ adapters/ platform/`; `ports.go` per concept; shrink `main.go` to the
table of contents; write `ARCHITECTURE.md`; land the two guardrail scripts. `go test ./...` must stay
green at every commit.

**Phase 2 — extract the UI repo** *(half a day)*
`git filter-repo` the frontend out; add `deployment/compose/frontends/{reflex,react}.yaml`; publish
generated TS models from the contract.

**Phase 3 — prove the boundary with a test, not a rewrite** *(1 day)*
Keep Reflex. Prove the *contract* instead of proving a framework: land `contract-tests/`, which boots the
stack and asserts every route in `contracts/openapi.yaml` + `contracts/fleet-api.yaml` responds with the
documented shape. That is the real "could a different UI plug in?" question, and it stays valuable
forever. Pair it with one genuine substitution — `adapters/objectstore/localfs/` — so the port pattern is
executed end to end at least once.

**Phase 4 — optional, only on real need**
Extract the engine (`openload-engine`) or stand up a service, using the `remote` adapter from R6.
Do it when a concrete requirement appears, not in advance.

## 10. Deployment impact (compose & k8s)

**Phases 0–6 change nothing at runtime.** Same two binaries (`openload-master`, `openload-worker`), same
ports (8182 public, 9090 fleet internal, 8180/8181 UI), same three datastores, same env vars. `docker
compose up -d --build` behaves identically at every commit; `kubectl-deploy.yaml` and
`kubectl-fleet.yaml` are untouched.

**Phase 7 changes one line in each — and only because the source moves out of the tree.**

| | Before | After |
|---|---|---|
| compose | `context: .` + `dockerfile: deployment/Dockerfile.frontend` | `build.context: ${UI_CONTEXT:-../openload-ui-reflex}` — built from a checkout, never pulled |
| a different UI | would have meant editing the compose file | `UI_CONTEXT=../openload-my-ui docker compose up -d --build` |
| k8s | UI Deployment image = the app image | UI Deployment clones `openload-ui-reflex` and builds at pod start, as before |
| backend, workers, k8s fleet | — | unchanged |

The manifests stay in the main repo: `deployment/` **is** the integration point, which is exactly why no
umbrella repo is needed. Nothing is published — the UI container is built from a checkout — so what pins
a UI version is the checkout, or the branch named in a git URL, rather than an image tag.

Re-plugging is therefore one variable, `UI_CONTEXT=../<ui> docker compose up -d --build`. That is the
"few changes" mechanism, and it does not depend on which framework you choose later.

Two things found while checking this:

- **Version drift.** `deployment/Dockerfile.frontend` is `FROM python:3.14-slim`, while local dev is
  Python 3.11 and `CLAUDE.md` records a 3.11-sensitive `datetime` parsing quirk. Align on one version
  *before* the UI repo is extracted, so it does not inherit the ambiguity.
- **Four compose files (done).** Root `docker-compose.yaml`, `.override.yaml`, `.prod.yaml`, and
  `deployment/docker-compose.yaml` overlapped. There is now one base (`docker-compose.yaml`, the only
  definition of the UI, the backend and storage), one production override (`docker-compose.prod.yaml`),
  and one fragment, `deployment/fleet.yaml`, which adds the fleet. `ui.reflex.yaml` went with them: once
  the base builds the UI from `UI_CONTEXT`, a file that only restates the default is a third definition
  of the same thing.

## 11. Decisions I need from you

| # | Decision | Recommendation |
|---|---|---|
| D1 | Rename the top-level tree (Phase 1), or only add `ARCHITECTURE.md`? | Rename. Legibility is your stated goal; deep file names stay, so churn is contained |
| D2 | Extract the UI repo now, or after Phase 1? | After Phase 1 — the UI boundary is the contract, and the contract is cleanest after Phase 0 |
| D3 | Contract as `contracts/` inside the main repo, or its own repo? | Inside. Publish artifacts; don't add a repo for a YAML file |
| D4 | Should I prove the UI boundary cheaply first — `contract-tests/` that asserts every documented route and shape? | Yes. ~an hour, no new UI, and it settles the replaceability question for good |

## 12. What I dropped from the earlier plan, and why

| Dropped | Reason |
|---|---|
| 3 of the 7 repos (`core`, `engine`, `catalog`, `controlplane`) | Substitutability needs a *port*, not a *repo*. These become folders |
| The umbrella/integration repo | The main repo's `deployment/` is the integration point |
| `go.work`, `repos.yaml`, pin matrix, `one-change.sh`, cross-repo runbook | All existed to manage version skew across 7 repos. One module has one version |
| 14 of the 20 agent artifacts | They existed to compensate for fragmentation this plan removes |

Repo count: **7 → 2.** Agent artifacts: **20 → 6.** Cross-repo change steps: **6 → 1.**
