"""State for the load-test creation flow."""

from __future__ import annotations

import json
from copy import deepcopy

import reflex as rx
from pydantic import BaseModel, Field

from ...core.api import create_run_safe

LOAD_PROFILE_DEFAULTS = {
    "smoke": {
        "workers": "1",
        "ramp_up_seconds": "10",
        "duration_seconds": "60",
    },
    "baseline": {
        "workers": "10",
        "ramp_up_seconds": "60",
        "duration_seconds": "300",
    },
    "load": {
        "workers": "25",
        "ramp_up_seconds": "120",
        "duration_seconds": "900",
    },
    "stress": {
        "workers": "50",
        "ramp_up_seconds": "180",
        "duration_seconds": "1200",
    },
    "spike": {
        "workers": "100",
        "ramp_up_seconds": "15",
        "duration_seconds": "180",
    },
    "soak": {
        "workers": "20",
        "ramp_up_seconds": "300",
        "duration_seconds": "7200",
    },
}

LOAD_PROFILE_OPTIONS = [*LOAD_PROFILE_DEFAULTS.keys(), "custom"]
HTTP_METHOD_OPTIONS = ["GET", "POST", "PUT", "PATCH", "DELETE"]
PROTOCOL_OPTIONS = ["inherit", "http", "https"]
HTTP_VERSION_OPTIONS = ["inherit", "1.1", "2"]


class KeyValueItem(BaseModel):
    key: str = ""
    value: str = ""


class HTTPRouteConfig(BaseModel):
    method: str = "GET"
    path: str = "/"
    scheme: str = "inherit"
    http_version: str = "inherit"
    headers: list[KeyValueItem] = Field(default_factory=list)
    query_params: list[KeyValueItem] = Field(default_factory=list)
    body_payload_fields: list[KeyValueItem] = Field(default_factory=list)
    weight: str = "100"
    expected_status_code: str = "200"
    p95_latency_ms: str = "199"


def default_kv_item() -> KeyValueItem:
    return KeyValueItem()


def default_route() -> HTTPRouteConfig:
    return HTTPRouteConfig(
        headers=[],
        query_params=[],
        body_payload_fields=[],
    )


class LoadTestState(rx.State):
    active_tab: str = "http"
    test_name: str = ""
    target_url: str = ""
    load_profile: str = "smoke"
    workers: str = LOAD_PROFILE_DEFAULTS["smoke"]["workers"]
    ramp_up_seconds: str = LOAD_PROFILE_DEFAULTS["smoke"]["ramp_up_seconds"]
    duration_seconds: str = LOAD_PROFILE_DEFAULTS["smoke"]["duration_seconds"]
    http_routes: list[HTTPRouteConfig] = [default_route()]
    grpc_service: str = ""
    grpc_method: str = ""
    grpc_notes: str = ""
    is_submitting: bool = False
    submission_error: bool = False
    submission_message: str = ""
    last_response: str = ""

    # Project & service selection
    projects_list: list[str] = []
    selected_project_iid: str = ""
    services_list: list[str] = []
    selected_service_iid: str = ""
    show_no_services_toast: bool = False

    def set_active_tab(self, value: str) -> None:
        self.active_tab = value

    def set_test_name(self, value: str) -> None:
        self.test_name = value

    def set_target_url(self, value: str) -> None:
        self.target_url = value

    def _mark_custom_profile(self) -> None:
        self.load_profile = "custom"

    def set_workers(self, value: str) -> None:
        self.workers = value
        self._mark_custom_profile()

    def set_ramp_up_seconds(self, value: str) -> None:
        self.ramp_up_seconds = value
        self._mark_custom_profile()

    def set_duration_seconds(self, value: str) -> None:
        self.duration_seconds = value
        self._mark_custom_profile()

    def set_grpc_service(self, value: str) -> None:
        self.grpc_service = value

    def set_grpc_method(self, value: str) -> None:
        self.grpc_method = value

    def set_grpc_notes(self, value: str) -> None:
        self.grpc_notes = value

    def set_load_profile(self, value: str) -> None:
        self.load_profile = value
        defaults = LOAD_PROFILE_DEFAULTS.get(value)
        if defaults is None:
            return

        self.workers = defaults["workers"]
        self.ramp_up_seconds = defaults["ramp_up_seconds"]
        self.duration_seconds = defaults["duration_seconds"]

    def _load_projects(self) -> None:
        """Load projects for the select on mount."""
        from ...core.api import ProjectAPIClient
        try:
            projects = ProjectAPIClient.list_projects()
            self.projects_list = [p.get("iid", "") for p in projects]
        except Exception:
            self.projects_list = []

    def on_mount_combined(self) -> None:
        """Combined on_mount to call both prefill and load projects."""
        self.on_mount_prefill()
        self._load_projects()

    def on_select_project(self, iid: str) -> None:
        """Load services when a project is selected."""
        self.selected_project_iid = iid
        self.selected_service_iid = ""
        self.services_list = []

        if iid:
            from ...core.api import ProjectAPIClient
            try:
                project = ProjectAPIClient.get_project(iid)
                services = project.get("services", [])
                self.services_list = [s.get("iid", "") for s in services]
                # Show toast if no services
                if not self.services_list:
                    self.show_no_services_toast = True
            except Exception:
                self.services_list = []

    def on_select_service(self, iid: str) -> None:
        """Update selected service."""
        self.selected_service_iid = iid

    def add_http_route(self) -> None:
        routes = deepcopy(self.http_routes)
        routes.append(default_route())
        self.http_routes = routes

    def remove_http_route(self, index: int) -> None:
        routes = deepcopy(self.http_routes)
        if len(routes) == 1:
            routes[0] = default_route()
        else:
            routes.pop(index)

        self.http_routes = routes

    def update_http_route(self, index: int, field: str, value: str) -> None:
        routes = deepcopy(self.http_routes)
        setattr(routes[index], field, value)
        self.http_routes = routes

    def add_http_route_item(self, route_index: int, collection: str) -> None:
        routes = deepcopy(self.http_routes)
        getattr(routes[route_index], collection).append(default_kv_item())
        self.http_routes = routes

    def remove_http_route_item(
        self,
        route_index: int,
        collection: str,
        item_index: int,
    ) -> None:
        routes = deepcopy(self.http_routes)
        getattr(routes[route_index], collection).pop(item_index)
        self.http_routes = routes

    def update_http_route_item(
        self,
        route_index: int,
        collection: str,
        item_index: int,
        field: str,
        value: str,
    ) -> None:
        routes = deepcopy(self.http_routes)
        setattr(
            getattr(routes[route_index], collection)[item_index],
            field,
            value,
        )
        self.http_routes = routes

    def reset_http_form(self) -> None:
        self.test_name = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.http_routes = [default_route()]
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    def submit_http_test(self) -> None:
        self.is_submitting = True
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

        response = create_run_safe(self.http_payload)
        self.is_submitting = False

        if response.get("ok"):
            data = response.get("data", {})
            run_id = data.get("run_id")
            if run_id:
                self.submission_message = f"Run request created for {run_id}."
            else:
                self.submission_message = "Run request submitted successfully."
            self.last_response = json.dumps(data, indent=2, ensure_ascii=True)
            return

        self.submission_error = True
        status_code = response.get("status_code")
        if status_code in {404, 405}:
            self.submission_message = (
                "The frontend payload is ready, but POST /api/v1/runs "
                "is not implemented on the backend yet."
            )
        else:
            error = response.get("error", "Unknown error")
            self.submission_message = f"Run request failed: {error}"

        self.last_response = json.dumps(
            self.http_payload,
            indent=2,
            ensure_ascii=True,
        )

    def on_mount_prefill(self) -> None:
        """Prefill form from URL query parameters when page mounts."""
        try:
            from urllib.parse import urlparse, parse_qs
            url_str = str(self.router.url)
            parsed = urlparse(url_str)
            params = parse_qs(parsed.query)

            # Extract single-value parameters
            target_url = params.get("target_url", [None])[0]
            tab = params.get("tab", [None])[0]

            if target_url:
                self.target_url = target_url
            if tab and tab in ("http", "grpc"):
                self.active_tab = tab
        except Exception:
            # If anything fails, just skip prefilling
            pass

    def _parse_value(
        self,
        raw_value: str,
    ) -> dict | list | str | int | float | bool | None:
        if not raw_value.strip():
            return None

        try:
            return json.loads(raw_value)
        except json.JSONDecodeError:
            return raw_value

    def _items_to_dict(self, items: list[KeyValueItem]) -> dict:
        payload = {}
        for item in items:
            key = item.key.strip()
            if not key:
                continue

            parsed_value = self._parse_value(item.value)
            payload[key] = "" if parsed_value is None else parsed_value

        return payload

    @rx.var
    def load_profile_options(self) -> list[str]:
        return LOAD_PROFILE_OPTIONS

    @rx.var
    def http_method_options(self) -> list[str]:
        return HTTP_METHOD_OPTIONS

    @rx.var
    def protocol_options(self) -> list[str]:
        return PROTOCOL_OPTIONS

    @rx.var
    def http_version_options(self) -> list[str]:
        return HTTP_VERSION_OPTIONS

    @rx.var
    def http_payload(self) -> dict:
        routes = []
        for route in self.http_routes:
            routes.append(
                {
                    "method": route.method,
                    "path": route.path,
                    "scheme": (
                        None
                        if route.scheme == "inherit"
                        else route.scheme
                    ),
                    "http_version": (
                        None
                        if route.http_version == "inherit"
                        else route.http_version
                    ),
                    "headers": self._items_to_dict(route.headers),
                    "query_params": self._items_to_dict(route.query_params),
                    "body_payload": self._items_to_dict(
                        route.body_payload_fields
                    ),
                    "weight": int(route.weight or "0"),
                    "success_criteria": {
                        "expected_status_code": int(
                            route.expected_status_code or "0"
                        ),
                        "p95_latency_ms": int(route.p95_latency_ms or "0"),
                    },
                }
            )

        return {
            "name": self.test_name or "Untitled load test",
            "kind": "http",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_shape": {
                "workers": int(self.workers or "0") if self.workers else None,
                "ramp_up_seconds": (
                    int(self.ramp_up_seconds or "0")
                    if self.ramp_up_seconds
                    else None
                ),
                "duration_seconds": (
                    int(self.duration_seconds or "0")
                    if self.duration_seconds
                    else None
                ),
            },
            "routes": routes,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
        }

    @rx.var
    def http_payload_preview(self) -> str:
        return json.dumps(self.http_payload, indent=2, ensure_ascii=True)

    @rx.var
    def route_count_label(self) -> str:
        count = len(self.http_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def can_submit_http(self) -> bool:
        # Project and service must be selected
        if not self.selected_project_iid or not self.selected_service_iid:
            return False

        if not self.target_url.strip():
            return False

        for route in self.http_routes:
            if not route.path.strip():
                return False
            if not route.expected_status_code.strip():
                return False
            if not route.p95_latency_ms.strip():
                return False

        return True
