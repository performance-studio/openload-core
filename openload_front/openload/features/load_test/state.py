"""State for the load-test creation flow."""

from __future__ import annotations

import json
import logging
from copy import deepcopy

import reflex as rx
from pydantic import BaseModel, Field

from ...core.api import create_run_safe, ProjectAPIClient, ScheduledAPIClient, AnalyticsAPIClient
from ...core.services.project_service import get_projects
from ...shared.constants.filters import HTTPMethod, LoadProfile
from ...shared.utils import parse_query_params

logger = logging.getLogger(__name__)

LOAD_PROFILE_DEFAULTS = {
    "smoke": {
        "load_value": "10",
        "ramp_up_seconds": "10",
        "duration_seconds": "60",
    },
    "baseline": {
        "load_value": "50",
        "ramp_up_seconds": "60",
        "duration_seconds": "300",
    },
    "load": {
        "load_value": "100",
        "ramp_up_seconds": "120",
        "duration_seconds": "900",
    },
    "stress": {
        "load_value": "200",
        "ramp_up_seconds": "180",
        "duration_seconds": "1200",
    },
    "spike": {
        "load_value": "300",
        "ramp_up_seconds": "15",
        "duration_seconds": "180",
    },
    "soak": {
        "load_value": "50",
        "ramp_up_seconds": "300",
        "duration_seconds": "7200",
    },
}

LOAD_PROFILE_OPTIONS = [*LOAD_PROFILE_DEFAULTS.keys(), LoadProfile.CUSTOM]
HTTP_METHOD_OPTIONS = HTTPMethod.all()
PROTOCOL_OPTIONS = ["inherit", "http", "https"]
HTTP_VERSION_OPTIONS = ["inherit", "1.1", "2"]
BODY_CONTENT_TYPE_OPTIONS = ["none", "json", "text", "form-data", "urlencoded", "raw"]


class KeyValueItem(BaseModel):
    key: str = ""
    value: str = ""
    # Multi-value support for rotating/random parameter values
    values: list[str] = Field(default_factory=list)  # Multiple values for rotation
    strategy: str = "single"  # "single" | "round-robin" | "random"


class BodyPayloadConfig(BaseModel):
    content_type: str = "none"
    text_body: str = ""
    fields: list[KeyValueItem] = Field(default_factory=list)


class HTTPRouteConfig(BaseModel):
    method: str = "GET"
    path: str = "/"
    scheme: str = "inherit"
    http_version: str = "inherit"
    headers: list[KeyValueItem] = Field(default_factory=list)
    query_params: list[KeyValueItem] = Field(default_factory=list)
    path_params: list[KeyValueItem] = Field(default_factory=list)
    body_payload: BodyPayloadConfig = Field(default_factory=BodyPayloadConfig)
    weight: str = "100"
    expected_status_code: str = "200"
    p99_latency_ms: str = "199"


def default_kv_item() -> KeyValueItem:
    return KeyValueItem()


def default_route() -> HTTPRouteConfig:
    return HTTPRouteConfig()


class LoadTestState(rx.State):
    active_tab: str = "http"
    test_name: str = ""
    target_url: str = ""
    load_profile: str = "smoke"
    load_mode: str = "rps"  # "workers" or "rps" (default "rps")
    load_value: str = LOAD_PROFILE_DEFAULTS["smoke"]["load_value"]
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
    is_editing_scheduled_run: bool = False
    editing_sched_id: str = ""

    # Project & service selection
    projects_list: list[str] = []
    selected_project_iid: str = ""
    services_list: list[str] = []
    selected_service_iid: str = ""
    show_no_services_toast: bool = False

    # Import dialog state (for headers/query params)
    import_dialog_for_route: int = -1
    import_route_index: int = 0
    import_collection: str = "path_params"
    import_key: str = ""
    import_strategy: str = "round-robin"
    import_mode: str = "single"
    import_text: str = ""

    # Scheduled run settings
    run_type: str = "single"
    cron_expression: str = ""
    cron_valid: bool = True

    # Warmup settings
    enable_warmup: bool = False
    warmup_duration_seconds: str = "0"
    warmup_rps: str = ""  # Empty = auto (min 2 or 10% of load_value)

    def set_active_tab(self, value: str) -> None:
        self.active_tab = value

    def set_test_name(self, value: str) -> None:
        self.test_name = value

    def set_target_url(self, value: str) -> None:
        self.target_url = value

    def _mark_custom_profile(self) -> None:
        self.load_profile = "custom"

    def set_load_mode(self, value: str) -> None:
        self.load_mode = value

    def set_load_value(self, value: str) -> None:
        self.load_value = value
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

        self.load_value = defaults["load_value"]
        self.ramp_up_seconds = defaults["ramp_up_seconds"]
        self.duration_seconds = defaults["duration_seconds"]

    def set_enable_warmup(self, value: bool) -> None:
        """Enable or disable warmup phase."""
        self.enable_warmup = value

    def set_warmup_duration_seconds(self, value: str) -> None:
        """Set warmup duration in seconds."""
        self.warmup_duration_seconds = value

    def set_warmup_rps(self, value: str) -> None:
        """Set warmup RPS (empty = auto)."""
        self.warmup_rps = value

    def _load_projects(self) -> None:
        """Load projects for the select on mount."""
        try:
            projects = get_projects()
            self.projects_list = [p.get("iid", "") for p in projects]
        except Exception as e:
            logger.error(f"Failed to load projects for load test: {e}", exc_info=True)
            self.error_message = "Failed to load projects. Please refresh the page."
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

    def set_body_content_type(self, route_index: int, value: str) -> None:
        """Set body payload content type."""
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.content_type = value
        self.http_routes = routes

    def set_body_text(self, route_index: int, value: str) -> None:
        """Set body text for text-based payloads."""
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.text_body = value
        self.http_routes = routes

    def add_body_field(self, route_index: int) -> None:
        """Add a key-value field to body payload."""
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.fields.append(default_kv_item())
        self.http_routes = routes

    def remove_body_field(self, route_index: int, field_index: int) -> None:
        """Remove a key-value field from body payload."""
        routes = deepcopy(self.http_routes)
        if routes[route_index].body_payload.fields:
            routes[route_index].body_payload.fields.pop(field_index)
        self.http_routes = routes

    def update_body_field(
        self,
        route_index: int,
        field_index: int,
        field_name: str,
        value: str,
    ) -> None:
        """Update a key-value field in body payload."""
        routes = deepcopy(self.http_routes)
        setattr(
            routes[route_index].body_payload.fields[field_index],
            field_name,
            value,
        )
        self.http_routes = routes

    def open_import_dialog(self, route_index: int, collection: str) -> None:
        """Open import dialog for a route."""
        self.import_dialog_for_route = route_index
        self.import_route_index = route_index
        self.import_collection = collection
        self.import_key = ""
        self.import_strategy = "round-robin"
        self.import_mode = "single"
        self.import_text = ""

    def close_import_dialog(self) -> None:
        """Close import dialog."""
        self.import_dialog_for_route = -1
        self.import_text = ""

    def set_import_key(self, value: str) -> None:
        """Set import key."""
        self.import_key = value

    def set_import_strategy(self, value: str) -> None:
        """Set import strategy."""
        self.import_strategy = value

    def set_import_text(self, value: str) -> None:
        """Set import text."""
        self.import_text = value

    def set_import_collection(self, collection: str) -> None:
        """Set import target collection (path_params, query_params, or headers)."""
        self.import_collection = collection

    def set_import_mode(self, mode: str) -> None:
        self.import_mode = mode

    def set_run_type(self, value: str) -> None:
        """Set run type (single or scheduled)."""
        self.run_type = value

    def set_cron_expression(self, value: str) -> None:
        """Set cron expression."""
        self.cron_expression = value
        # Basic cron validation: should have 5 fields separated by spaces
        fields = value.strip().split()
        self.cron_valid = len(fields) == 5 or value == ""

    def submit_import_items(self) -> None:
        """Import items from text and add to route."""
        if not self.import_text.strip():
            return

        # Guard: ensure collection is set and route index is valid
        if not self.import_collection or self.import_route_index < 0 or self.import_route_index >= len(self.http_routes):
            return

        routes = deepcopy(self.http_routes)

        # Handle body_fields specially (nested under body_payload)
        if self.import_collection == "body_fields":
            items = routes[self.import_route_index].body_payload.fields
        else:
            items = getattr(routes[self.import_route_index], self.import_collection, [])

        if self.import_mode == "multi":
            # Multi mode: each line is key=value, adds one item per line
            for line in self.import_text.splitlines():
                line = line.strip()
                if not line or "=" not in line:
                    continue
                key, _, val = line.partition("=")
                key = key.strip()
                val = val.strip()
                if not key:
                    continue
                new_item = KeyValueItem(
                    key=key,
                    value=val,
                    values=[val],
                    strategy="single",
                )
                existing_idx = next(
                    (i for i, item in enumerate(items) if item.key == key), None
                )
                if existing_idx is not None:
                    items[existing_idx] = new_item
                else:
                    items.append(new_item)
        else:
            # Single mode: one key, multiple values for rotation
            if not self.import_key.strip():
                return
            lines = [l.strip() for l in self.import_text.splitlines() if l.strip()]
            if not lines:
                return
            new_item = KeyValueItem(
                key=self.import_key,
                value=lines[0],
                values=lines,
                strategy=self.import_strategy,
            )
            existing_idx = next(
                (i for i, item in enumerate(items) if item.key == self.import_key), None
            )
            if existing_idx is not None:
                items[existing_idx] = new_item
            else:
                items.append(new_item)

        self.http_routes = routes
        self.close_import_dialog()

    def reset_http_form(self) -> None:
        self.test_name = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.http_routes = [default_route()]
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    def submit_http_test(self) -> None:
        """Submit HTTP test (single or scheduled)."""
        self.is_submitting = True
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

        # Validate cron expression if scheduled
        if self.run_type == "scheduled":
            if not self.cron_expression.strip():
                self.submission_error = True
                self.submission_message = "Cron expression is required for scheduled runs."
                self.is_submitting = False
                return
            if not self.cron_valid:
                self.submission_error = True
                self.submission_message = "Cron expression is invalid. Use 5 space-separated fields."
                self.is_submitting = False
                return

        # Create payload with run type
        payload = deepcopy(self.http_payload)
        payload["run_type"] = self.run_type
        if self.run_type == "scheduled":
            payload["cron_expression"] = self.cron_expression

        # Choose endpoint based on run type
        if self.run_type == "scheduled":
            response = self._create_scheduled_run(payload)
            scheduled_run_id = response.get("data", {}).get("scheduled_run_id")
            if response.get("ok") and scheduled_run_id:
                self.submission_message = f"Scheduled run created: {scheduled_run_id}"
            else:
                error = response.get("error", "Unknown error")
                if "already exists" in error:
                    self.submission_message = "A scheduled run already exists for this service with this cron expression."
                else:
                    self.submission_message = f"Scheduled run creation failed: {error}"
        else:
            response = create_run_safe(payload)
            run_id = response.get("data", {}).get("run_id")
            if response.get("ok") and run_id:
                self.submission_message = f"Run request created for {run_id}."
            else:
                error = response.get("error", "Unknown error")
                self.submission_message = f"Run request failed: {error}"

        self.is_submitting = False
        self.submission_error = not response.get("ok")
        self.last_response = json.dumps(
            response.get("data", {}),
            indent=2,
            ensure_ascii=True,
        )

    def _create_scheduled_run(self, payload: dict) -> dict:
        """Create a scheduled run via API."""
        try:
            return ScheduledAPIClient.create_scheduled_run(payload)
        except Exception as e:
            return {"ok": False, "error": str(e)}

    def submit_scheduled_run_edit(self) -> None:
        """Submit edits to an existing scheduled run. Called from edit page."""
        if not self.editing_sched_id:
            self.submission_error = True
            self.submission_message = "No scheduled run ID — cannot save."
            return

        payload = {
            "name": self.test_name or "Untitled load test",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_mode": self.load_mode,
            "load_shape": {
                "load_value": int(self.load_value or "0"),
                "ramp_up_seconds": int(self.ramp_up_seconds or "0"),
                "duration_seconds": int(self.duration_seconds or "0"),
            },
            "cron_expression": self.cron_expression,
            "routes": self.get_serialized_routes(),
            "project_iid": self.selected_project_iid or "",
            "service_iid": self.selected_service_iid or "",
        }

        try:
            response = ScheduledAPIClient.update_scheduled_run(self.editing_sched_id, payload)
            if response.get("ok"):
                sched_id = self.editing_sched_id
                self.is_editing_scheduled_run = False
                self.editing_sched_id = ""
                yield rx.redirect(f"/scheduled-runs/scheduled-run?sched_id={sched_id}")
            else:
                self.submission_error = True
                self.submission_message = response.get("error", "Failed to save changes")
        except Exception as e:
            self.submission_error = True
            self.submission_message = f"Error saving changes: {str(e)}"

    def on_mount_prefill(self) -> None:
        """Prefill form from URL query parameters when page mounts."""
        try:
            url_str = str(self.router.url)
            params = parse_query_params(url_str)

            # Check for repeat_run_id first (takes precedence)
            repeat_run_id = params.get("repeat_run_id")
            if repeat_run_id:
                self._load_repeat_run(repeat_run_id)
                return

            # Extract single-value parameters
            target_url = params.get("target_url")
            tab = params.get("tab")
            project_iid = params.get("project_iid")
            service_iid = params.get("service_iid")

            if target_url:
                self.target_url = target_url
            if tab and tab in ("http", "grpc"):
                self.active_tab = tab
            if project_iid:
                self.on_select_project(project_iid)
            if service_iid:
                self.selected_service_iid = service_iid
        except Exception:
            # If anything fails, just skip prefilling
            pass

    def _load_repeat_run(self, run_id: str) -> None:
        """Load a previous run and populate form fields."""
        try:
            run_data = AnalyticsAPIClient.get_run(run_id)
            if not run_data:
                return

            # Handle both dict and Run object
            config_json = None
            project_iid = None
            service_iid = None

            if isinstance(run_data, dict):
                config_json = run_data.get("config_json")
                project_iid = run_data.get("project_iid")
                service_iid = run_data.get("service_iid")
            else:
                config_json = getattr(run_data, "config_json", None)
                project_iid = getattr(run_data, "project_iid", None)
                service_iid = getattr(run_data, "service_iid", None)

            if not config_json:
                return

            # Parse config_json
            config = json.loads(config_json)

            # Populate basic fields
            self.target_url = config.get("target_url", "")
            self.active_tab = config.get("kind", "http")
            self.load_profile = config.get("load_profile", "smoke")
            self.load_mode = config.get("load_mode", "workers")

            # Populate load shape
            load_shape = config.get("load_shape", {})
            self.load_value = str(load_shape.get("load_value", "10"))
            self.ramp_up_seconds = str(load_shape.get("ramp_up_seconds", "10"))
            self.duration_seconds = str(load_shape.get("duration_seconds", "60"))

            # Populate warmup settings if present
            warmup_duration = load_shape.get("warmup_duration_seconds", 0)
            if warmup_duration > 0:
                self.enable_warmup = True
                self.warmup_duration_seconds = str(warmup_duration)
                warmup_rps = load_shape.get("warmup_rps", 0)
                if warmup_rps > 0:
                    self.warmup_rps = str(warmup_rps)

            # Populate project and service if linked
            if project_iid:
                self.on_select_project(project_iid)
            if service_iid:
                self.selected_service_iid = service_iid

            # Populate routes based on protocol
            if self.active_tab == "http":
                routes = config.get("routes", [])
                if routes:
                    http_routes = []
                    for route_config in routes:
                        route = HTTPRouteConfig(
                            method=route_config.get("method", "GET"),
                            path=route_config.get("path", "/"),
                            scheme=route_config.get("scheme", "inherit"),
                            http_version=route_config.get("http_version", "inherit"),
                            weight=str(route_config.get("weight", "100")),
                            expected_status_code=str(route_config.get("success_criteria", {}).get("expected_status_code", "200")),
                            p99_latency_ms=str(route_config.get("success_criteria", {}).get("p99_latency_ms", "199")),
                        )
                        # Populate headers
                        headers = route_config.get("headers", {})
                        if headers:
                            for key, value in headers.items():
                                route.headers.append(KeyValueItem(key=key, value=value))

                        # Populate query params
                        query_params = route_config.get("query_params", {})
                        if query_params:
                            for key, value in query_params.items():
                                route.query_params.append(KeyValueItem(key=key, value=value))

                        # Populate path params
                        path_params = route_config.get("path_params", {})
                        if path_params:
                            for key, value in path_params.items():
                                route.path_params.append(KeyValueItem(key=key, value=value))

                        # Populate body payload
                        body = route_config.get("body_payload", {})
                        if body:
                            route.body_payload.content_type = body.get("content_type", "none")
                            route.body_payload.text_body = body.get("text_body", "")
                            body_fields = body.get("fields", {})
                            if body_fields:
                                for key, value in body_fields.items():
                                    route.body_payload.fields.append(KeyValueItem(key=key, value=value))

                        http_routes.append(route)

                    self.http_routes = http_routes
        except Exception:
            # If loading fails, just skip
            pass

    def prefill_from_scheduled_run(self, run_data: dict) -> None:
        """Populate form fields from a scheduled run."""
        try:
            # Mark that we're in edit mode
            self.is_editing_scheduled_run = True
            self.editing_sched_id = run_data.get("scheduled_run_id", "")

            # Populate projects dropdown (required for project/service selects to render)
            self._load_projects()

            # Extract basic fields
            self.test_name = run_data.get("name", "")
            self.target_url = run_data.get("target_url", "")
            self.active_tab = run_data.get("kind", "http")
            self.load_profile = run_data.get("load_profile", "smoke")
            self.load_mode = run_data.get("load_mode", "workers")

            # Populate load shape values (convert to string for input fields)
            self.load_value = str(run_data.get("load_value", "10"))
            self.ramp_up_seconds = str(run_data.get("ramp_up_seconds", "10"))
            self.duration_seconds = str(run_data.get("duration_seconds", "60"))

            # Set run type and cron
            self.run_type = "scheduled"
            self.cron_expression = run_data.get("cron_expression", "")

            # Populate routes
            routes = run_data.get("routes", [])
            if routes and self.active_tab == "http":
                http_routes = []
                for route_config in routes:
                    route = HTTPRouteConfig(
                        method=route_config.get("method", "GET"),
                        path=route_config.get("path", "/"),
                        scheme=route_config.get("scheme", "inherit"),
                        http_version=route_config.get("http_version", "inherit"),
                        weight=str(route_config.get("weight", "100")),
                        expected_status_code=str(route_config.get("success_criteria", {}).get("expected_status_code", "200")),
                        p99_latency_ms=str(route_config.get("success_criteria", {}).get("p99_latency_ms", "199")),
                    )
                    # Populate headers
                    headers = route_config.get("headers", {})
                    if headers:
                        for key, value in headers.items():
                            route.headers.append(KeyValueItem(key=key, value=value))

                    # Populate query params
                    query_params = route_config.get("query_params", {})
                    if query_params:
                        for key, value in query_params.items():
                            route.query_params.append(KeyValueItem(key=key, value=value))

                    # Populate path params
                    path_params = route_config.get("path_params", {})
                    if path_params:
                        for key, value in path_params.items():
                            route.path_params.append(KeyValueItem(key=key, value=value))

                    # Populate body payload
                    body = route_config.get("body_payload", {})
                    if body:
                        route.body_payload.content_type = body.get("content_type", "none")
                        route.body_payload.text_body = body.get("text_body", "")
                        body_fields = body.get("fields", {})
                        if body_fields:
                            for key, value in body_fields.items():
                                route.body_payload.fields.append(KeyValueItem(key=key, value=value))

                    http_routes.append(route)

                self.http_routes = http_routes

            # Populate project and service
            project_iid = run_data.get("project_iid", "")
            service_iid = run_data.get("service_iid", "")
            if project_iid:
                self.on_select_project(project_iid)
            if service_iid:
                self.selected_service_iid = service_iid
        except Exception:
            # If loading fails, just skip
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

            # Multi-value items: send structured format; Go backend auto-detects types
            if item.values and len(item.values) > 1:
                payload[key] = {
                    "values": item.values,
                    "strategy": item.strategy,
                }
            else:
                # Single value — Go auto-detects type from string
                payload[key] = item.values[0] if item.values else item.value

        return payload

    def _build_body_payload_for_request(self, body_config: BodyPayloadConfig) -> dict:
        """Build body payload dict for API request based on content type."""
        if body_config.content_type == "none":
            return {}

        if body_config.content_type in ("json", "text", "raw"):
            # Text-based payloads
            return {
                "content_type": body_config.content_type,
                "text_body": body_config.text_body,
            }

        if body_config.content_type in ("form-data", "urlencoded"):
            # Key-value fields
            return {
                "content_type": body_config.content_type,
                "fields": self._items_to_dict(body_config.fields),
            }

        # Default: return empty
        return {}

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
                    "path_params": self._items_to_dict(route.path_params),
                    "body_payload": self._build_body_payload_for_request(route.body_payload),
                    "weight": int(route.weight or "0"),
                    "success_criteria": {
                        "expected_status_code": int(
                            route.expected_status_code or "0"
                        ),
                        "p99_latency_ms": int(route.p99_latency_ms or "0"),
                    },
                }
            )

        load_shape = {
            "load_value": int(self.load_value or "0") if self.load_value else None,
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
        }

        # Add warmup settings if enabled
        if self.enable_warmup:
            load_shape["warmup_duration_seconds"] = (
                int(self.warmup_duration_seconds or "0")
                if self.warmup_duration_seconds
                else 0
            )
            if self.warmup_rps:
                load_shape["warmup_rps"] = int(self.warmup_rps or "0")

        return {
            "name": self.test_name or "Untitled load test",
            "kind": "http",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_mode": self.load_mode,
            "load_shape": load_shape,
            "routes": routes,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
        }

    @rx.var
    def http_payload_preview(self) -> str:
        return json.dumps(self.http_payload, indent=2, ensure_ascii=True)

    def get_serialized_routes(self) -> list[dict]:
        """Serialize http_routes to dict format for API submission."""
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
                    "path_params": self._items_to_dict(route.path_params),
                    "body_payload": self._build_body_payload_for_request(route.body_payload),
                    "weight": int(route.weight or "0"),
                    "success_criteria": {
                        "expected_status_code": int(
                            route.expected_status_code or "0"
                        ),
                        "p99_latency_ms": int(route.p99_latency_ms or "0"),
                    },
                }
            )
        return routes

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
            if not route.p99_latency_ms.strip():
                return False

        return True
