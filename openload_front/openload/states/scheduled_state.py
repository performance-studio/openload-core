"""Scheduled runs state - manages scheduled load test runs."""

import asyncio
import logging

import reflex as rx

from ..core.api import ProjectAPIClient
from ..core.services.project_service import get_projects
from ..core.services.scheduled_service import (
    delete_scheduled_run,
    get_scheduled_run,
    get_scheduled_run_executions,
    list_scheduled_runs,
    toggle_scheduled_run,
)
from ..shared.models.scheduled_run import ScheduledRunData
from ..shared.utils import parse_query_param
from .compare_selection_state import CompareSelectionState

logger = logging.getLogger(__name__)

FORM_EDITABLE_SCHEDULED_KINDS = {"http", "grpc", "websocket"}

_SORT_COMBINED_MAP: dict[str, tuple[str, str]] = {
    "Date ↓": ("created_at", "desc"),
    "Date ↑": ("created_at", "asc"),
    "Requests ↓": ("total_requests", "desc"),
    "Requests ↑": ("total_requests", "asc"),
    "Avg Time ↓": ("avg_time", "desc"),
    "Avg Time ↑": ("avg_time", "asc"),
    "Status ↓": ("status", "desc"),
    "Status ↑": ("status", "asc"),
}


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
    execution_sort_combined: str = "Date ↓"  # Combined sort label for UI
    exec_page: int = 1
    exec_page_size: int = 10
    exec_total: int = 0

    # UI state
    is_loading: bool = False
    is_exec_loading: bool = False
    is_toggling: bool = False
    error_message: str = ""
    deletion_in_progress: bool = False
    is_deleted: bool = False
    show_delete_confirm: bool = False

    @rx.var
    def current_scheduled_run_form_editable(self) -> bool:
        return self.current_scheduled_run.kind in FORM_EDITABLE_SCHEDULED_KINDS

    @rx.var
    def current_scheduled_run_edit_message(self) -> str:
        kind = self.current_scheduled_run.kind or "unknown"
        return (
            f"Form editing is currently available only for HTTP, gRPC, and WebSocket jobs. "
            f"This {kind} scheduled run must be edited via payload or API."
        )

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

            runs = list_scheduled_runs(**params)
            self.scheduled_runs = [ScheduledRunData(**r.model_dump()) for r in runs]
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
            run_data = get_scheduled_run(scheduled_run_id)
            if not run_data:
                self.error_message = f"Failed to load scheduled run {scheduled_run_id} - empty response"
                self.current_scheduled_run = ScheduledRunData()
                return

            self.current_scheduled_run = ScheduledRunData(**run_data.model_dump())
            # Load related runs (executions) for this scheduled run
            self.load_scheduled_run_executions(scheduled_run_id)
        except Exception as e:
            logger.error(f"Load detail error: {e}", exc_info=True)
            self.error_message = f"Error loading scheduled run: {e!s}"
            self.current_scheduled_run = ScheduledRunData()
        finally:
            self.is_loading = False

    def load_scheduled_run_executions(self, scheduled_run_id: str) -> None:
        """Load paginated execution history for a scheduled run."""
        try:
            result = get_scheduled_run_executions(
                scheduled_run_id,
                page=self.exec_page,
                page_size=self.exec_page_size,
            )
            self.related_runs = [r.model_dump() for r in result.runs]
            self.exec_total = result.total
        except Exception as e:
            logger.error(f"Load executions error: {e}", exc_info=True)
            self.error_message = str(e)
            self.related_runs = []
            self.exec_total = 0

    def toggle_scheduled_run_action(self, scheduled_run_id: str, is_active: bool) -> None:
        """Toggle active status of a scheduled run."""
        try:
            response = toggle_scheduled_run(scheduled_run_id, is_active)
            if response.ok:
                # Reflex does not detect in-place list mutations — reassign the whole list.
                # API returns the full updated entity; fall back to patching is_active if absent.
                updated = response.data
                if updated:
                    self.scheduled_runs = [
                        ScheduledRunData(**updated) if r.scheduled_run_id == scheduled_run_id else r
                        for r in self.scheduled_runs
                    ]
                else:
                    self.scheduled_runs = [
                        r.model_copy(update={"is_active": is_active}) if r.scheduled_run_id == scheduled_run_id else r
                        for r in self.scheduled_runs
                    ]
            else:
                self.error_message = response.error
        except Exception as e:
            self.error_message = str(e)

    def delete_scheduled_run_action(self, scheduled_run_id: str) -> None:
        """Delete a scheduled run."""
        try:
            response = delete_scheduled_run(scheduled_run_id)
            # Only update local state if API call succeeded
            if response.ok:
                self.scheduled_runs = [r for r in self.scheduled_runs if r.scheduled_run_id != scheduled_run_id]
            else:
                self.error_message = response.error
        except Exception as e:
            self.error_message = str(e)

    @rx.event(background=True)
    async def toggle_current_scheduled_run(self):
        """Toggle the current scheduled run (enable/disable).

        Runs in background so the HTTP call doesn't hold the state lock.
        is_toggling is set atomically before the call; the spinner shows
        immediately without a yield.
        """
        async with self:
            if self.is_toggling or not self.current_scheduled_run.scheduled_run_id:
                return
            self.is_toggling = True
            sched_id = self.current_scheduled_run.scheduled_run_id
            new_state = not self.current_scheduled_run.is_active

        try:
            response = await asyncio.to_thread(toggle_scheduled_run, sched_id, new_state)
            async with self:
                if response.ok and response.data:
                    self.current_scheduled_run = ScheduledRunData(**response.data)
                elif not response.ok:
                    self.error_message = response.error
        except Exception as e:
            async with self:
                self.error_message = str(e)
        finally:
            async with self:
                self.is_toggling = False

    def open_delete_confirm(self) -> None:
        """Open the delete confirmation dialog."""
        self.show_delete_confirm = True

    def close_delete_confirm(self) -> None:
        """Close the delete confirmation dialog."""
        self.show_delete_confirm = False

    def delete_current_scheduled_run(self):
        """Delete the current scheduled run and redirect on success."""
        if not self.current_scheduled_run.scheduled_run_id:
            return
        self.show_delete_confirm = False
        self.deletion_in_progress = True
        sched_id = self.current_scheduled_run.scheduled_run_id
        try:
            response = delete_scheduled_run(sched_id)
            if response.ok:
                self.scheduled_runs = [r for r in self.scheduled_runs if r.scheduled_run_id != sched_id]
                self.current_scheduled_run = ScheduledRunData()
                self.deletion_in_progress = False
                yield rx.toast.success("Scheduled run deleted", duration=3000)
                yield rx.redirect("/scheduled-runs")
                return
            else:
                self.error_message = response.error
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
            self.projects_list = ["all"] + [p.iid for p in projects if p.iid]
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
                if project:
                    self.services_list = ["all"] + [s.iid for s in project.services if s.iid]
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

    def set_execution_sort_combined(self, value: str) -> None:
        """Set combined sort label and update field/order accordingly."""
        self.execution_sort_combined = value
        if value in _SORT_COMBINED_MAP:
            field, order = _SORT_COMBINED_MAP[value]
            self.execution_sort_by = field
            self.execution_sort_order = order

    @rx.var
    def exec_total_pages(self) -> int:
        """Total number of execution history pages."""
        return max(1, (self.exec_total + self.exec_page_size - 1) // self.exec_page_size)

    @rx.var
    def exec_has_prev(self) -> bool:
        """Whether a previous page exists."""
        return self.exec_page > 1

    @rx.var
    def exec_has_next(self) -> bool:
        """Whether a next page exists."""
        return self.exec_page < self.exec_total_pages

    @rx.event(background=True)
    async def exec_go_prev(self):
        """Navigate to the previous execution history page."""
        async with self:
            if not self.exec_has_prev or self.is_exec_loading:
                return
            old_page = self.exec_page
            self.exec_page -= 1
            self.is_exec_loading = True
            sched_id = self.current_scheduled_run.scheduled_run_id
            page = self.exec_page
            page_size = self.exec_page_size

        if not sched_id:
            async with self:
                self.exec_page = old_page
                self.is_exec_loading = False
            return

        try:
            result = await asyncio.to_thread(get_scheduled_run_executions, sched_id, page, page_size)
            async with self:
                self.related_runs = [r.model_dump() for r in result.runs]
                self.exec_total = result.total
        except Exception as e:
            async with self:
                self.exec_page = old_page
                self.error_message = str(e)
        finally:
            async with self:
                self.is_exec_loading = False

    @rx.event(background=True)
    async def exec_go_next(self):
        """Navigate to the next execution history page."""
        async with self:
            if not self.exec_has_next or self.is_exec_loading:
                return
            old_page = self.exec_page
            self.exec_page += 1
            self.is_exec_loading = True
            sched_id = self.current_scheduled_run.scheduled_run_id
            page = self.exec_page
            page_size = self.exec_page_size

        if not sched_id:
            async with self:
                self.exec_page = old_page
                self.is_exec_loading = False
            return

        try:
            result = await asyncio.to_thread(get_scheduled_run_executions, sched_id, page, page_size)
            async with self:
                self.related_runs = [r.model_dump() for r in result.runs]
                self.exec_total = result.total
        except Exception as e:
            async with self:
                self.exec_page = old_page
                self.error_message = str(e)
        finally:
            async with self:
                self.is_exec_loading = False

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
        match self.execution_sort_by:
            case "created_at":
                runs.sort(key=lambda r: r.get("created_at", ""), reverse=reverse)
            case "total_requests":
                runs.sort(key=lambda r: r.get("total_requests", 0), reverse=reverse)
            case "avg_time":
                runs.sort(key=lambda r: r.get("avg_time", 0), reverse=reverse)
            case "status":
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
        from .load_test_state import LoadTestState

        self.error_message = ""
        sched_id = self._scheduled_run_id_from_params
        if not sched_id:
            return

        self.editing_sched_id = sched_id
        self.is_loading = True

        try:
            run_data = get_scheduled_run(sched_id)
            if not run_data:
                self.error_message = f"Scheduled run not found: {sched_id}"
                self.is_loading = False
                return
            self.current_scheduled_run = ScheduledRunData(**run_data.model_dump())
            if not self.current_scheduled_run_form_editable:
                self.error_message = self.current_scheduled_run_edit_message
                self.is_loading = False
                return
        except Exception as e:
            self.error_message = f"Error loading scheduled run: {e!s}"
            self.is_loading = False
            return

        self.is_loading = False
        # yield dispatches the prefill to LoadTestState's event queue — this is the correct
        # cross-state pattern in Reflex
        yield LoadTestState.prefill_from_scheduled_run(self.current_scheduled_run.model_dump())

    def update_scheduled_run(self) -> None:
        """Delegate update to LoadTestState which owns all form values."""
        from .load_test_state import LoadTestState

        yield LoadTestState.submit_scheduled_run_edit()

    def on_mount_detail(self) -> None:
        """On mount for scheduled run detail page."""
        self.is_deleted = False
        self.exec_page = 1
        self.exec_total = 0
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
