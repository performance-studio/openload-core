"""Analytics feature state."""

import reflex as rx

from . import api
from ...core.api import ProjectAPIClient


class AnalyticsState(rx.State):
    """Analytics feature state."""

    # Search & runs
    search_query: str = ""
    runs: list[dict] = []

    # Filter states
    filter_project_iid: str = "all"  # "all" or project IID
    filter_service_iid: str = "all"  # "all" or service IID
    filter_status: str = "all"  # "all", "queued", "running", "completed", "failed"
    sort_by: str = "created_at"  # "created_at", "name", "status"
    sort_order: str = "desc"  # "asc", "desc"

    # For selects - store simple lists of IIDs (with "all" prepended)
    projects_list: list[str] = []
    services_list: list[str] = []

    def on_mount(self):
        """Load runs and projects on mount."""
        # Load runs
        self.runs = api.get_runs()

        # Load projects for select
        try:
            projects = ProjectAPIClient.list_projects()
            project_iids = [p.get("iid", "") for p in projects]
            self.projects_list = ["all"] + project_iids
        except Exception:
            self.projects_list = ["all"]

        # Parse URL query params for prefilled filters
        try:
            url = self.router.url
            if "project_iid=" in url:
                start = url.find("project_iid=") + len("project_iid=")
                end = url.find("&", start)
                if end == -1:
                    end = len(url)
                self.filter_project_iid = url[start:end]
                self.on_filter_project(self.filter_project_iid)
            if "service_iid=" in url:
                start = url.find("service_iid=") + len("service_iid=")
                end = url.find("&", start)
                if end == -1:
                    end = len(url)
                self.filter_service_iid = url[start:end]
        except Exception:
            pass

    def on_filter_project(self, iid: str):
        """Load services for selected project."""
        self.filter_project_iid = iid
        self.filter_service_iid = "all"
        self.services_list = ["all"]

        if iid and iid != "all":
            try:
                project = ProjectAPIClient.get_project(iid)
                services = project.get("services", [])
                service_iids = [s.get("iid", "") for s in services]
                self.services_list = ["all"] + service_iids
            except Exception:
                self.services_list = ["all"]

    def on_filter_service(self, iid: str):
        """Update service filter."""
        self.filter_service_iid = iid

    def set_search_query(self, query: str):
        """Update search query."""
        self.search_query = query

    def set_filter_status(self, status: str):
        """Update status filter."""
        self.filter_status = status

    def set_sort_by(self, field: str):
        """Update sort field."""
        self.sort_by = field

    def set_sort_order(self, order: str):
        """Update sort order."""
        self.sort_order = order

    def get_current_page_url(self) -> str:
        """Build the current analytics page URL with all filters."""
        params = []
        if self.filter_project_iid and self.filter_project_iid != "all":
            params.append(f"project_iid={self.filter_project_iid}")
        if self.filter_service_iid and self.filter_service_iid != "all":
            params.append(f"service_iid={self.filter_service_iid}")
        if self.filter_status and self.filter_status != "all":
            params.append(f"status={self.filter_status}")
        if self.sort_by and self.sort_by != "created_at":
            params.append(f"sort_by={self.sort_by}")
        if self.sort_order and self.sort_order != "desc":
            params.append(f"sort_order={self.sort_order}")
        if self.search_query:
            params.append(f"search={self.search_query}")

        url = "/analytics"
        if params:
            url += "?" + "&".join(params)
        return url

    @rx.var
    def current_page_url_encoded(self) -> str:
        """Encoded version of current page URL for use as a query parameter."""
        url = self.get_current_page_url()
        # URL-encode special characters so the URL works as a query parameter
        return url.replace('?', '%3F').replace('&', '%26').replace('/', '%2F').replace('=', '%3D')

    @rx.var
    def filtered_runs_var(self) -> list[dict]:
        """Filter and sort runs."""
        result = self.runs[:]

        # Search filter
        if self.search_query:
            query = self.search_query.lower()
            result = [
                r for r in result
                if query in str(r.get("name", "")).lower()
                or query in str(r.get("project_iid", "")).lower()
                or query in str(r.get("service_iid", "")).lower()
            ]

        # Status filter
        if self.filter_status != "all":
            result = [
                r for r in result
                if r.get("status", "") == self.filter_status
            ]

        # Project filter (skip if "all" selected)
        if self.filter_project_iid and self.filter_project_iid != "all":
            result = [
                r for r in result
                if r.get("project_iid", "") == self.filter_project_iid
            ]

        # Service filter (skip if "all" selected)
        if self.filter_service_iid and self.filter_service_iid != "all":
            result = [
                r for r in result
                if r.get("service_iid", "") == self.filter_service_iid
            ]

        # Sort
        reverse = self.sort_order == "desc"
        if self.sort_by == "name":
            result.sort(key=lambda r: r.get("name", ""), reverse=reverse)
        elif self.sort_by == "status":
            result.sort(key=lambda r: r.get("status", ""), reverse=reverse)
        else:  # created_at (use ID as proxy, higher ID = newer)
            result.sort(key=lambda r: r.get("id", 0), reverse=reverse)

        # Format numeric values and timestamp for display
        formatted_result = []
        for r in result:
            formatted_run = r.copy()
            # Format time values to 2 decimal places
            for key in ["median_time", "avg_time", "min_time", "max_time"]:
                if key in formatted_run and formatted_run[key] is not None:
                    try:
                        value = float(formatted_run[key])
                        formatted_run[key] = f"{value:.2f}"
                    except (ValueError, TypeError):
                        pass

            # Format created_at timestamp
            if "created_at" in formatted_run and formatted_run[
                "created_at"
            ]:
                try:
                    from datetime import datetime
                    dt = datetime.fromisoformat(
                        formatted_run["created_at"].replace("Z", "+00:00")
                    )
                    formatted_run["created_at"] = (
                        dt.strftime("%H:%M:%S %-d %b %Y").lower()
                    )
                except Exception:
                    pass

            formatted_result.append(formatted_run)

        return formatted_result
