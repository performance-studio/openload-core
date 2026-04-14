# Comparative Analysis — Implementation Plan (Revised)

> **Status**: Planning  
> **Complexity**: Low-Medium  
> **Value**: High  
> **Dependencies**: None (all data via existing API)

---

## Concept

Users select multiple runs from the analytics or scheduled runs pages via checkboxes,
then navigate to a dedicated `/compare` page. The compare page shows a multi-run
statistics table where the **first row is always the baseline** and all other rows
are color-coded relative to it. Rows are draggable to change the baseline dynamically.
A degradation graph shows how a selected metric trended across those runs over time.

---

## Entry Points — Checkbox Selection

### Where checkboxes appear
- `/analytics` page — on each run card
- `/scheduled-runs` detail page — on each execution run row (runs linked to a scheduled run)

### How it works
1. Each run card gets a `☐ Compare` checkbox in its action area (top-right corner or inline with existing buttons — follows each page's card style)
2. Checking a run adds its `run_id` to `CompareSelectionState.selected_run_ids`
3. A "Compare (N)" button appears in the page header/toolbar once ≥ 2 runs are checked
4. Clicking "Compare (N)" navigates to `/compare` and **clears the selection state** (so returning to the page resets checkboxes)

### Selection state lives in a shared state
`CompareSelectionState` — accessible from both analytics and scheduled pages.
Holds only `selected_run_ids: list[str]` + helpers to add/remove/clear.
Cleared on navigation to `/compare`.

---

## `/compare` Page — Table

### Structure

```
┌─── Sidebar ────────────────────────────────────────────────────────┐
│                                                                    │
│  Compare Runs                                        [+ Add runs]  │
│                                                                    │
│  ┌─────────────────────────────────────────────────────────────┐  │
│  │ 🗑 │ Run Name        │ Date  │ Reqs │ Err% │ Avg │ P95 │ ... │  │
│  ├─────────────────────────────────────────────────────────────┤  │
│  │ 🗑 │ ★ baseline run  │ ...   │ ref  │ ref  │ ref │ ref │ ... │  ← baseline row (pinned top, gold border)
│  ├─────────────────────────────────────────────────────────────┤  │
│  │ 🗑 │ run-2025-01-10  │ ...   │ 🟢   │ 🔴   │ 🟢  │ 🔴  │ ... │  ← color vs baseline
│  │ 🗑 │ run-2025-01-09  │ ...   │ 🟡   │ 🟢   │ 🔴  │ 🔴  │ ... │
│  │ 🗑 │ run-2025-01-08  │ ...   │ 🔴   │ 🟢   │ 🟡  │ 🔴  │ ... │
│  └─────────────────────────────────────────────────────────────┘  │
│                                                                    │
│  ┌─── Degradation Graph ──────────────────────────────────────┐   │
│  │  Metric: [Avg RT ▾]   Route: [All ▾]   [req/s] [err%]     │   │
│  │                                                            │   │
│  │  300ms ─────────────────────────────── ●                   │   │
│  │  250ms ─────────────────── ●                               │   │
│  │  200ms ── ●                                                │   │
│  │       run-01-08    run-01-09    run-01-10                  │   │
│  └────────────────────────────────────────────────────────────┘   │
└────────────────────────────────────────────────────────────────────┘
```

---

## Table — Detailed Spec

### Columns

| Column | Source field | Notes |
|---|---|---|
| (drag handle) | — | Left edge, implicit drag affordance |
| 🗑 | — | Trash icon, removes row from comparison |
| Run Name | `run.name` | Truncated, links to run detail page |
| Date | `run.created_at` | Formatted short date |
| Status | `run.status` | Badge |
| Total Requests | `run.total_requests` | |
| Error % | `run.failures / run.total_requests * 100` | |
| Avg RT (ms) | `run.avg_time` | |
| Median RT (ms) | `run.median_time` | |
| Min RT (ms) | `run.min_time` | |
| Max RT (ms) | `run.max_time` | |
| P95 (ms) | from `request_stats` aggregated | |
| P99 (ms) | from `request_stats` aggregated | |
| Req/s | from `request_stats` aggregated | |
| Duration | `run.duration_seconds` | Informational |

Columns should be togglable (show/hide) via a column picker dropdown.

### Baseline Row (Row 0)

- **All rows are draggable**, including row 0. There is no pinned row.
- Baseline = whichever run is at index 0 in `run_order` at any given moment.
- After a drag completes, `run_order` is updated → `table_rows` recomputes → all deltas recalculate against the new row 0.
- Row 0 is visually distinct: gold/amber left border, `★ Baseline` label, cells show raw values with no color tinting.
- All other rows' colors are calculated relative to row 0.

### Cell Color Logic

For each non-baseline cell:

```
delta_pct = (cell_value - baseline_value) / baseline_value * 100

For latency metrics (avg, median, min, max, P95, P99):
  delta > +5%   → red   (regression)
  delta < -5%   → green (improvement)
  within ±5%    → neutral (gray text, no background)

For error %:
  delta > +5%   → red
  delta < -5%   → green
  within ±5%    → neutral

For throughput (req/s, total_requests):
  delta > +5%   → green (more is better)
  delta < -5%   → red
  within ±5%    → neutral
```

Each colored cell shows the raw value + a small `(+X%)` or `(-X%)` delta badge beneath it.

### Drag-to-Reorder — Implementation

Uses **Reflex Enterprise** drag-and-drop (`rxe.dnd`). Requires `reflex-enterprise` package.

**Components used:**
- `rxe.dnd.provider` — wraps the entire table (one per page, can wrap the whole compare page)
- `rxe.dnd.draggable` — wraps each `rx.table.row`
- `rxe.dnd.drop_target` — also wraps each row (each row is both draggable and a drop target)

**Pattern per row:**

```python
import reflex_enterprise as rxe

@rx.memo
def compare_row(run_id: str, index: int) -> rx.Component:
    return rxe.dnd.drop_target(
        rxe.dnd.draggable(
            rx.table.row(
                rx.table.cell(rx.icon("grip-vertical")),  # drag handle
                rx.table.cell(rx.icon_button("trash", on_click=CompareState.remove_run(run_id))),
                # ... stat cells ...
            ),
            type="run_row",
            item={"run_id": run_id, "from_index": index},
        ),
        accept="run_row",
        on_drop=CompareState.reorder_runs,   # receives {"run_id": ..., "from_index": ...} + drop index
    )
```

**`@rx.memo` is required** — without it, draggable components cause compilation errors.

**State update on drop:**

```python
def reorder_runs(self, item: dict, to_index: int):
    order = list(self.run_order)
    order.remove(item["run_id"])
    order.insert(to_index, item["run_id"])
    self.run_order = order
    # table_rows @rx.var recomputes automatically — row 0 is new baseline
```

**State holds:**
- `run_order: list[str]` — run_ids in display order; index 0 = baseline at all times.

### "+ Add runs" button (top right)

Opens a modal/drawer with a searchable list of all runs.
User can add more runs to the comparison without going back to `/analytics`.
Adds the selected run_id to `run_order` and fetches its data.

---

## Degradation Graph — Detailed Spec

This graph answers: **"How has this metric trended across these runs over time?"**

X axis = runs in chronological order (left = oldest, right = newest)  
Y axis = selected metric value  
Each point on the line = one run's value for that metric

### Controls (above the chart)

| Control | Options |
|---|---|
| Metric | Avg RT / Median RT / P95 / P99 / Req/s / Error % / Total Requests |
| Route/Path | All routes (aggregated) + individual route options (from request_stats) |
| Series | Single line or multi-line (one line per selected route) |

**Route selector** is populated from the union of all routes present in any selected run.
Selecting a specific route filters `request_stats` rows to that path.

### Default view

Two lines always shown by default:
1. **Req/s** (left Y axis, green line)
2. **Error %** (right Y axis, red line)

These give an immediate "health over time" picture without any configuration.

### Example scenarios

- 5 runs of a scheduled test, all hitting the same endpoint:
  → X axis shows run-1 through run-5 in order, line goes up = degradation
- User selects `P95` + route `GET /orders`:
  → See exactly when that endpoint started getting slower

### Graph behavior

- Baseline run is marked with a `★` annotation point on the line
- Hovering a point shows: run name, date, metric value, delta vs baseline
- Points are clickable → opens that run's detail page in a new tab
- Brush for zooming on the X axis (useful when comparing 10+ runs)

---

## State Design

### CompareSelectionState (shared, lives in `states/` or `shared/`)

Accessible from both analytics and scheduled pages.

```python
class CompareSelectionState(rx.State):
    selected_run_ids: list[str] = []

    def toggle_run(self, run_id: str):
        ids = list(self.selected_run_ids)
        if run_id in ids:
            ids.remove(run_id)
        else:
            ids.append(run_id)
        self.selected_run_ids = ids

    def clear_selection(self):
        self.selected_run_ids = []

    def navigate_to_compare(self):
        # Called by "Compare (N)" button
        # State is cleared AFTER /compare page mounts and reads it
        return rx.redirect("/compare")

    @rx.var
    def count(self) -> int:
        return len(self.selected_run_ids)

    @rx.var
    def can_compare(self) -> bool:
        return self.count >= 2
```

### CompareState (features/compare/state.py)

```python
class CompareState(rx.State):
    # Run order — index 0 is always baseline
    run_order: list[str] = []

    # Fetched data per run_id
    runs_data: dict[str, dict] = {}          # run summary
    runs_stats: dict[str, list[dict]] = {}   # request_stats per run

    # Loading
    is_loading: bool = False
    loading_run_ids: list[str] = []

    # Table UI
    visible_columns: list[str] = [
        "name", "date", "total_requests", "error_pct",
        "avg_time", "p95", "p99", "req_per_sec"
    ]

    # Graph UI
    graph_metric: str = "avg_time"       # selected metric
    graph_route: str = "all"             # selected route filter
    available_routes: list[str] = []     # union of all routes across runs

    # Add runs modal
    add_modal_open: bool = False
    add_modal_search: str = ""
    available_runs: list[dict] = []      # all runs for the modal

    # --- Computed vars ---

    @rx.var
    def baseline_id(self) -> str:
        return self.run_order[0] if self.run_order else ""

    @rx.var
    def table_rows(self) -> list[dict]:
        """Ordered rows with delta values computed vs baseline."""
        ...

    @rx.var
    def graph_data(self) -> list[dict]:
        """Chronologically ordered points for degradation chart."""
        ...

    @rx.var
    def graph_series(self) -> list[dict]:
        """One or two series (req_s + error_pct defaults, or selected metric)."""
        ...

    # --- Event handlers ---

    def on_mount(self):
        # Read CompareSelectionState.selected_run_ids
        # Populate run_order, fetch each run's data
        # Clear selection state
        ...

    def remove_run(self, run_id: str): ...
    def reorder_runs(self, item: dict, to_index: int): ...
    # No separate move_to_baseline — dragging any row to index 0 achieves this

    def set_graph_metric(self, metric: str): ...
    def set_graph_route(self, route: str): ...

    def toggle_column(self, col: str): ...

    def open_add_modal(self): ...
    def close_add_modal(self): ...
    def set_add_modal_search(self, q: str): ...
    def add_run(self, run_id: str): ...

---

## File Inventory

### New Files

```
openload_front/openload/
  states/compare_selection_state.py        # Shared checkbox selection state

  features/compare/
    __init__.py
    api.py                                 # Fetch run summary + stats
    state.py                               # CompareState (~200 lines)
    components/
      __init__.py
      compare_table.py                     # Draggable multi-run stats table
      table_cell.py                        # Color-coded delta cell component
      degradation_graph.py                 # Trend chart with metric/route controls
      add_runs_modal.py                    # Modal for adding more runs
    pages/
      __init__.py
      compare_page.py                      # /compare route
```

### Modified Files

```
openload_front/openload/shared/components/sidebar.py
  → Add sidebar_item("Compare", "git-compare-arrows", "/compare")

openload_front/openload/pages/
  → Register /compare route

openload_front/openload/states/__init__.py
  → Export CompareSelectionState

openload_front/openload/features/analytics/components/
  → Add checkbox to run cards (CompareSelectionState.toggle_run)
  → Add "Compare (N)" button to page header (visible when count >= 2)

openload_front/openload/features/scheduled/components/
  → Add same checkbox + "Compare (N)" button to execution run rows
```

### No Backend Changes Required

---

## "Compare (N)" Button Placement

Follows each page's existing style:

- **`/analytics`**: Button sits in the top filter bar (right side), next to search/sort controls. Hidden when 0 runs selected, appears with count badge when ≥ 1 is checked. Disabled until ≥ 2.
- **`/scheduled-runs` detail**: Button appears in the execution history section header, same row as the section title.

Both use the same `CompareSelectionState` — so a user could theoretically check runs from analytics, navigate to a scheduled run detail, check more runs there, then hit Compare. The selection persists across those two pages until Compare is clicked.

---

## API Calls on `/compare` Mount

For each selected `run_id`:
1. `GET /runs/:run_id` → summary stats (name, avg, median, min, max, failures, total)
2. `GET /runs/:run_id/request-stats` → per-route stats for graph route selector + P95/P99

Both calls fired in parallel per run. `is_loading` tracks overall state.
`loading_run_ids` tracks which individual runs are still fetching (for per-row spinners in the table).

---

## v2 / Out of Scope

- Persist comparison to URL: `/compare?runs=id1,id2,id3` so it's shareable/bookmarkable
- Column picker saved to localStorage
- Export comparison table as CSV
- "Pin as baseline" shortcut directly from analytics page (skips /compare flow)
```
