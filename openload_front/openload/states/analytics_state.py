"""Analytics state - manages filters, pagination, and runs data for the analytics page."""

import logging

from urllib.parse import quote

import reflex as rx

from ..core.api import ProjectAPIClient
from ..core.services.analytics_service import get_runs
from ..core.services.project_service import get_projects
from ..shared.constants.filters import FilterValue, SortField
from ..shared.utils import parse_query_param
from .compare_selection_state import CompareSelectionState

logger = logging.getLogger(__name__)


class AnalyticsState(rx.State):
    """Analytics feature state."""

    # Search & runs (current page only)
    search_query: str = ""
    runs: list[dict] = []
    total_count: int = 0

    # Filter states
    filter_project_iid: str = FilterValue.ALL
    filter_service_iid: str = FilterValue.ALL
    filter_status: str = FilterValue.ALL
    filter_run_type: str = "all"
    filter_kind: str = "all"
    sort_by: str = SortField.CREATED_AT
    sort_order: str = "desc"

    # Pagination
    current_page: int = 1
    page_size: int = 10

    # For selects - store simple lists of IIDs (with "all" prepended)
    projects_list: list[str] = []
    services_list: list[str] = []

    # Loading state
    is_loading: bool = False
    error_message: str = ""

    def _fetch_runs(self) -> None:
        """Fetch runs from API with current filters."""
        self.is_loading = True
        self.error_message = ""
        try:
            result = get_runs(
                page=self.current_page,
                page_size=self.page_size,
                search=(self.search_query if self.search_query else ""),
                status=(self.filter_status if self.filter_status != "all" else ""),
                project_iid=(self.filter_project_iid if self.filter_project_iid != "all" else ""),
                service_iid=(self.filter_service_iid if self.filter_service_iid != "all" else ""),
                run_type=(self.filter_run_type if self.filter_run_type != "all" else ""),
                kind=(self.filter_kind if self.filter_kind != "all" else ""),
                sort_by=self.sort_by,
                sort_order=self.sort_order,
            )
            if result.error:
                self.error_message = "Failed to load runs — check backend connectivity"
                self.runs = []
                self.total_count = 0
            else:
                self.runs = [r.model_dump() for r in result.runs]
                self.total_count = result.total
                # If this page is empty but earlier pages have data, auto-jump back
                if not self.runs and self.current_page > 1:
                    self.current_page -= 1
                    self._fetch_runs()
                    return
        except Exception as e:
            logger.error(f"Failed to fetch runs: {e}", exc_info=True)
            self.error_message = "Failed to load runs"
            self.runs = []
            self.total_count = 0
        finally:
            self.is_loading = False

    def on_mount(self):
        """Load runs and projects on mount."""
        self.error_message = ""
        # Load projects for select (cached)
        try:
            projects = get_projects()
            project_iids = [p.iid for p in projects]
            self.projects_list = ["all", *project_iids]
        except Exception as e:
            logger.error(f"Failed to load projects: {e}", exc_info=True)
            self.error_message = "Failed to load projects"
            self.projects_list = ["all"]

        # Parse URL query params for prefilled filters
        try:
            url = str(self.router.url)
            project_iid = parse_query_param(url, "project_iid")
            service_iid = parse_query_param(url, "service_iid")
            kind = parse_query_param(url, "kind")
            if project_iid:
                self.filter_project_iid = project_iid
                self.on_filter_project(project_iid)
            if service_iid:
                self.filter_service_iid = service_iid
            if kind:
                self.filter_kind = kind
        except Exception as e:
            logger.debug(f"Failed to parse URL: {e}")

        # Fetch runs
        self._fetch_runs()

    def on_filter_project(self, iid: str):
        """Load services for selected project."""
        self.filter_project_iid = iid
        self.filter_service_iid = "all"
        self.services_list = ["all"]
        self.current_page = 1

        if iid and iid != "all":
            try:
                project = ProjectAPIClient.get_project(iid)
                if project:
                    service_iids = [s.iid for s in project.services]
                    self.services_list = ["all", *service_iids]
                else:
                    self.services_list = ["all"]
            except Exception:
                self.services_list = ["all"]

        self._fetch_runs()

    def on_filter_service(self, iid: str):
        """Update service filter."""
        self.filter_service_iid = iid
        self.current_page = 1
        self._fetch_runs()

    def set_search_query(self, query: str):
        """Update search query."""
        self.search_query = query
        self.current_page = 1
        self._fetch_runs()

    def set_filter_status(self, status: str):
        """Update status filter."""
        self.filter_status = status
        self.current_page = 1
        self._fetch_runs()

    def set_filter_run_type(self, run_type: str):
        """Update run type filter."""
        self.filter_run_type = run_type
        self.current_page = 1
        self._fetch_runs()

    def set_filter_kind(self, kind: str):
        """Update protocol kind filter."""
        self.filter_kind = kind
        self.current_page = 1
        self._fetch_runs()

    def set_sort_by(self, field: str):
        """Update sort field."""
        self.sort_by = field
        self.current_page = 1
        self._fetch_runs()

    def set_sort_order(self, order: str):
        """Update sort order."""
        self.sort_order = order
        self.current_page = 1
        self._fetch_runs()

    def set_page(self, page: int):
        """Set current page."""
        if page > 0:
            self.current_page = page

    def next_page(self):
        """Go to next page."""
        if self.has_next_page:
            self.current_page += 1
            self._fetch_runs()

    def prev_page(self):
        """Go to previous page."""
        if self.current_page > 1:
            self.current_page -= 1
            self._fetch_runs()

    def get_current_page_url(self) -> str:
        """Build the current analytics page URL with all filters."""
        params = []
        if self.filter_project_iid and self.filter_project_iid != "all":
            params.append(f"project_iid={self.filter_project_iid}")
        if self.filter_service_iid and self.filter_service_iid != "all":
            params.append(f"service_iid={self.filter_service_iid}")
        if self.filter_status and self.filter_status != "all":
            params.append(f"status={self.filter_status}")
        if self.filter_run_type and self.filter_run_type != "all":
            params.append(f"run_type={self.filter_run_type}")
        if self.filter_kind and self.filter_kind != "all":
            params.append(f"kind={self.filter_kind}")
        if self.sort_by and self.sort_by != "created_at":
            params.append(f"sort_by={self.sort_by}")
        if self.sort_order and self.sort_order != "desc":
            params.append(f"sort_order={self.sort_order}")
        if self.search_query:
            params.append(f"search={quote(self.search_query, safe='')}")

        url = "/analytics"
        if params:
            url += "?" + "&".join(params)
        return url

    @rx.var
    def current_page_url_encoded(self) -> str:
        """Encoded version of current page URL for use as a query parameter."""
        url = self.get_current_page_url()
        return quote(url, safe="")

    @rx.var
    def paginated_runs_var(self) -> list[dict]:
        """Return current page of runs."""
        return self.runs

    @rx.var
    def total_pages(self) -> int:
        """Calculate total number of pages."""
        return max(
            1,
            (self.total_count + self.page_size - 1) // self.page_size,
        )

    @rx.var
    def has_next_page(self) -> bool:
        """Check if there's a next page."""
        return self.current_page < self.total_pages

    @rx.var
    def has_prev_page(self) -> bool:
        """Check if there's a previous page."""
        return self.current_page > 1

    def toggle_select_all(self):
        """Select all or deselect all (toggle based on current state)."""
        all_runs = self.get_all_filtered_runs()
        if not all_runs:
            return
        yield CompareSelectionState.toggle_select_all(all_runs)

    def get_all_filtered_runs(self) -> list[dict]:
        """Fetch all runs matching current filters (across all pages)."""
        try:
            result = get_runs(
                page=1,
                page_size=min(max(self.total_count, 1), 500),
                search=(self.search_query if self.search_query else ""),
                status=(self.filter_status if self.filter_status != "all" else ""),
                project_iid=(self.filter_project_iid if self.filter_project_iid != "all" else ""),
                service_iid=(self.filter_service_iid if self.filter_service_iid != "all" else ""),
                run_type=(self.filter_run_type if self.filter_run_type != "all" else ""),
                sort_by=self.sort_by,
                sort_order=self.sort_order,
            )
            return [r.model_dump() for r in result.runs]
        except Exception as e:
            logger.error(f"Failed to fetch all runs: {e}", exc_info=True)
            return []
