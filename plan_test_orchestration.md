# Test Orchestration — Implementation Plan

> Feature #4 from the 2026 roadmap: **Test Sequences / Workflows**

---

## Overview

Allow users to define **ordered sequences of HTTP steps** where each step can extract data from a response and inject it into subsequent requests. Steps are tagged as `setup`, `measure`, or `teardown` — only `measure` steps count toward SLA/analytics. This unlocks real-world flows: login → get token → authenticated load test → logout.

---

## Core Concepts

| Concept | Description |
|---|---|
| **Sequence** | A named, ordered list of steps that forms one "virtual user" script |
| **Step** | One HTTP request with optional extractors and injectors |
| **Extractor** | JSONPath or regex rule: pulls a value out of the response |
| **Variable** | Named slot populated by an extractor; injected into later steps |
| **Step Role** | `setup` / `measure` / `teardown` — only `measure` steps feed analytics |
| **Sequence Run** | Executes the full sequence N times concurrently (like workers mode today) |

---

## Architecture

### Backend — New Domain Entities

```
internal/domain/sequence/
  sequence.go          # Sequence aggregate (ordered steps, load config)
  step.go              # Step (method, path, headers, body, extractors, role)
  extractor.go         # Extractor definition (JSONPath / regex, target var name)
  repository.go        # SequenceRepository interface
  errors.go
```

**Sequence** embeds an ordered `[]Step`; does not use `RouteDefinition` (different shape: extractors, role tag, explicit ordering).

**Step** fields:
```go
type Step struct {
    Order       int
    Name        string
    Role        StepRole          // setup | measure | teardown
    Method      string
    Path        string
    Headers     map[string]any
    Body        map[string]any
    Extractors  []Extractor       // populate variables from response
    Injections  []Injection       // use variables in URL/headers/body
    SLA         RouteSLA
}

type Extractor struct {
    Source   string  // "body" | "header" | "status"
    Rule     string  // JSONPath: "$.token"  or  regex: "token=([^&]+)"
    VarName  string  // name of variable to populate
}

type Injection struct {
    Into    string  // "path" | "header" | "body"
    Key     string  // header name or body key or path template placeholder
    VarName string  // which variable to inject
}
```

---

### Backend — Application Layer

```
internal/application/sequence/
  usecase.go      # CreateSequence, GetSequence, ListSequences, UpdateSequence, DeleteSequence, RunSequence
  dto.go          # Request/Response DTOs (mirrors domain, JSON-serialisable)
```

**RunSequenceRequest** includes: `sequence_id`, `load_profile`, `load_value`, `load_mode`, `ramp_up`, `duration` — reuses existing load config shape.

**RunSequence flow**:
1. Load Sequence from repo
2. Build `SequencePlan` (ordered steps + variables context)
3. Dispatch to `SequenceRunner` via registry (`runners.Register("sequence", ...)`)
4. Persist result as a normal `Run` + per-step `RequestStat` rows (step name stored in route path column)

---

### Backend — Infrastructure: SequenceRunner

```
internal/infrastructure/execution/sequence/
  runner.go       # implements domain/execution.Runner
  context.go      # per-virtual-user variable context (thread-safe map)
  extractor.go    # JSONPath + regex extraction helpers
  injector.go     # URL template + header/body injection helpers
```

**Execution model** (one goroutine per virtual user):
```
for each virtual user (goroutine):
    vars = {}
    for step in sequence.Steps (ordered):
        req = build_request(step, vars)
        resp = http.Do(req)
        if step.Role == measure: record metrics
        for extractor in step.Extractors:
            vars[extractor.VarName] = extract(resp, extractor)
        if step.Role == setup && failed: abort this VU iteration
```

Only `measure` steps emit `RouteResult` / `HistoryPoint` entries — setup/teardown are transparent to analytics.

---

### Backend — Persistence

```
internal/infrastructure/persistence/postgres/sequence_repo.go
```

**New table**: `sequences`
```sql
id              BIGINT PK
sequence_id     VARCHAR UNIQUE   -- user-facing ID
name            VARCHAR
project_id      INT nullable FK
service_id      INT nullable FK
steps_json      TEXT             -- []Step marshalled (same pattern as config_json in scheduled_runs)
created_at      TIMESTAMP
deleted_at      TIMESTAMP        -- soft delete
```

No separate `steps` table — steps are always fetched with their sequence (never queried independently). JSON column keeps schema simple; matches `config_json` precedent.

---

### Backend — Delivery

New route group `/api/v1/sequences`:

| Method | Path | Description |
|---|---|---|
| POST | `/sequences` | Create sequence |
| GET | `/sequences` | List (filter: project_iid, service_iid) |
| GET | `/sequences/:id` | Get detail (includes steps) |
| PUT | `/sequences/:id` | Update sequence & steps |
| DELETE | `/sequences/:id` | Delete |
| POST | `/sequences/:id/run` | Execute sequence as a Run |

`POST /sequences/:id/run` returns a `run_id` immediately; execution is async (same pattern as existing runs).

---

## Frontend — New Feature Module

```
openload_front/openload/features/sequences/
  __init__.py
  state.py          # SequencesState (CRUD + step editor UI state)
  api.py            # API client (create, read, list, update, delete, run)
  components/
    step_editor.py  # Drag-drop step list with form for each step
    extractor_form.py
  pages/
    list.py         # List sequences (like projects page)
    detail.py       # View sequence, edit steps
    run.py          # Run config + execute (reuse LoadTestState load config)
```

### State Management (`SequencesState`)

```python
# CRUD state
current_sequence: dict         # loaded from GET /sequences/:id
sequence_list: list[dict]      # from GET /sequences
filter_project_iid: str        # filter sidebar
filter_service_iid: str
search_query: str

# Editor state (step editor dialog)
editing_step_index: int        # which step is being edited (-1 = new)
step_name: str
step_role: str                 # "setup" | "measure" | "teardown"
step_method: str               # HTTP method
step_path: str                 # URL path template (e.g., "/api/users/{user_id}")
step_headers: list[dict]       # key-value pairs
step_body: str or list[dict]   # JSON string or form
step_extractors: list[dict]    # [{"source": "body", "rule": "$.token", "var_name": "token"}]
step_injections: list[dict]    # [{"into": "header", "key": "Authorization", "var_name": "token"}]

# Reuse LoadTestState for run config
# (selected_project_iid, selected_service_iid, load_profile, load_value, etc.)
```

### UI Components

**List page** (`/sequences`):
- Sidebar: project filter, service filter, search
- Card grid: each sequence shows name, project, service, step count, last edited
- "Create Sequence" button → detail page (new)

**Detail page** (`/sequences/:id`):
- Header: sequence name (editable inline)
- Step list (drag-drop reorderable):
  - Each step shows: order, name, role badge, method, path, extraction/injection indicators
  - Click step → editor dialog
  - Delete button per step
- "Add Step" button → new editor dialog
- "Run Sequence" button → run config modal (reuse LoadTestState form)

**Step editor dialog**:
- Tabs: **Request** | **Extract** | **Inject**
- Request tab:
  - Name, Role (radio: setup/measure/teardown)
  - Method select, Path input (e.g., `/api/users/{user_id}`)
  - Headers form (key-value list)
  - Body input (JSON)
- Extract tab:
  - List of extractors: Source (body/header/status), Rule (JSONPath/regex), Variable name
  - "Add Extractor" → new row
- Inject tab:
  - List of injections: Into (path/header/body), Key/placeholder, Variable
  - "Add Injection" → new row

---

## Implementation Phases

### Phase 1: Core CRUD (Backend + UI)
1. Create Sequence domain aggregate + errors
2. PostgreSQL migration + SequenceRepository
3. Application layer: CreateSequence, GetSequence, UpdateSequence, DeleteSequence
4. Delivery: CRUD endpoints + handlers
5. Frontend: list + detail pages, step editor UI
6. **NOT YET**: SequenceRunner or execution

**Outcome**: Users can define sequences without running them.

---

### Phase 2: Execution Engine
1. SequenceRunner (`infrastructure/execution/sequence/`)
2. Extractor + Injector helper libraries
3. Router handler: `POST /sequences/:id/run` → create Run + dispatch to runner
4. Test SequenceRunner with simple happy-path sequence (setup + measure + teardown)
5. Frontend: Run button + load config modal

**Outcome**: Sequences execute; metrics appear in analytics (measure steps only).

---

### Phase 3: Polish
1. Variable preview in editor (show extracted values during test config preview)
2. Error handling: step failures, extractor parse failures, injection validation
3. Sequence templates (e.g., "OAuth 2.0 login flow" → pre-populated steps)
4. Tests: SequenceRunner with error cases, extractor edge cases
5. Docs: JSONPath + regex examples, tutorial

---

## Key Technical Decisions

| Decision | Rationale |
|---|---|
| Steps in JSON, not separate table | Simplicity (matches config_json precedent); sequences fetched atomically |
| Only measure steps in analytics | Setup/teardown overhead doesn't inflate SLA metrics; cleaner reporting |
| Variables are per-virtual-user | Isolation: concurrent VUs don't interfere (e.g., tokens stay separate) |
| Reuse HTTP runner | No new protocol; sequence is a meta-runner that orchestrates HTTP steps |
| Path templates (`{var}`) over URL builder | Familiar syntax; easy to parse with regex or simple token replacement |

---

## Blockers & Risks

- **Extractor complexity**: JSONPath parsing (use external library: `github.com/PaesslerAG/jsonpath` or similar)
- **Variable scoping**: Must isolate per VU to prevent data leaks between concurrent users
- **API contract stability**: Steps shape will evolve; ensure Update endpoint is flexible (allow partial updates)
- **Frontend drag-drop**: Reflex may not have native drag-drop; may need custom CSS or workaround

---

## Acceptance Criteria (MVP)

✅ Users can create a 3-step sequence: login → GET /api/users → logout  
✅ Extract a token from login response; inject into subsequent requests  
✅ Mark setup/teardown steps; confirm measure step feeds analytics  
✅ Run sequence with 10 workers, 60-second duration  
✅ Analytics shows only measure-step metrics (not setup/teardown overhead)  
✅ Compare two sequence runs on `/compare` page  
