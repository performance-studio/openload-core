# HANDOVER

Everything below happened on this machine, on 2026-09-24. Nothing was done to the original
`openload` repository — see "Your original repository is untouched" below.

## TL;DR

| | |
|---|---|
| `performance-studio/openload` | **Frozen and untouched.** The reference copy. |
| `performance-studio/openload-core` | New. The product (backend, contract, deployment). Private, `main` = the frozen baseline. |
| `performance-studio/openload-ui-reflex` | New. The UI, extracted with its history. Private, `main` pushed. |

The refactor work sits on a branch in `openload-core`, **not yet pushed** — see "Finishing the push".

---

## Your original repository is untouched

| | |
|---|---|
| HEAD | `60d6743450006bfc18227d3a325acee6b43d7525` |
| Branch | `feat/distributed-load-generation` (186 commits total, 51 ahead of `origin/master`) |
| Working tree | clean apart from three untracked files that were already untracked |

Nothing was committed, branched, tagged, stashed or pushed there. Verify:

```powershell
cd c:\Users\flitch\openload
git log -1 --format='%H %s'
git status --short
```

Expected: the commit hash above, and only these three untracked files —
`.github/copilot-instructions.md`, `docs/pluggable-architecture.md`, `docs/repo-decoupling-plan.md`.
They are also the two plan documents plus the agent instructions, all of which were copied into
`openload-core`.

**Safety belt:** in both new repositories the original is configured as a remote named `upstream`
whose **push URL is set to `DISABLED-do-not-push`**. Pushing into the frozen repository is not
merely discouraged, it is impossible from these clones. Confirm with `git remote -v`.

---

## Layout on disk

Both new repositories are siblings of the original, which is what `deployment/ui.reflex.yaml`
expects:

```
C:\Users\flitch\
  openload\              <- frozen original, read-only reference
  openload-core\         <- the product
  openload-ui-reflex\    <- the UI
```

---

## What changed in `openload-core`

Branch: `refactor/pluggable-architecture`. Five commits, each independently revertible.

| Commit | What |
|---|---|
| `docs:` | The two plan documents and the graphify-first agent instructions, carried over from the original. |
| `refactor: make the application layer depend on ports, not infrastructure` | The substantive one. Six dependencies of `application/analytics` on `infrastructure` were replaced by ports in `core`. |
| `refactor: let apimetrics own its table's migration` | Removed the only reason `persistence/postgres` knew the telemetry collector existed. |
| `refactor: move the UI out of this repository` | `openload_front/` and `deployment/Dockerfile.frontend` deleted; compose frontend service is now image-based; `deployment/ui.reflex.yaml` builds it from a sibling checkout. |
| `docs:` | `docs/ARCHITECTURE.md`, `AGENTS.md`, `scripts/rename-tree.ps1`. |

### The port refactor, concretely

`application/analytics` reached into the infrastructure layer in exactly six ways. All six are gone:

| Was | Now |
|---|---|
| `*infraexec.Registry` | `core/execution.RunnerLookup` |
| `*infraexec.RunContextManager` | `core/execution.RunController` |
| `*infraexec.ProgressRegistry` | `core/execution.ProgressSource` |
| `*infrafleet.Coordinator` | `core/fleet.Coordinator` + `core/fleet.RunHandle` |
| `infraexec.PreferredLatencyTimes(...)` | `core/execution.PreferredLatencyTimes(...)` |
| `seqpkg.Extractor{...}.ValidateRule()` | `core/execution.ValidateExtractorRule(...)` |

The last two moved because they were **pure functions over domain types** that happened to live in an
adapter package: `PreferredLatencyTimes` encodes how each protocol measures latency (message times
for WebSocket, response times for HTTP); the extractor validator is config-time validation of a
domain rule. The fleet coordinator's `Distribute` now returns the `core/fleet.RunHandle` **port**
instead of `*RunHandle`, which was the one type that could not satisfy an interface.

Result, verified with `go list`:

```
internal/application/analytics   -> core/analytics, core/dataset, core/execution, core/fleet
internal/application/dataset     -> core only
internal/application/project     -> core only
internal/application/scheduled   -> app/analytics, core only
internal/application/sequence    -> core only
```

**No use case imports the infrastructure layer any more.** That was the goal of the whole exercise:
the seams are now real, so parts can be swapped.

### The UI split, concretely

Verified while checking it: `deployment/Dockerfile.frontend` copied **only** from `openload_front/`,
and the UI referenced nothing else in the monorepo. The extraction could not break anything else.

Compose was rewired so *which UI runs is configuration, not which source tree is checked out*:

```powershell
# local development, UI built from the sibling checkout
docker compose -f deployment/docker-compose.yaml -f deployment/ui.reflex.yaml up -d --build

# published UI image (UI_IMAGE selects which one)
docker compose -f deployment/docker-compose.yaml up -d
```

Confirmed with `docker compose config`: the UI build context resolves to
`C:\Users\flitch\openload-ui-reflex`, while the backend context and `BACKEND_URL` are unchanged.

## What changed in `openload-ui-reflex`

Extracted with `git subtree split -P openload_front`, so the **102 commits that touched the UI** are
preserved and no unrelated history came along. 119 files.

Added what a standalone repository needs, which the monorepo provided implicitly:

- `Dockerfile` at the root (was `deployment/Dockerfile.frontend`; the `openload_front/` COPY prefix is
  gone now that this repository is the build context)
- `Makefile` — one command per intent
- `README.md`, `AGENTS.md`, `.dockerignore`
- `.github/workflows/ci.yaml` — **the monorepo had no CI at all**

Verified standalone: `ruff check` passes, `ruff format --check` clean, **pytest 20/20 passes**.

---

## Finishing the push

The clone's `origin` already points at the new GitHub repository, and the baseline is already on
`main`. To publish the refactor branch:

```powershell
cd c:\Users\flitch\openload-core
git push -u origin refactor/pluggable-architecture
```

Then open a pull request into `main` if you want to review it as a diff — `main` is exactly the
frozen monorepo state, so the PR shows the whole transformation and nothing else.

---

## Verified state

Run from `openload-core/openload_back`:

| Check | Result |
|---|---|
| `go build ./...` | clean |
| `go vet ./...` | clean |
| `go test ./...` | **all 39 packages pass** |
| `docker compose config` (both files) | resolves correctly |
| UI: `ruff check`, `ruff format --check`, `pytest` | clean, 20/20 |

---

## Environment facts worth knowing

- **`gh` is at `F:\gh.exe`** — installed to the F: drive, so it is *not on `PATH`* and not findable by
  name. Use the full path. Authenticated as `hctilf` (scopes: `repo`, `workflow`, `read:org`, `gist`).
- **Git identity was set repo-locally**, not globally, in both new repositories
  (`hctilf` / `38535950+hctilf@users.noreply.github.com`). Your global git config was not modified.
- **`git-filter-repo` is not installed.** `git subtree split` was used instead — it ships with git and
  was sufficient. If you prefer `filter-repo` later, `pip install git-filter-repo`.
- **The knowledge graph did not come along.** `graphify-out/` lives only in the frozen original, so the
  graphify-first instruction in `.github/copilot-instructions.md` will find nothing in the new
  repositories until a graph is built there (`/graphify`).

---

## What I did not do, deliberately

1. **The tree rename (`core/`, `app/`, `adapters/`, `platform/`).** The script is written, committed
   and dry-run tested: `scripts/rename-tree.ps1`. It is dry-run by default — `-Apply` performs it and
   then runs build/vet/test. I stopped short because the **folder names are a decision worth your
   sign-off**, and the change touches ~180 files, so it deserves its own reviewable commit.
2. **Documenting the 8 fleet control-plane endpoints** in `openapi.yaml`. They remain undocumented;
   the payload types are in `core/fleet/fleet.go` and `core/execution/snapshot.go`.
3. **CI in `openload-core`.** There is still none — `go build`, `go vet`, `go test` are run by hand.
4. **The guardrail scripts** (`check-layering`, `check-ports`, `check-contract-drift`). The rules they
   would enforce are written down in `AGENTS.md`; nothing verifies them automatically yet.
5. **Generating the UI's Pydantic models from `openapi.yaml`.** They are still hand-written mirrors of
   the backend DTOs — the last remaining drift risk between the two repositories.
6. **The four overlapping compose files.** Only the frontend service changed; the duplication
   (root `docker-compose.yaml`, `.override`, `.prod`, `deployment/docker-compose.yaml`) is untouched.

## Suggested next three steps

1. **Approve the folder names**, then `./scripts/rename-tree.ps1 -Apply` — this is the single biggest
   legibility win available and it is already written and tested.
2. **Add CI to `openload-core`** (three commands, one workflow file) so the gate stops being manual.
3. **Document the fleet API** — it is the one contract with no schema, and it is the boundary a future
   "engine as a service" split would sit on.
