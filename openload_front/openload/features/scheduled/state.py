"""State for scheduled runs management."""

from __future__ import annotations

import logging

import reflex as rx
from pydantic import BaseModel

from ...core.api import ProjectAPIClient, ScheduledAPIClient
from ...states.compare_selection import CompareSelectionState
from ...core.services.project_service import get_projects
from ...shared.utils import parse_query_param

logger = logging.getLogger(__name__)


def _kv_list_to_dict(items) -> dict:
    result = {}
    if isinstance(items, list):
        for item in items:
            if hasattr(item, 'key') and item.key:
                result[item.key] = getattr(item, 'value', '')
    return result


def serialize_http_routes(http_routes) -> list[dict]:
    """Serialize HTTPRouteConfig objects or dicts to API format."""
    routes = []
    for route in http_routes:
        if isinstance(route, dict):
            routes.append(route)
        else:
            route_dict = {
                "method": route.method,
                "path": route.path,
                "scheme": None if getattr(route, 'scheme', 'inherit') == "inherit" else route.scheme,
                "http_version": None if getattr(route, 'http_version', 'inherit') == "inherit" else route.http_version,
                "headers": _kv_list_to_dict(route.headers),
                "query_params": _kv_list_to_dict(route.query_params),
                "path_params": _kv_list_to_dict(route.path_params),
                "body_payload": {},  # Simplified for now
                "weight": int(getattr(route, 'weight', '100') or "100"),
                "success_criteria": {
                    "expected_status_code": int(getattr(route, 'expected_status_code', '200') or "200"),
                    "p99_latency_ms": int(getattr(route, 'p99_latency_ms', '199') or "199"),
                },
            }
            routes.append(route_dict)
    return routes


class ScheduledRunData(BaseModel):
    """Scheduled run data model."""

    id: int = 0
    scheduled_run_id: str = ""
    name: str = ""
    kind: str = ""
    target_url: str = ""
    load_profile: str = ""
    load_mode: str = "workers"
    load_value: int = 0
    ramp_up_seconds: int = 0
    duration_seconds: int = 0
    cron_expression: str = ""
    is_active: bool = True
    project_iid: str = ""
    service_iid: str = ""
    routes: list[dict] = []
    last_run_at: str = ""
    next_run_at: str = ""
    created_at: str = ""
    updated_at: str = ""


class ScheduledRunsState(rx.State):
    """State for scheduled runs feature."""

    # List of scheduled runs
    scheduled_runs: list[ScheduledRunData] = []
    current_scheduled_run: ScheduledRunData = ScheduledRunData()
    editing_sched_id: str = ""

    # Filters
    search_query: str = ""
    filter_project_iid: str = "all"
    filter_service_iid: str = "all"
    filter_active: str = "all"  # "all" | "active" | "inactive"
    sort_by: str = "created_at"
    sort_order: str = "desc"

    # Filter options (dropdowns)
    projects_list: list[str] = ["all"]
    services_list: list[str] = ["all"]

    # Related runs (for detail page)
    related_runs: list[dict] = []
    execution_sort_by: str = "created_at"  # Field to sort by
    execution_sort_order: str = "desc"  # "asc" or "desc"

    # UI state
    is_loading: bool = False
    error_message: str = ""
    deletion_in_progress: bool = False
    is_deleted: bool = False

    def set_search_query(self, value: str) -> None:
        """Set search query."""
        self.search_query = value

    def set_filter_project_iid(self, value: str) -> None:
        """Set project filter."""
        self.filter_project_iid = value
        self.filter_service_iid = "all"

    def set_filter_service_iid(self, value: str) -> None:
        """Set service filter."""
        self.filter_service_iid = value

    def set_filter_active(self, value: str) -> None:
        """Set active filter."""
        self.filter_active = value

    def set_sort_by(self, value: str) -> None:
        """Set sort field."""
        self.sort_by = value

    def set_sort_order(self, value: str) -> None:
        """Set sort order."""
        self.sort_order = value

    def load_scheduled_runs(self) -> None:
        """Load scheduled runs from API."""
        self.is_loading = True
        self.error_message = ""

        try:
            params = {}
            # Only send project filter if not "all"
            if self.filter_project_iid and self.filter_project_iid != "all":
                params["project_iid"] = self.filter_project_iid
            # Only send service filter if not "all"
            if self.filter_service_iid and self.filter_service_iid != "all":
                params["service_iid"] = self.filter_service_iid
            if self.filter_active != "all":
                params["is_active"] = self.filter_active == "active"

            runs = ScheduledAPIClient.list_scheduled_runs(**params)
            self.scheduled_runs = [ScheduledRunData(**r) for r in runs]
        except Exception as e:
            self.error_message = str(e)
            self.scheduled_runs = []
        finally:
            self.is_loading = False

    def load_scheduled_run_detail(self, scheduled_run_id: str) -> None:
        """Load detail for a specific scheduled run."""
        self.is_loading = True
        self.error_message = ""

        try:
            run_data = ScheduledAPIClient.get_scheduled_run(scheduled_run_id)
            if not run_data:
                self.error_message = f"Failed to load scheduled run {scheduled_run_id} - empty response"
                self.current_scheduled_run = ScheduledRunData()
                return

            self.current_scheduled_run = ScheduledRunData(**run_data)
            # Load related runs (executions) for this scheduled run
            self.load_scheduled_run_executions(scheduled_run_id)
        except Exception as e:
            logger.error(f"Load detail error: {e}", exc_info=True)
            self.error_message = f"Error loading scheduled run: {str(e)}"
            self.current_scheduled_run = ScheduledRunData()
        finally:
            self.is_loading = False

    def load_scheduled_run_executions(self, scheduled_run_id: str) -> None:
        """Load execution history for a scheduled run."""
        try:
            runs = ScheduledAPIClient.get_scheduled_run_executions(scheduled_run_id)
            # Convert run dicts to proper format
            self.related_runs = runs if isinstance(runs, list) else []
        except Exception as e:
            self.error_message = str(e)
            self.related_runs = []

    def toggle_scheduled_run(self, scheduled_run_id: str, is_active: bool) -> None:
        """Toggle active status of a scheduled run."""
        try:
            response = ScheduledAPIClient.toggle_scheduled_run(scheduled_run_id, is_active)
            # Only update local state if API call succeeded
            if response.get("ok"):
                for run in self.scheduled_runs:
                    if run.scheduled_run_id == scheduled_run_id:
                        run.is_active = is_active
                        break
            else:
                self.error_message = response.get("error", "Failed to toggle scheduled run")
        except Exception as e:
            self.error_message = str(e)

    def delete_scheduled_run(self, scheduled_run_id: str) -> None:
        """Delete a scheduled run."""
        try:
            response = ScheduledAPIClient.delete_scheduled_run(scheduled_run_id)
            # Only update local state if API call succeeded
            if response.get("ok"):
                self.scheduled_runs = [
                    r for r in self.scheduled_runs if r.scheduled_run_id != scheduled_run_id
                ]
            else:
                self.error_message = response.get("error", "Failed to delete scheduled run")
        except Exception as e:
            self.error_message = str(e)

    def toggle_current_scheduled_run(self) -> None:
        """Toggle the current scheduled run (enable/disable)."""
        if self.current_scheduled_run.scheduled_run_id:
            new_state = not self.current_scheduled_run.is_active
            try:
                response = ScheduledAPIClient.toggle_scheduled_run(
                    self.current_scheduled_run.scheduled_run_id, new_state
                )
                # Only update UI if API call succeeded
                if response.get("ok"):
                    # Reload full scheduled run detail to get updated next_run_at
                    self.load_scheduled_run_detail(self.current_scheduled_run.scheduled_run_id)
                else:
                    self.error_message = response.get("error", "Failed to toggle scheduled run")
            except Exception as e:
                self.error_message = str(e)

    def delete_current_scheduled_run(self) -> None:
        """Delete the current scheduled run and redirect on success."""
        if self.current_scheduled_run.scheduled_run_id:
            self.deletion_in_progress = True
            sched_id = self.current_scheduled_run.scheduled_run_id
            try:
                response = ScheduledAPIClient.delete_scheduled_run(sched_id)
                # Only trigger redirect and clear state if deletion succeeded
                if response.get("ok"):
                    # Remove from the list too
                    self.scheduled_runs = [
                        r for r in self.scheduled_runs if r.scheduled_run_id != sched_id
                    ]
                    self.current_scheduled_run = ScheduledRunData()
                    self.is_deleted = True
                else:
                    self.error_message = response.get("error", "Failed to delete scheduled run")
            except Exception as e:
                self.error_message = str(e)
            finally:
                self.deletion_in_progress = False

    @rx.var
    def _scheduled_run_id_from_params(self) -> str:
        """Extract scheduled run ID from query parameters."""
        return parse_query_param(str(self.router.url), "sched_id")

    def on_mount_list(self) -> None:
        """On mount for scheduled runs list page."""
        self._load_projects()
        self.load_scheduled_runs()

    def _load_projects(self) -> None:
        """Load projects list for filter dropdown."""
        try:
            projects = get_projects()
            self.projects_list = ["all"] + [p.get("iid", "") for p in projects if p.get("iid")]
        except Exception as e:
            logger.error(f"Failed to load projects for scheduled runs: {e}", exc_info=True)
            self.error_message = "Failed to load projects. Please refresh."
            self.projects_list = ["all"]

    def on_filter_project(self, iid: str) -> None:
        """When project filter changes, load its services."""
        # Keep "all" as "all" for consistency
        self.filter_project_iid = iid
        # Reset service filter when project changes
        self.filter_service_iid = "all"

        # Load services for the selected project
        if iid == "all":
            # Show "all" when no project is selected
            self.services_list = ["all"]
        else:
            # Load services for the specific project
            try:
                project = ProjectAPIClient.get_project(iid)
                services = project.get("services", [])
                self.services_list = ["all"] + [s.get("iid", "") for s in services if s.get("iid")]
            except Exception:
                self.services_list = ["all"]

        self.load_scheduled_runs()

    def on_filter_service(self, iid: str) -> None:
        """When service filter changes, reload."""
        # Keep "all" as "all" for consistency
        self.filter_service_iid = iid
        self.load_scheduled_runs()

    def set_execution_sort_by(self, field: str) -> None:
        """Set execution history sort field."""
        self.execution_sort_by = field

    def set_execution_sort_order(self, order: str) -> None:
        """Set execution history sort order."""
        self.execution_sort_order = order

    @rx.var
    def detail_page_back_url_encoded(self) -> str:
        """Returns the URL-encoded back URL pointing to this scheduled run's detail page."""
        sched_id = self.current_scheduled_run.scheduled_run_id
        # Encode '?' as '%3F' so it doesn't break URL query param parsing
        return f"/scheduled-runs/scheduled-run%3Fsched_id={sched_id}"

    @rx.var
    def sorted_related_runs(self) -> list[dict]:
        """Sort related runs by field and order."""
        runs = self.related_runs[:]

        # Sort by the selected field
        reverse = self.execution_sort_order == "desc"

        # Handle different field types
        if self.execution_sort_by == "created_at":
            # Dates are ISO strings, can be sorted directly
            runs.sort(key=lambda r: r.get("created_at", ""), reverse=reverse)
        elif self.execution_sort_by == "total_requests":
            runs.sort(key=lambda r: r.get("total_requests", 0), reverse=reverse)
        elif self.execution_sort_by == "avg_time":
            runs.sort(key=lambda r: r.get("avg_time", 0), reverse=reverse)
        elif self.execution_sort_by == "status":
            runs.sort(key=lambda r: r.get("status", ""), reverse=reverse)

        return runs

    def toggle_select_all(self):
        """Select all or deselect all runs in execution history.

        Note: select_all_runs validates by project/service of the first run,
        silently dropping any mismatched runs. Scheduled runs in execution history
        all share the same scheduled run config so this is safe in practice.
        """
        if not self.related_runs:
            return
        yield CompareSelectionState.toggle_select_all(self.related_runs)

    def on_mount_edit(self) -> None:
        """On mount for edit scheduled run page — loads data then yields prefill to LoadTestState."""
        from ..load_test.state import LoadTestState

        sched_id = self._scheduled_run_id_from_params
        if not sched_id:
            return

        self.editing_sched_id = sched_id
        self.is_loading = True
        self.error_message = ""

        try:
            run_data = ScheduledAPIClient.get_scheduled_run(sched_id)
            if not run_data:
                self.error_message = f"Scheduled run not found: {sched_id}"
                self.is_loading = False
                return
            self.current_scheduled_run = ScheduledRunData(**run_data)
        except Exception as e:
            self.error_message = f"Error loading scheduled run: {str(e)}"
            self.is_loading = False
            return

        self.is_loading = False
        # yield dispatches the prefill to LoadTestState's event queue — this is the correct
        # cross-state pattern in Reflex
        yield LoadTestState.prefill_from_scheduled_run(self.current_scheduled_run.model_dump())

    def update_scheduled_run(self) -> None:
        """Delegate update to LoadTestState which owns all form values."""
        from ..load_test.state import LoadTestState
        yield LoadTestState.submit_scheduled_run_edit()

    def on_mount_detail(self) -> None:
        """On mount for scheduled run detail page."""
        self.is_deleted = False
        sched_id = self._scheduled_run_id_from_params
        if sched_id:
            self.load_scheduled_run_detail(sched_id)

    @rx.var
    def filtered_scheduled_runs(self) -> list[ScheduledRunData]:
        """Filter and sort scheduled runs."""
        runs = self.scheduled_runs

        # Filter by search query
        if self.search_query:
            query = self.search_query.lower()
            runs = [r for r in runs if query in r.name.lower()]

        # Filter by active status
        if self.filter_active == "active":
            runs = [r for r in runs if r.is_active]
        elif self.filter_active == "inactive":
            runs = [r for r in runs if not r.is_active]

        # Sort
        reverse = self.sort_order == "desc"
        if self.sort_by == "created_at":
            runs = sorted(runs, key=lambda r: r.created_at, reverse=reverse)
        elif self.sort_by == "name":
            runs = sorted(runs, key=lambda r: r.name, reverse=reverse)

        return runs
