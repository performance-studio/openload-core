import logging

from copy import deepcopy
from urllib.parse import quote

import reflex as rx

from ..core.entities.project_models import ProjectModel, ServiceModel
from ..core.services.analytics_service import get_runs
from ..core.services.project_service import (
    create_project,
    create_service,
    delete_project,
    delete_service,
    get_project,
    get_service,
    list_projects_paginated,
    update_project,
    update_service,
)
from ..shared.utils.api import _to_dict_list
from ..shared.utils.formatting import _iid_from_name
from ..shared.utils.url import _url_path

logger = logging.getLogger(__name__)


class ProjectState(rx.State):
    # ---- list ----
    projects: list[ProjectModel] = []
    projects_page: int = 1
    projects_page_size: int = 20
    projects_total: int = 0

    # ---- project detail ----
    current_project: ProjectModel = ProjectModel()
    current_services: list[ServiceModel] = []
    services_page: int = 1
    services_page_size: int = 20

    # ---- service detail ----
    current_service: ServiceModel = ServiceModel()

    # ---- create project form ----
    p_name: str = ""
    p_iid: str = ""
    p_description: str = ""

    # ---- create service form ----
    s_name: str = ""
    s_iid: str = ""
    s_description: str = ""
    s_protocol: str = "http"
    s_http_base_url: str = ""
    s_grpc_base_url: str = ""
    s_http_urls: list[dict] = []
    s_grpc_methods: list[dict] = []
    # context: which project this service belongs to
    s_project_iid: str = ""

    # ---- service edit/delete dialog ----
    show_service_edit_dialog: bool = False
    show_service_delete_dialog: bool = False
    se_name: str = ""
    se_description: str = ""
    se_protocol: str = "http"
    se_http_base_url: str = ""
    se_grpc_base_url: str = ""
    se_http_urls: list[dict] = []
    se_grpc_methods: list[dict] = []
    editing_se_iid: bool = False
    se_edit_iid: str = ""

    # ---- routes/methods edit dialog ----
    show_routes_edit_dialog: bool = False
    re_http_urls: list[dict] = []
    re_grpc_methods: list[dict] = []

    # ---- ui ----
    is_submitting: bool = False
    error_message: str = ""

    # ---- service run history ----
    srv_runs: list[dict] = []
    srv_total_count: int = 0
    srv_current_page: int = 1
    srv_page_size: int = 10
    srv_search_query: str = ""
    srv_filter_status: str = "all"
    srv_filter_run_type: str = "all"
    srv_filter_kind: str = "all"
    srv_sort_by: str = "created_at"
    srv_sort_order: str = "desc"
    srv_is_loading: bool = False

    # ---- project edit/delete dialog ----
    show_edit_dialog: bool = False
    show_delete_dialog: bool = False
    p_edit_name: str = ""
    p_edit_description: str = ""
    editing_p_iid: bool = False
    p_edit_iid: str = ""

    # ---------- computed vars (pure — no side effects) ----------

    @rx.var
    def _router_path(self) -> str:
        """Current URL path, e.g. /project/n8n"""
        return _url_path(self.router)

    @rx.var
    def _route_project_iid(self) -> str:
        """Extract project IID from /project/[iid] route."""
        path = self._router_path
        if "/project/" in path:
            segment = path.split("/project/")[1]
            iid = segment.strip("/").split("?")[0].split("#")[0]
            return iid
        return ""

    @rx.var
    def _route_service_project_iid(self) -> str:
        """Extract project_iid from /service/[project_iid]/[iid] route."""
        path = self._router_path
        if path.startswith("/service/"):
            parts = path.split("/service/")[1].strip("/").split("/")
            if len(parts) >= 2:
                return parts[0]
        return ""

    @rx.var
    def _route_service_iid(self) -> str:
        """Extract service iid from /service/[project_iid]/[iid] route."""
        path = self._router_path
        if path.startswith("/service/"):
            parts = path.split("/service/")[1].strip("/").split("/")
            if len(parts) >= 2:
                return parts[1]
        return ""

    @rx.var
    def _route_create_service_project_iid(self) -> str:
        """Extract project_iid from /create-service/[project_iid] route."""
        path = self._router_path
        if path.startswith("/create-service/"):
            return path.split("/create-service/")[1].strip("/").split("?")[0]
        return ""

    # ---------- list page ----------

    def on_mount_list(self):
        """Load projects on page mount."""
        result = list_projects_paginated(
            page=self.projects_page,
            page_size=self.projects_page_size,
        )
        if result.error:
            self.error_message = "Failed to load projects — check backend connectivity"
            self.projects = []
            self.projects_total = 0
        else:
            self.projects = result.projects
            self.projects_total = result.total
            self.error_message = ""

    # ---------- project detail page ----------

    def on_mount_project_detail(self):
        """Load project when component mounts (router is ready at this point)."""
        iid = self._route_project_iid
        if not iid:
            self.current_project = ProjectModel()
            self.current_services = []
            self.error_message = "Could not extract project ID from URL"
            return

        data = get_project(iid)
        if data is None:
            self.current_project = ProjectModel()
            self.current_services = []
            self.error_message = f"Project '{iid}' not found."
            return

        self.current_project = data
        self.current_services = data.services
        self.services_page = 1
        self.error_message = ""
        # Reset edit/delete dialog state when loading a new project
        self.show_edit_dialog = False
        self.show_delete_dialog = False
        self.p_edit_name = ""
        self.p_edit_description = ""

    # ---------- service detail page ----------

    def on_mount_service_detail(self):
        """Load service when component mounts."""
        project_iid = self._route_service_project_iid
        service_iid = self._route_service_iid

        if not project_iid or not service_iid:
            self.current_service = ServiceModel()
            return

        data = get_service(project_iid, service_iid)
        self.current_service = data if data else ServiceModel()
        self.s_project_iid = project_iid
        self.error_message = ""
        # Reset edit/delete dialog state when loading a new service
        self.show_service_edit_dialog = False
        self.show_service_delete_dialog = False
        self.se_name = ""
        self.se_description = ""
        self.se_protocol = "http"
        self.se_http_base_url = ""
        self.se_grpc_base_url = ""
        self.se_http_urls = []
        self.se_grpc_methods = []
        # Reset run history data (keep filter prefs) and fetch
        if self.current_service.iid:
            self.srv_runs = []
            self.srv_total_count = 0
            self.srv_current_page = 1
            self.srv_is_loading = True
            yield
            self._fetch_service_runs()

    # ---------- create service page ----------

    def on_mount_create_service(self):
        """Initialize create service form when component mounts."""
        self.s_project_iid = self._route_create_service_project_iid
        self.s_name = ""
        self.s_iid = ""
        self.s_description = ""
        self.s_protocol = "http"
        self.s_http_base_url = ""
        self.s_grpc_base_url = ""
        self.s_http_urls = []
        self.s_grpc_methods = []
        self.error_message = ""

        if self.s_project_iid:
            data = get_project(self.s_project_iid)
            self.current_project = data if data else ProjectModel()

    # ---------- create project form ----------

    def set_p_name(self, value: str):
        self.p_name = value
        self.p_iid = _iid_from_name(value)

    def set_p_iid(self, value: str):
        self.p_iid = value.lower()

    def set_p_description(self, value: str):
        self.p_description = value

    def submit_project(self):
        if not self.p_name.strip():
            self.error_message = "Name is required."
            return
        if not self.p_iid.strip():
            self.error_message = "IID is required."
            return
        self.is_submitting = True
        self.error_message = ""
        result = create_project(self.p_iid, self.p_name, self.p_description)
        self.is_submitting = False
        if result.ok:
            self.p_name = ""
            self.p_iid = ""
            self.p_description = ""
            return rx.redirect(f"/project/{result.data['iid']}")
        self.error_message = result.error

    # ---------- create service form ----------

    def set_s_name(self, value: str):
        self.s_name = value
        self.s_iid = _iid_from_name(value)

    def set_s_iid(self, value: str):
        self.s_iid = value.lower()

    def set_s_description(self, value: str):
        self.s_description = value

    def set_s_protocol(self, value: str):
        self.s_protocol = value

    def set_s_http_base_url(self, value: str):
        self.s_http_base_url = value

    def set_s_grpc_base_url(self, value: str):
        self.s_grpc_base_url = value

    # HTTP URLs
    def add_http_url(self):
        urls = deepcopy(self.s_http_urls)
        urls.append({"method": "GET", "path": "", "description": ""})
        self.s_http_urls = urls

    def remove_http_url(self, idx: int):
        urls = deepcopy(self.s_http_urls)
        if 0 <= idx < len(urls):
            urls.pop(idx)
        self.s_http_urls = urls

    def update_http_url(self, idx: int, field: str, value: str):
        urls = deepcopy(self.s_http_urls)
        if 0 <= idx < len(urls):
            urls[idx][field] = value
        self.s_http_urls = urls

    # gRPC methods
    def add_grpc_method(self):

        methods = deepcopy(self.s_grpc_methods)
        methods.append({"name": "", "description": "", "request_type": "", "response_type": ""})
        self.s_grpc_methods = methods

    def remove_grpc_method(self, idx: int):

        methods = deepcopy(self.s_grpc_methods)
        if 0 <= idx < len(methods):
            methods.pop(idx)
        self.s_grpc_methods = methods

    def update_grpc_method(self, idx: int, field: str, value: str):

        methods = deepcopy(self.s_grpc_methods)
        if 0 <= idx < len(methods):
            methods[idx][field] = value
        self.s_grpc_methods = methods

    def submit_service(self):
        if not self.s_name.strip():
            self.error_message = "Name is required."
            return
        if not self.s_iid.strip():
            self.error_message = "IID is required."
            return
        self.is_submitting = True
        self.error_message = ""
        result = create_service(
            self.s_project_iid,
            self.s_iid,
            self.s_name,
            self.s_description,
            self.s_protocol,
            self.s_http_base_url,
            self.s_grpc_base_url,
            self.s_http_urls,
            self.s_grpc_methods,
        )
        self.is_submitting = False
        if result.ok:
            return rx.redirect(f"/project/{self.s_project_iid}")
        self.error_message = result.error

    # ---------- project edit/delete dialog ----------

    def set_p_edit_name(self, value: str):
        self.p_edit_name = value

    def set_p_edit_description(self, value: str):
        self.p_edit_description = value

    def open_edit_dialog(self):
        """Open the edit project dialog."""
        self.p_edit_name = self.current_project.name
        self.p_edit_description = self.current_project.description
        self.p_edit_iid = self.current_project.iid
        self.editing_p_iid = False
        self.show_edit_dialog = True
        self.error_message = ""

    def close_edit_dialog(self):
        """Close the edit project dialog."""
        self.show_edit_dialog = False

    def submit_edit_project(self):
        """Submit project edit form."""
        if not self.p_edit_name.strip():
            self.error_message = "Name is required."
            return
        self.is_submitting = True
        self.error_message = ""
        result = update_project(self.current_project.iid, self.p_edit_name, self.p_edit_description, self.p_edit_iid)
        self.is_submitting = False
        if result.ok and result.data:
            self.current_project = ProjectModel.model_validate(result.data)
            self.show_edit_dialog = False
            self.error_message = ""
        else:
            self.error_message = result.error

    def start_edit_p_iid(self):
        """Start editing project IID."""
        self.p_edit_iid = self.current_project.iid
        self.editing_p_iid = True

    def close_edit_p_iid(self):
        """Close IID edit mode (keeping the value for save)."""
        self.editing_p_iid = False

    def cancel_edit_p_iid(self):
        """Cancel editing project IID."""
        self.editing_p_iid = False
        self.p_edit_iid = self.current_project.iid

    def set_p_edit_iid(self, value: str):
        """Update the IID being edited."""
        self.p_edit_iid = value

    def open_delete_dialog(self):
        """Open the delete project confirmation dialog."""
        self.show_delete_dialog = True

    def close_delete_dialog(self):
        """Close the delete project confirmation dialog."""
        self.show_delete_dialog = False

    def confirm_delete_project(self):
        """Confirm and delete the project."""
        self.is_submitting = True
        self.error_message = ""
        result = delete_project(self.current_project.iid)
        self.is_submitting = False
        if result.ok:
            self.show_edit_dialog = False
            self.show_delete_dialog = False
            yield rx.toast.success("Project deleted", duration=3000)
            yield rx.redirect("/projects")
        else:
            self.error_message = result.error

    # ---------- service edit/delete dialog ----------

    def set_se_name(self, value: str):
        self.se_name = value

    def set_se_description(self, value: str):
        self.se_description = value

    def set_se_protocol(self, value: str):
        self.se_protocol = value

    def set_se_http_base_url(self, value: str):
        self.se_http_base_url = value

    def set_se_grpc_base_url(self, value: str):
        self.se_grpc_base_url = value

    def open_service_edit_dialog(self):
        """Open the edit service dialog."""
        self.se_name = self.current_service.name
        self.se_description = self.current_service.description
        self.se_protocol = self.current_service.protocol
        self.se_http_base_url = self.current_service.http_base_url
        self.se_grpc_base_url = self.current_service.grpc_base_url
        self.se_edit_iid = self.current_service.iid
        self.editing_se_iid = False
        # Convert Pydantic models to dicts for editing
        self.se_http_urls = _to_dict_list(self.current_service.http_urls)
        self.se_grpc_methods = _to_dict_list(self.current_service.grpc_methods)
        self.show_service_edit_dialog = True
        self.error_message = ""

    def close_service_edit_dialog(self):
        """Close the edit service dialog."""
        self.show_service_edit_dialog = False

    def submit_service_edit(self):
        """Submit service edit form."""
        if not self.se_name.strip():
            self.error_message = "Name is required."
            return
        self.is_submitting = True
        self.error_message = ""
        result = update_service(
            self.s_project_iid,
            self.current_service.iid,
            self.se_name,
            self.se_description,
            self.se_protocol,
            self.se_http_base_url,
            self.se_grpc_base_url,
            self.se_http_urls,
            self.se_grpc_methods,
            self.se_edit_iid,
        )
        self.is_submitting = False
        if result.ok and result.data:
            self.current_service = ServiceModel.model_validate(result.data)
            self.show_service_edit_dialog = False
            self.error_message = ""
        else:
            self.error_message = result.error

    def start_edit_se_iid(self):
        """Start editing service IID."""
        self.se_edit_iid = self.current_service.iid
        self.editing_se_iid = True

    def close_edit_se_iid(self):
        """Close IID edit mode (keeping the value for save)."""
        self.editing_se_iid = False

    def cancel_edit_se_iid(self):
        """Cancel editing service IID."""
        self.editing_se_iid = False
        self.se_edit_iid = self.current_service.iid

    def set_se_edit_iid(self, value: str):
        """Update the service IID being edited."""
        self.se_edit_iid = value

    def open_service_delete_dialog(self):
        """Open the delete service confirmation dialog."""
        self.show_service_delete_dialog = True

    def close_service_delete_dialog(self):
        """Close the delete service confirmation dialog."""
        self.show_service_delete_dialog = False

    def confirm_delete_service(self):
        """Confirm and delete the service."""
        self.is_submitting = True
        self.error_message = ""
        result = delete_service(self.s_project_iid, self.current_service.iid)
        self.is_submitting = False
        if result.ok:
            self.show_service_delete_dialog = False
            yield rx.toast.success("Service deleted", duration=3000)
            yield rx.redirect(f"/project/{self.s_project_iid}")
        else:
            self.error_message = result.error

    # ---------- routes/methods edit dialog ----------

    def open_routes_edit_dialog(self):
        """Open the edit routes and methods dialog."""

        self.re_http_urls = deepcopy(_to_dict_list(self.current_service.http_urls))
        self.re_grpc_methods = deepcopy(_to_dict_list(self.current_service.grpc_methods))
        self.show_routes_edit_dialog = True
        self.error_message = ""

    def close_routes_edit_dialog(self):
        """Close the routes/methods edit dialog."""
        self.show_routes_edit_dialog = False

    def add_http_url_edit(self):
        """Add a new HTTP route to the edit form."""

        urls = deepcopy(self.re_http_urls)
        urls.append({"method": "GET", "path": "", "description": ""})
        self.re_http_urls = urls

    def remove_http_url_edit(self, index: int):
        """Remove an HTTP route from the edit form."""

        urls = deepcopy(self.re_http_urls)
        if len(urls) == 1:
            urls[0] = {"method": "GET", "path": "", "description": ""}
        else:
            urls.pop(index)
        self.re_http_urls = urls

    def update_http_url_edit(self, index: int, field: str, value: str):
        """Update a field in an HTTP route."""

        urls = deepcopy(self.re_http_urls)
        if 0 <= index < len(urls):
            urls[index][field] = value
        self.re_http_urls = urls

    def add_grpc_method_edit(self):
        """Add a new gRPC method to the edit form."""

        methods = deepcopy(self.re_grpc_methods)
        methods.append({"name": "", "description": "", "request_type": "", "response_type": ""})
        self.re_grpc_methods = methods

    def remove_grpc_method_edit(self, index: int):
        """Remove a gRPC method from the edit form."""

        methods = deepcopy(self.re_grpc_methods)
        if len(methods) == 1:
            methods[0] = {"name": "", "description": "", "request_type": "", "response_type": ""}
        else:
            methods.pop(index)
        self.re_grpc_methods = methods

    def update_grpc_method_edit(self, index: int, field: str, value: str):
        """Update a field in a gRPC method."""

        methods = deepcopy(self.re_grpc_methods)
        if 0 <= index < len(methods):
            methods[index][field] = value
        self.re_grpc_methods = methods

    def submit_routes_edit(self):
        """Submit the routes/methods edits."""
        self.is_submitting = True
        self.error_message = ""
        result = update_service(
            self.s_project_iid,
            self.current_service.iid,
            self.current_service.name,
            self.current_service.description,
            self.current_service.protocol,
            self.current_service.http_base_url,
            self.current_service.grpc_base_url,
            self.re_http_urls,
            self.re_grpc_methods,
        )
        self.is_submitting = False
        if result.ok and result.data:
            self.current_service = ServiceModel.model_validate(result.data)
            # Sync se_http_urls and se_grpc_methods so Edit Service dialog has the latest

            self.se_http_urls = deepcopy(_to_dict_list(self.current_service.http_urls))
            self.se_grpc_methods = deepcopy(_to_dict_list(self.current_service.grpc_methods))
            self.show_routes_edit_dialog = False
            self.error_message = ""
        else:
            self.error_message = result.error

    # ---------- service run history ----------

    def _fetch_service_runs(self) -> None:
        try:
            result = get_runs(
                page=self.srv_current_page,
                page_size=self.srv_page_size,
                search=self.srv_search_query if self.srv_search_query else "",
                status=self.srv_filter_status if self.srv_filter_status != "all" else "",
                project_iid=self.s_project_iid,
                service_iid=self.current_service.iid,
                run_type=self.srv_filter_run_type if self.srv_filter_run_type != "all" else "",
                kind=self.srv_filter_kind if self.srv_filter_kind != "all" else "",
                sort_by=self.srv_sort_by,
                sort_order=self.srv_sort_order,
            )
            if result.error:
                self.srv_runs = []
                self.srv_total_count = 0
            else:
                self.srv_runs = [r.model_dump() for r in result.runs]
                self.srv_total_count = result.total
        except Exception as e:
            logger.error(f"Failed to fetch service runs: {e}", exc_info=True)
            self.srv_runs = []
            self.srv_total_count = 0
        finally:
            self.srv_is_loading = False

    def srv_set_search_query(self, query: str):
        self.srv_search_query = query
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    def srv_set_filter_status(self, status: str):
        self.srv_filter_status = status
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    def srv_set_filter_run_type(self, run_type: str):
        self.srv_filter_run_type = run_type
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    def srv_set_filter_kind(self, kind: str):
        self.srv_filter_kind = kind
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    def srv_set_sort_by(self, field: str):
        self.srv_sort_by = field
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    def srv_set_sort_order(self, order: str):
        self.srv_sort_order = order
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    def srv_next_page(self):
        if self.srv_has_next:
            self.srv_current_page += 1
            self.srv_is_loading = True
            yield
            self._fetch_service_runs()

    def srv_prev_page(self):
        if self.srv_current_page > 1:
            self.srv_current_page -= 1
            self.srv_is_loading = True
            yield
            self._fetch_service_runs()

    def srv_reset_filters(self):
        self.srv_search_query = ""
        self.srv_filter_status = "all"
        self.srv_filter_run_type = "all"
        self.srv_filter_kind = "all"
        self.srv_sort_by = "created_at"
        self.srv_sort_order = "desc"
        self.srv_current_page = 1
        self.srv_is_loading = True
        yield
        self._fetch_service_runs()

    # ---------- computed ----------

    @rx.var
    def create_service_url(self) -> str:
        return f"/create-service/{self.current_project.iid}"

    @rx.var
    def project_detail_url(self) -> str:
        return f"/project/{self.current_project.iid}"

    @rx.var
    def service_back_url(self) -> str:
        return f"/project/{self.s_project_iid}"

    @rx.var
    def service_url_prefix(self) -> str:
        """URL prefix for service detail links: /service/PROJECT_IID/"""
        return f"/service/{self.current_project.iid}/"

    @rx.var
    def load_test_url(self) -> str:
        """Build load test URL with service base URL and tab prefill."""
        service = self.current_service
        project = self.current_project
        if service.iid == "":
            return "/create-test"

        params = []
        # Add project and service IDs
        if project.iid:
            params.append(f"project_iid={project.iid}")
        if service.iid:
            params.append(f"service_iid={service.iid}")

        # Add target URL and tab
        if service.protocol in ("http", "both") and service.http_base_url:
            params.append(f"target_url={service.http_base_url}")
            params.append("tab=http")
        elif service.protocol == "grpc" and service.grpc_base_url:
            params.append(f"target_url={service.grpc_base_url}")
            params.append("tab=grpc")

        return "/create-test?" + "&".join(params) if params else "/create-test"

    @rx.var
    def srv_total_pages(self) -> int:
        return max(1, (self.srv_total_count + self.srv_page_size - 1) // self.srv_page_size)

    @rx.var
    def srv_has_prev(self) -> bool:
        return self.srv_current_page > 1

    @rx.var
    def srv_has_next(self) -> bool:
        return self.srv_current_page < self.srv_total_pages

    @rx.var
    def service_detail_url_encoded(self) -> str:
        return quote(f"/service/{self.s_project_iid}/{self.current_service.iid}", safe="")

    @rx.var
    def service_has_http(self) -> bool:
        return len(self.current_service.http_urls) > 0

    @rx.var
    def service_has_grpc(self) -> bool:
        return len(self.current_service.grpc_methods) > 0

    @rx.var
    def service_has_nothing(self) -> bool:
        return len(self.current_service.http_urls) == 0 and len(self.current_service.grpc_methods) == 0

    @rx.var
    def project_service_count(self) -> int:
        if self.current_project.iid == "":
            return 0
        return len(self.current_services)

    @rx.var
    def show_http_section(self) -> bool:
        return self.s_protocol in ("http", "both")

    @rx.var
    def show_grpc_section(self) -> bool:
        return self.s_protocol in ("grpc", "both")

    @rx.var
    def re_show_http_section(self) -> bool:
        return self.current_service.protocol in ("http", "both")

    @rx.var
    def re_show_grpc_section(self) -> bool:
        return self.current_service.protocol in ("grpc", "both")

    # ---- pagination (projects list) ----

    @rx.var
    def paginated_projects(self) -> list[ProjectModel]:
        """Return current page of projects (server-side pagination)."""
        return self.projects

    @rx.var
    def projects_total_pages(self) -> int:
        """Calculate total pages for projects."""
        return max(
            1,
            (self.projects_total + self.projects_page_size - 1) // self.projects_page_size,
        )

    @rx.var
    def projects_has_next(self) -> bool:
        """Check if there's a next projects page."""
        return self.projects_page < self.projects_total_pages

    @rx.var
    def projects_has_prev(self) -> bool:
        """Check if there's a previous projects page."""
        return self.projects_page > 1

    def projects_next_page(self) -> None:
        """Go to next projects page."""
        if self.projects_has_next:
            self.projects_page += 1
            self.on_mount_list()

    def projects_prev_page(self) -> None:
        """Go to previous projects page."""
        if self.projects_page > 1:
            self.projects_page -= 1
            self.on_mount_list()

    # ---- pagination (services - client-side) ----

    @rx.var
    def paginated_services(self) -> list[ServiceModel]:
        """Return paginated services for current page."""
        start = (self.services_page - 1) * self.services_page_size
        end = start + self.services_page_size
        return self.current_services[start:end]

    @rx.var
    def services_total_pages(self) -> int:
        """Calculate total pages for services."""
        return max(
            1,
            (len(self.current_services) + self.services_page_size - 1) // self.services_page_size,
        )

    @rx.var
    def services_has_next(self) -> bool:
        """Check if there's a next services page."""
        return self.services_page < self.services_total_pages

    @rx.var
    def services_has_prev(self) -> bool:
        """Check if there's a previous services page."""
        return self.services_page > 1

    def services_next_page(self) -> None:
        """Go to next services page."""
        if self.services_has_next:
            self.services_page += 1

    def services_prev_page(self) -> None:
        """Go to previous services page."""
        if self.services_page > 1:
            self.services_page -= 1
