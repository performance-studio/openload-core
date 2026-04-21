# Test Orchestration — Revised Plan

> Replaces the previous "Sequences as separate page" approach.
> Scenarios live **inside** the create-test page, not as a separate route.

---

## What Changed

The original plan added `/sequences` and `/sequences/[sequence_id]` pages. That approach is dropped. Instead, "scenarios" are a tab-within-a-tab UI inside the existing `/create-test` page. The backend sequences CRUD and runner ideas are still relevant but are now shaped around this flow.

---

## Core Concept: Scenarios

A **Scenario** is one logical phase of a test run:
- **Pre Requests** — setup requests fired before the main load (e.g. login, seed data)
- **Main** — the actual load test (the current HTTP tab behaviour, always present)
- **Post Requests** — teardown after the main load (e.g. logout, cleanup)

Each scenario has its own URL + routes config. Global run settings (load profile, warmup, run type, execution contract, planned payload) are shared across all scenarios.

---

## UI Layout: Scenario Tab Bar

Inside each protocol tab (HTTP, gRPC, etc.) the layout becomes:

```
[ + Pre ]  [ Pre 1 × ] [ Pre 2 × ]  [ Main (active) ]  [ Post 1 × ]  [ + Post ]
─────────────────────────────────────────────────────────────────────────────────
  <per-scenario config area>
    - HTTP Load Test fields (URL, Test Name)
    - Routes card
  
─────────────────────────────────────────────────────────────────────────────────
  <global settings — always shown below scenario area>
    - Execution Contract
    - Planned Payload
    - Warmup Settings
    - Run Type
    - Submit
```

### Tab bar rules
| Rule | Detail |
|---|---|
| Main always present | Cannot be deleted or reordered |
| Pre tabs | Left side of Main; `+` button adds a new one on the far left |
| Post tabs | Right side of Main; `+` button adds a new one on the far right |
| Delete icon | Shown on every non-Main tab; removes that scenario |
| Reorder | Left `←` / Right `→` arrows on each non-Main tab; pre cannot cross into post zone and vice versa |
| Prefill | Main tab is prefilled when arriving from service "Load Test" button; pre/post start empty |
| Labels | Auto-labelled "Pre 1", "Pre 2", "Post 1", etc.; user can rename inline |

---

## State Model

### New: `ScenarioConfig` (Pydantic BaseModel)

```python
class ScenarioConfig(BaseModel):
    scenario_id: str          # uuid4 generated on creation
    label: str                # "Pre 1" | "Main" | "Post 1" — editable
    role: str                 # "pre" | "main" | "post"
    order: int                # position within role group (0-indexed)
    target_url: str = ""
    test_name: str = ""
    http_routes: list[HttpRoute] = []
```

### Changes to `LoadTestState`

```python
# New fields
scenarios: list[ScenarioConfig] = [default_main_scenario()]
active_scenario_id: str = "main"   # scenario_id of selected tab

# New computed vars
active_scenario: ScenarioConfig    # @rx.var — returns scenarios[active index]
pre_scenarios: list[ScenarioConfig]
post_scenarios: list[ScenarioConfig]

# New event handlers
def add_pre_scenario(self) -> None
def add_post_scenario(self) -> None
def delete_scenario(self, scenario_id: str) -> None
def set_active_scenario(self, scenario_id: str) -> None
def move_scenario_left(self, scenario_id: str) -> None
def move_scenario_right(self, scenario_id: str) -> None
def rename_scenario(self, scenario_id: str, label: str) -> None
def update_scenario_field(self, scenario_id: str, field: str, value: Any) -> None
def add_route_to_scenario(self, scenario_id: str) -> None
def remove_route_from_scenario(self, scenario_id: str, route_index: int) -> None
def update_route_in_scenario(self, scenario_id: str, route_index: int, field: str, value: Any) -> None
```

### Existing fields that move per-scenario
These currently live flat on `LoadTestState` but logically belong to the active scenario:
- `target_url`
- `test_name`
- `http_routes`

They remain on the state for backwards compatibility during refactor but all mutations go through `update_scenario_field`.

---

## Frontend Components

### New file: `openload_front/openload/pages/create_test/scenarios_tab_bar.py`

```python
def scenarios_tab_bar() -> rx.Component:
    """The inner tab bar with + Pre, scenario tabs, + Post."""

def scenario_tab_button(scenario: ScenarioConfig) -> rx.Component:
    """Single tab pill with label, left/right arrows, delete icon."""

def scenario_config_area() -> rx.Component:
    """Per-scenario URL + routes config, driven by active_scenario_id."""
```

### Modified: `http_tab.py`

`http_tab()` layout becomes:
```
scenarios_tab_bar()          ← new
scenario_config_area()       ← replaces http_config_card() + routes_card()
contract_and_payload_cards() ← unchanged (global)
warmup_settings_card()       ← unchanged (global)
run_type_card()              ← unchanged (global)
submission_card()            ← unchanged (global)
```

`http_config_card()` fields (URL, Test Name, Project, Service, Load Profile, Load Mode, etc.) split into:
- **Per-scenario**: URL, Test Name, Routes
- **Global** (stay in `http_config_card()`): Project, Service, Load Profile, Load Mode, Workers/RPS, Ramp-Up, Duration

---

## Payload Shape

The `http_payload_preview` and eventual POST body gains a `scenarios` array:

```json
{
  "test_name": "Checkout smoke",
  "project_iid": "proj-1",
  "service_iid": "svc-2",
  "load_profile": "baseline",
  "load_mode": "workers",
  "load_value": 10,
  "ramp_up_seconds": 10,
  "duration_seconds": 60,
  "warmup": { "enabled": false },
  "run_type": "single",
  "scenarios": [
    {
      "role": "pre",
      "label": "Pre 1",
      "order": 0,
      "target_url": "https://auth.example.com",
      "routes": [{ "method": "POST", "path": "/login", ... }]
    },
    {
      "role": "main",
      "label": "Main",
      "order": 0,
      "target_url": "https://api.example.com",
      "routes": [{ "method": "GET", "path": "/v1/products", ... }]
    },
    {
      "role": "post",
      "label": "Post 1",
      "order": 0,
      "target_url": "https://auth.example.com",
      "routes": [{ "method": "POST", "path": "/logout", ... }]
    }
  ]
}
```

---

## Backend Changes

The backend sequences CRUD (`/api/v1/sequences`) built in Phase 1 is **repurposed** to store and execute scenarios:

### What changes
- Rename `sequence` concept to `scenario_set` in code (or keep name, change meaning)
- Each `Step` in the old model maps to a `Scenario` — one HTTP target URL + list of routes
- `step.role` field already exists (`setup | measure | teardown`) → map to `pre | main | post`
- `POST /sequences/:id/run` triggers a multi-phase execution: pre scenarios → main load → post scenarios

### SequenceRunner changes
- Phase execution: run all pre scenarios once before starting load, then main load in parallel workers, then post scenarios once after
- Variable extraction (from the original plan) applies across scenario boundaries: a pre scenario can extract a token and inject it into Main routes

---

## Cleanup

| Item | Action |
|---|---|
| `/sequences` list page | Remove route; delete `list_page.py` and `detail_page.py` |
| `/sequences/[sequence_id]` detail page | Remove route |
| `SequencesState` | Merge useful parts into `LoadTestState`; delete `features/sequences/` |
| Nav links to `/sequences` | Remove from sidebar/nav if any |
| `plan_test_orchestration.md` | This file — update as phases complete |

---

## Implementation Phases

### Phase 1: Scenario UI (Frontend only, no new API calls)
1. Define `ScenarioConfig` model in state
2. Add scenario event handlers to `LoadTestState`
3. Build `scenarios_tab_bar.py` component
4. Build `scenario_config_area()` (URL + routes driven by active scenario)
5. Refactor `http_tab.py` to use new layout
6. Update `http_payload_preview` computed var to serialize `scenarios` array
7. Remove `/sequences` pages and routes
8. Confirm `reflex compile` passes

**Outcome**: Tab bar works, payload includes scenarios, no backend calls yet.

---

### Phase 2: Scenario Persistence + Execution
1. Update `POST /api/v1/runs` to accept `scenarios` array (or update sequences endpoint)
2. Backend: execute pre scenarios before main load, post after
3. Variable passing: pre scenario extractors populate vars injected into Main routes
4. Frontend: wire up submit to send full scenarios payload
5. Analytics: pre/post routes hidden from metrics; only Main routes count toward SLA

**Outcome**: Full scenario test runs; analytics shows Main-only metrics.

---

### Phase 3: Polish
1. Inline label editing (click tab label to rename)
2. Prefill from service "Load Test" button sets Main scenario target URL + service context
3. Scenario templates (e.g., "Login → Load → Logout" pre-wired)
4. Payload diff view in "Planned Payload" card showing per-scenario breakdown

---

## Acceptance Criteria

- Tab bar renders: `[ + Pre ]  [ Main ]  [ + Post ]` with Main active by default
- Clicking `+ Pre` adds a "Pre 1" tab to the left of Main with empty URL/routes
- Clicking `+ Post` adds a "Post 1" tab to the right of Main
- `×` on Pre/Post tabs removes them; Main has no `×`
- `←` / `→` arrows reorder within the pre or post group; pre cannot cross Main boundary
- "Planned Payload" JSON includes `scenarios` array with correct roles and routes
- Execution Contract, Planned Payload, Warmup Settings, Run Type stay at page bottom (global)
- `reflex compile` passes with no `rx.router` errors
