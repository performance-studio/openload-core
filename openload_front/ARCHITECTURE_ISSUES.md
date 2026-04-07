# Architecture Issues & Possible Solutions

## 1. API-Layer Pagination

**Problem:**  
`AnalyticsState.on_mount` loads all runs into `runs: list[dict]` in one shot. Filtering and pagination happen entirely client-side on the full list. With 1000+ runs this means heavy memory use and slow computed var recomputation on every state change.

**Where:** `features/analytics/state.py:42` — `get_runs()` returns everything, `filtered_runs_var` filters/sorts in-memory.

**Solution:**  
Move pagination to the backend. Add `page` and `page_size` query params to `GET /api/v1/runs`. State holds only the current page's runs plus a total count. On filter/sort/page change, refetch from API instead of recomputing from the full list. Computed vars `total_pages`, `has_next_page` derive from the count response field, not list length.

---

## 2. Parallel State Operations on Mount

**Problem:**  
`AnalyticsState.on_mount` and `ScheduledRunsState.on_mount_list` call `get_projects()` and then load their main data sequentially. Each blocks on the previous. Both also call `get_projects()` independently — duplicated network requests.

**Where:**  
- `features/analytics/state.py:39–65`  
- `features/scheduled/state.py:217–220`

**Solution:**  
Short-term: The project service already has a module-level cache (`project_service.py`). Ensure `get_projects()` is always called through it so the second call is free.  
