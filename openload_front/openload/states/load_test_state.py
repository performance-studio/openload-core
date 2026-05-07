"""Load test state - manages all load test creation flow state."""

import json
import logging
import uuid

from copy import deepcopy

import reflex as rx

from ..core.api.client import (
    AnalyticsAPIClient,
    PrepareDataAPIClient,
    ProjectAPIClient,
    ScheduledAPIClient,
    create_run_safe,
)
from ..core.services.project_service import get_projects
from ..shared.constants.filters import Protocol
from ..shared.models.load_test_config import (
    HTTP_METHOD_OPTIONS,
    HTTP_VERSION_OPTIONS,
    LOAD_PROFILE_DEFAULTS,
    LOAD_PROFILE_OPTIONS,
    PROTOCOL_OPTIONS,
    BodyParamConfig,
    BodyPayloadConfig,
    ExtractorConfig,
    GRPCRouteConfig,
    HTTPRouteConfig,
    InjectionConfig,
    KeyValueItem,
    ScenarioConfig,
    ValidatorConfig,
    WebSocketRouteConfig,
    default_grpc_route,
    default_kv_item,
    default_route,
    default_ws_route,
)
from ..shared.utils.url import parse_query_params
from ..shared.utils.validation import parse_positive_int

logger = logging.getLogger(__name__)


class LoadTestState(rx.State):
    active_tab: str = "http"
    test_name: str = ""
    target_url: str = ""
    load_profile: str = "smoke"
    load_mode: str = "rps"
    load_value: str = LOAD_PROFILE_DEFAULTS["smoke"]["load_value"]
    ramp_up_seconds: str = LOAD_PROFILE_DEFAULTS["smoke"]["ramp_up_seconds"]
    duration_seconds: str = LOAD_PROFILE_DEFAULTS["smoke"]["duration_seconds"]
    ws_failure_percentage: str = "5"
    http_routes: list[HTTPRouteConfig] = [default_route()]
    ws_routes: list[WebSocketRouteConfig] = [default_ws_route()]
    grpc_routes: list[GRPCRouteConfig] = [default_grpc_route()]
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

    # Dataset selection
    selected_dataset_id: str = ""
    selected_dataset_name: str = ""
    selected_dataset_columns: list[str] = []
    datasets_list: list[dict] = []

    # Import dialog state
    import_dialog_for_route: int = -1
    import_route_index: int = 0
    import_collection: str = "path_params"
    import_key: str = ""
    import_strategy: str = "round-robin"
    import_mode: str = "single"
    import_text: str = ""
    import_scenario_id: str = "main"  # which scenario the open dialog targets

    # Scheduled run settings
    run_type: str = "single"
    cron_expression: str = ""
    cron_valid: bool = True

    # Warmup settings
    enable_warmup: bool = False
    warmup_duration_seconds: str = "0"
    warmup_rps: str = ""
    warmup_workers: str = ""

    # --- Scenario management ---
    # "Main" scenario uses the flat fields above; pre/post are stored here.
    scenarios: list[ScenarioConfig] = []
    active_scenario_id: str = "main"
    editing_scenario_id: str = ""
    editing_scenario_label: str = ""

    # Paste payload dialog
    paste_dialog_open: bool = False
    paste_payload_text: str = ""
    paste_payload_error: str = ""

    # ── Basic setters ──────────────────────────────────────────────────────────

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

    def set_ws_failure_percentage(self, value: str) -> None:
        self.ws_failure_percentage = value

    def set_load_value(self, value: str) -> None:
        self.load_value = value
        self._mark_custom_profile()

    def set_ramp_up_seconds(self, value: str) -> None:
        self.ramp_up_seconds = value
        self._mark_custom_profile()

    def set_duration_seconds(self, value: str) -> None:
        self.duration_seconds = value
        self._mark_custom_profile()

    def set_paste_payload_text(self, value: str) -> None:
        self.paste_payload_text = value

    def set_paste_dialog_open(self, value: bool) -> None:
        self.paste_dialog_open = value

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
        self.enable_warmup = value

    def set_warmup_duration_seconds(self, value: str) -> None:
        self.warmup_duration_seconds = value

    def set_warmup_rps(self, value: str) -> None:
        self.warmup_rps = value

    def set_warmup_workers(self, value: str) -> None:
        self.warmup_workers = value

    # ── Project / service ─────────────────────────────────────────────────────

    def _load_projects(self) -> None:
        try:
            projects = get_projects()
            self.projects_list = [p.get("iid", "") for p in projects]
        except Exception as e:
            logger.error(f"Failed to load projects for load test: {e}", exc_info=True)
            self.projects_list = []

    def on_mount_combined(self):
        self._load_projects()
        self.load_datasets()
        warnings = self.on_mount_prefill()  # must run after datasets are loaded so dataset_id can be restored
        for w in warnings:
            yield rx.toast.warning(w, duration=6000)

    def on_select_project(self, iid: str) -> None:
        self.selected_project_iid = iid
        self.selected_service_iid = ""
        self.services_list = []
        if iid:
            try:
                project = ProjectAPIClient.get_project(iid)
                services = project.get("services", [])
                self.services_list = [s.get("iid", "") for s in services]
                if not self.services_list:
                    self.show_no_services_toast = True
            except Exception:
                self.services_list = []

    def on_select_service(self, iid: str) -> None:
        self.selected_service_iid = iid

    def load_datasets(self) -> None:
        try:
            data = PrepareDataAPIClient().list_datasets(status="completed")
            if isinstance(data, list):
                self.datasets_list = [
                    {"id": d.get("dataset_id", ""), "name": d.get("name", ""), "columns": d.get("columns", [])}
                    for d in data
                ]
        except Exception as e:
            logger.error(f"Failed to load datasets: {e}")
            self.datasets_list = []

    def on_select_dataset(self, dataset_id: str) -> None:
        """Select a dataset by its ID (rx.select.root passes item value)."""
        if not dataset_id:
            self.selected_dataset_id = ""
            self.selected_dataset_name = ""
            self.selected_dataset_columns = []
            return
        for d in self.datasets_list:
            if d["id"] == dataset_id:
                self.selected_dataset_id = d["id"]
                self.selected_dataset_name = d["name"]
                self.selected_dataset_columns = d.get("columns", [])
                return

    # ── Main-scenario route CRUD (unchanged, used by active-scenario dispatch) ─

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

    def remove_http_route_item(self, route_index: int, collection: str, item_index: int) -> None:
        routes = deepcopy(self.http_routes)
        getattr(routes[route_index], collection).pop(item_index)
        self.http_routes = routes

    def update_http_route_item(
        self, route_index: int, collection: str, item_index: int, field: str, value: str
    ) -> None:
        routes = deepcopy(self.http_routes)
        setattr(getattr(routes[route_index], collection)[item_index], field, value)
        self.http_routes = routes

    def set_body_content_type(self, route_index: int, value: str) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.content_type = value
        self.http_routes = routes

    def set_body_text(self, route_index: int, value: str) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.text_body = value
        self.http_routes = routes

    def add_body_field(self, route_index: int) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].body_payload.fields.append(default_kv_item())
        self.http_routes = routes

    def remove_body_field(self, route_index: int, field_index: int) -> None:
        routes = deepcopy(self.http_routes)
        if routes[route_index].body_payload.fields:
            routes[route_index].body_payload.fields.pop(field_index)
        self.http_routes = routes

    def update_body_field(self, route_index: int, field_index: int, field_name: str, value: str) -> None:
        routes = deepcopy(self.http_routes)
        setattr(routes[route_index].body_payload.fields[field_index], field_name, value)
        self.http_routes = routes

    def add_http_validator(self, route_index: int) -> None:
        routes = deepcopy(self.http_routes)
        routes[route_index].validators.append(ValidatorConfig())
        self.http_routes = routes

    def remove_http_validator(self, route_index: int, idx: int) -> None:
        routes = deepcopy(self.http_routes)
        if 0 <= idx < len(routes[route_index].validators):
            routes[route_index].validators.pop(idx)
        self.http_routes = routes

    def update_http_validator(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = deepcopy(self.http_routes)
        setattr(routes[route_index].validators[idx], field, value)
        self.http_routes = routes

    # ── WebSocket route management ─────────────────────────────────────────────

    def add_ws_route(self) -> None:
        routes = deepcopy(self.ws_routes)
        routes.append(WebSocketRouteConfig())
        self.ws_routes = routes

    def remove_ws_route(self, index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if len(routes) == 1:
            routes[0] = WebSocketRouteConfig()
        else:
            routes.pop(index)
        self.ws_routes = routes

    def update_ws_route(self, index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[index], field, value)
        self.ws_routes = routes

    def add_ws_header(self, route_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        routes[route_index].headers.append(default_kv_item())
        self.ws_routes = routes

    def remove_ws_header(self, route_index: int, header_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if 0 <= header_index < len(routes[route_index].headers):
            routes[route_index].headers.pop(header_index)
        self.ws_routes = routes

    def update_ws_header(self, route_index: int, header_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[route_index].headers[header_index], field, value)
        self.ws_routes = routes

    def add_ws_extractor(self, route_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        routes[route_index].extractors.append(ExtractorConfig())
        self.ws_routes = routes

    def remove_ws_extractor(self, route_index: int, extractor_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if 0 <= extractor_index < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(extractor_index)
        self.ws_routes = routes

    def update_ws_extractor(self, route_index: int, extractor_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[route_index].extractors[extractor_index], field, value)
        self.ws_routes = routes

    def add_ws_injection(self, route_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        routes[route_index].injections.append(InjectionConfig())
        self.ws_routes = routes

    def remove_ws_injection(self, route_index: int, injection_index: int) -> None:
        routes = deepcopy(self.ws_routes)
        if 0 <= injection_index < len(routes[route_index].injections):
            routes[route_index].injections.pop(injection_index)
        self.ws_routes = routes

    def update_ws_injection(self, route_index: int, injection_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.ws_routes)
        setattr(routes[route_index].injections[injection_index], field, value)
        self.ws_routes = routes

    # ── gRPC route management ────────────────────────────────────────────────

    def add_grpc_route(self) -> None:
        routes = deepcopy(self.grpc_routes)
        routes.append(default_grpc_route())
        self.grpc_routes = routes

    def remove_grpc_route(self, index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if len(routes) == 1:
            routes[0] = default_grpc_route()
        else:
            routes.pop(index)
        self.grpc_routes = routes

    def update_grpc_route(self, index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[index], field, value)
        self.grpc_routes = routes

    def add_grpc_header(self, route_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        routes[route_index].headers.append(default_kv_item())
        self.grpc_routes = routes

    def remove_grpc_header(self, route_index: int, header_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if 0 <= header_index < len(routes[route_index].headers):
            routes[route_index].headers.pop(header_index)
        self.grpc_routes = routes

    def update_grpc_header(self, route_index: int, header_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[route_index].headers[header_index], field, value)
        self.grpc_routes = routes

    def add_grpc_extractor(self, route_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        routes[route_index].extractors.append(ExtractorConfig())
        self.grpc_routes = routes

    def remove_grpc_extractor(self, route_index: int, extractor_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if 0 <= extractor_index < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(extractor_index)
        self.grpc_routes = routes

    def update_grpc_extractor(self, route_index: int, extractor_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[route_index].extractors[extractor_index], field, value)
        self.grpc_routes = routes

    def add_grpc_injection(self, route_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        routes[route_index].injections.append(InjectionConfig())
        self.grpc_routes = routes

    def remove_grpc_injection(self, route_index: int, injection_index: int) -> None:
        routes = deepcopy(self.grpc_routes)
        if 0 <= injection_index < len(routes[route_index].injections):
            routes[route_index].injections.pop(injection_index)
        self.grpc_routes = routes

    def update_grpc_injection(self, route_index: int, injection_index: int, field: str, value: str) -> None:
        routes = deepcopy(self.grpc_routes)
        setattr(routes[route_index].injections[injection_index], field, value)
        self.grpc_routes = routes

    # ── Active-scenario WS helpers ────────────────────────────────────────────

    def _get_active_ws_routes(self) -> list[WebSocketRouteConfig]:
        if self.active_scenario_id == "main":
            return deepcopy(self.ws_routes)
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return deepcopy(sc.ws_routes)
        return [default_ws_route()]

    def _set_active_ws_routes(self, routes: list[WebSocketRouteConfig]) -> None:
        if self.active_scenario_id == "main":
            self.ws_routes = routes
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == self.active_scenario_id:
                    sc.ws_routes = routes
                    break
            self.scenarios = scenarios

    def set_active_scenario_kind(self, value: str) -> None:
        """Toggle pre/post scenario between http, websocket, and grpc."""
        if self.active_scenario_id == "main":
            return
        scenarios = deepcopy(self.scenarios)
        for sc in scenarios:
            if sc.scenario_id == self.active_scenario_id:
                sc.kind = value
                if value == "websocket" and not sc.ws_routes:
                    sc.ws_routes = [default_ws_route()]
                if value == "http" and not sc.http_routes:
                    sc.http_routes = [default_route()]
                if value == "grpc" and not sc.grpc_routes:
                    sc.grpc_routes = [default_grpc_route()]
                break
        self.scenarios = scenarios

    def add_active_ws_route(self) -> None:
        routes = self._get_active_ws_routes()
        routes.append(WebSocketRouteConfig())
        self._set_active_ws_routes(routes)

    def remove_active_ws_route(self, index: int) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= index < len(routes):
            routes.pop(index)
        self._set_active_ws_routes(routes)

    def update_active_ws_route(self, index: int, field: str, value: str) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= index < len(routes):
            setattr(routes[index], field, value)
        self._set_active_ws_routes(routes)

    def add_active_ws_header(self, route_index: int) -> None:
        routes = self._get_active_ws_routes()
        routes[route_index].headers.append(default_kv_item())
        self._set_active_ws_routes(routes)

    def remove_active_ws_header(self, route_index: int, header_index: int) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= header_index < len(routes[route_index].headers):
            routes[route_index].headers.pop(header_index)
        self._set_active_ws_routes(routes)

    def update_active_ws_header(self, route_index: int, header_index: int, field: str, value: str) -> None:
        routes = self._get_active_ws_routes()
        setattr(routes[route_index].headers[header_index], field, value)
        self._set_active_ws_routes(routes)

    def add_active_ws_extractor(self, route_index: int) -> None:
        routes = self._get_active_ws_routes()
        routes[route_index].extractors.append(ExtractorConfig())
        self._set_active_ws_routes(routes)

    def remove_active_ws_extractor(self, route_index: int, idx: int) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= idx < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(idx)
        self._set_active_ws_routes(routes)

    def update_active_ws_extractor(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_ws_routes()
        setattr(routes[route_index].extractors[idx], field, value)
        self._set_active_ws_routes(routes)

    def add_active_ws_injection(self, route_index: int) -> None:
        routes = self._get_active_ws_routes()
        routes[route_index].injections.append(InjectionConfig())
        self._set_active_ws_routes(routes)

    def remove_active_ws_injection(self, route_index: int, idx: int) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= idx < len(routes[route_index].injections):
            routes[route_index].injections.pop(idx)
        self._set_active_ws_routes(routes)

    def update_active_ws_injection(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_ws_routes()
        setattr(routes[route_index].injections[idx], field, value)
        self._set_active_ws_routes(routes)

    def add_active_ws_dataset_injection(self, route_index: int) -> None:
        routes = self._get_active_ws_routes()
        routes[route_index].dataset_injections.append(InjectionConfig())
        self._set_active_ws_routes(routes)

    def remove_active_ws_dataset_injection(self, route_index: int, idx: int) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= idx < len(routes[route_index].dataset_injections):
            routes[route_index].dataset_injections.pop(idx)
        self._set_active_ws_routes(routes)

    def update_active_ws_dataset_injection(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_ws_routes()
        setattr(routes[route_index].dataset_injections[idx], field, value)
        self._set_active_ws_routes(routes)

    def add_active_ws_validator(self, route_index: int) -> None:
        routes = self._get_active_ws_routes()
        routes[route_index].validators.append(ValidatorConfig())
        self._set_active_ws_routes(routes)

    def remove_active_ws_validator(self, route_index: int, idx: int) -> None:
        routes = self._get_active_ws_routes()
        if 0 <= idx < len(routes[route_index].validators):
            routes[route_index].validators.pop(idx)
        self._set_active_ws_routes(routes)

    def update_active_ws_validator(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_ws_routes()
        setattr(routes[route_index].validators[idx], field, value)
        self._set_active_ws_routes(routes)

    # ── Active-scenario gRPC helpers ───────────────────────────────────────────

    def _get_active_grpc_routes(self) -> list[GRPCRouteConfig]:
        if self.active_scenario_id == "main":
            return deepcopy(self.grpc_routes)
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return deepcopy(sc.grpc_routes)
        return [default_grpc_route()]

    def _set_active_grpc_routes(self, routes: list[GRPCRouteConfig]) -> None:
        if self.active_scenario_id == "main":
            self.grpc_routes = routes
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == self.active_scenario_id:
                    sc.grpc_routes = routes
                    break
            self.scenarios = scenarios

    def add_active_grpc_route(self) -> None:
        routes = self._get_active_grpc_routes()
        routes.append(GRPCRouteConfig())
        self._set_active_grpc_routes(routes)

    def remove_active_grpc_route(self, index: int) -> None:
        routes = self._get_active_grpc_routes()
        if 0 <= index < len(routes):
            routes.pop(index)
        self._set_active_grpc_routes(routes)

    def update_active_grpc_route(self, index: int, field: str, value: str) -> None:
        routes = self._get_active_grpc_routes()
        if 0 <= index < len(routes):
            setattr(routes[index], field, value)
        self._set_active_grpc_routes(routes)

    def add_active_grpc_header(self, route_index: int) -> None:
        routes = self._get_active_grpc_routes()
        routes[route_index].headers.append(default_kv_item())
        self._set_active_grpc_routes(routes)

    def remove_active_grpc_header(self, route_index: int, header_index: int) -> None:
        routes = self._get_active_grpc_routes()
        if 0 <= header_index < len(routes[route_index].headers):
            routes[route_index].headers.pop(header_index)
        self._set_active_grpc_routes(routes)

    def update_active_grpc_header(self, route_index: int, header_index: int, field: str, value: str) -> None:
        routes = self._get_active_grpc_routes()
        setattr(routes[route_index].headers[header_index], field, value)
        self._set_active_grpc_routes(routes)

    def add_active_grpc_extractor(self, route_index: int) -> None:
        routes = self._get_active_grpc_routes()
        routes[route_index].extractors.append(ExtractorConfig())
        self._set_active_grpc_routes(routes)

    def remove_active_grpc_extractor(self, route_index: int, idx: int) -> None:
        routes = self._get_active_grpc_routes()
        if 0 <= idx < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(idx)
        self._set_active_grpc_routes(routes)

    def update_active_grpc_extractor(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_grpc_routes()
        setattr(routes[route_index].extractors[idx], field, value)
        self._set_active_grpc_routes(routes)

    def add_active_grpc_injection(self, route_index: int) -> None:
        routes = self._get_active_grpc_routes()
        routes[route_index].injections.append(InjectionConfig())
        self._set_active_grpc_routes(routes)

    def remove_active_grpc_injection(self, route_index: int, idx: int) -> None:
        routes = self._get_active_grpc_routes()
        if 0 <= idx < len(routes[route_index].injections):
            routes[route_index].injections.pop(idx)
        self._set_active_grpc_routes(routes)

    def update_active_grpc_injection(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_grpc_routes()
        setattr(routes[route_index].injections[idx], field, value)
        self._set_active_grpc_routes(routes)

    # ── Scenario management ────────────────────────────────────────────────────

    def set_active_scenario(self, scenario_id: str) -> None:
        self.active_scenario_id = scenario_id

    def add_pre_scenario(self) -> None:
        pre_count = sum(1 for s in self.scenarios if s.role == "pre")
        sc = ScenarioConfig(
            scenario_id=str(uuid.uuid4())[:8],
            label=f"Pre {pre_count + 1}",
            role="pre",
            order=pre_count,
        )
        scenarios = deepcopy(self.scenarios)
        scenarios.append(sc)
        self.scenarios = scenarios
        self.active_scenario_id = sc.scenario_id

    def add_post_scenario(self) -> None:
        post_count = sum(1 for s in self.scenarios if s.role == "post")
        sc = ScenarioConfig(
            scenario_id=str(uuid.uuid4())[:8],
            label=f"Post {post_count + 1}",
            role="post",
            order=post_count,
        )
        scenarios = deepcopy(self.scenarios)
        scenarios.append(sc)
        self.scenarios = scenarios
        self.active_scenario_id = sc.scenario_id

    def delete_scenario(self, scenario_id: str) -> None:
        scenarios = [s for s in deepcopy(self.scenarios) if s.scenario_id != scenario_id]
        self.scenarios = scenarios
        if self.active_scenario_id == scenario_id:
            self.active_scenario_id = "main"

    def move_scenario_left(self, scenario_id: str) -> None:
        scenarios = deepcopy(self.scenarios)
        target = next((s for s in scenarios if s.scenario_id == scenario_id), None)
        if not target:
            return
        group = sorted([s for s in scenarios if s.role == target.role], key=lambda s: s.order)
        idx = next((i for i, s in enumerate(group) if s.scenario_id == scenario_id), -1)
        if idx <= 0:
            return
        group[idx].order, group[idx - 1].order = group[idx - 1].order, group[idx].order
        self.scenarios = scenarios

    def move_scenario_right(self, scenario_id: str) -> None:
        scenarios = deepcopy(self.scenarios)
        target = next((s for s in scenarios if s.scenario_id == scenario_id), None)
        if not target:
            return
        group = sorted([s for s in scenarios if s.role == target.role], key=lambda s: s.order)
        idx = next((i for i, s in enumerate(group) if s.scenario_id == scenario_id), -1)
        if idx < 0 or idx >= len(group) - 1:
            return
        group[idx].order, group[idx + 1].order = group[idx + 1].order, group[idx].order
        self.scenarios = scenarios

    def start_rename_scenario(self, scenario_id: str) -> None:
        for sc in self.scenarios:
            if sc.scenario_id == scenario_id:
                self.editing_scenario_id = scenario_id
                self.editing_scenario_label = sc.label
                return

    def set_editing_scenario_label(self, label: str) -> None:
        self.editing_scenario_label = label

    def confirm_rename_scenario(self) -> None:
        if not self.editing_scenario_id:
            return
        scenarios = deepcopy(self.scenarios)
        for sc in scenarios:
            if sc.scenario_id == self.editing_scenario_id:
                sc.label = self.editing_scenario_label.strip() or sc.label
                break
        self.scenarios = scenarios
        self.editing_scenario_id = ""
        self.editing_scenario_label = ""

    def cancel_rename_scenario(self) -> None:
        self.editing_scenario_id = ""
        self.editing_scenario_label = ""

    # ── Active-scenario helpers ────────────────────────────────────────────────

    def _get_active_routes(self) -> list[HTTPRouteConfig]:
        if self.active_scenario_id == "main":
            return deepcopy(self.http_routes)
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return deepcopy(sc.http_routes)
        return [default_route()]

    def _set_active_routes(self, routes: list[HTTPRouteConfig]) -> None:
        if self.active_scenario_id == "main":
            self.http_routes = routes
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == self.active_scenario_id:
                    sc.http_routes = routes
                    break
            self.scenarios = scenarios

    # ── Active-scenario setters (URL, name) ───────────────────────────────────

    def set_active_scenario_url(self, value: str) -> None:
        if self.active_scenario_id == "main":
            self.target_url = value
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == self.active_scenario_id:
                    sc.target_url = value
                    break
            self.scenarios = scenarios

    def set_active_scenario_test_name(self, value: str) -> None:
        if self.active_scenario_id == "main":
            self.test_name = value
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == self.active_scenario_id:
                    sc.test_name = value
                    break
            self.scenarios = scenarios

    # ── Active-scenario route CRUD ─────────────────────────────────────────────

    def add_active_http_route(self) -> None:
        if self.active_scenario_id == "main":
            self.add_http_route()
        else:
            routes = self._get_active_routes()
            routes.append(default_route())
            self._set_active_routes(routes)

    def remove_active_http_route(self, index: int) -> None:
        if self.active_scenario_id == "main":
            self.remove_http_route(index)
        else:
            routes = self._get_active_routes()
            if len(routes) == 1:
                routes[0] = default_route()
            else:
                routes.pop(index)
            self._set_active_routes(routes)

    def update_active_http_route(self, index: int, field: str, value: str) -> None:
        if self.active_scenario_id == "main":
            self.update_http_route(index, field, value)
        else:
            routes = self._get_active_routes()
            setattr(routes[index], field, value)
            self._set_active_routes(routes)

    def add_active_route_item(self, route_index: int, collection: str) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            if collection in ("headers", "query_params"):
                getattr(routes[route_index], collection).append(default_kv_item())
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.add_http_route_item(route_index, collection)
        else:
            routes = self._get_active_routes()
            getattr(routes[route_index], collection).append(default_kv_item())
            self._set_active_routes(routes)

    def remove_active_route_item(self, route_index: int, collection: str, item_index: int) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            if collection in ("headers", "query_params"):
                items = getattr(routes[route_index], collection)
                if 0 <= item_index < len(items):
                    items.pop(item_index)
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.remove_http_route_item(route_index, collection, item_index)
        else:
            routes = self._get_active_routes()
            getattr(routes[route_index], collection).pop(item_index)
            self._set_active_routes(routes)

    def update_active_route_item(
        self, route_index: int, collection: str, item_index: int, field: str, value: str
    ) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            if collection in ("headers", "query_params"):
                setattr(getattr(routes[route_index], collection)[item_index], field, value)
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.update_http_route_item(route_index, collection, item_index, field, value)
        else:
            routes = self._get_active_routes()
            setattr(getattr(routes[route_index], collection)[item_index], field, value)
            self._set_active_routes(routes)

    def set_active_body_content_type(self, route_index: int, value: str) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            routes[route_index].body_payload.content_type = value
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.set_body_content_type(route_index, value)
        else:
            routes = self._get_active_routes()
            routes[route_index].body_payload.content_type = value
            self._set_active_routes(routes)

    def set_active_body_text(self, route_index: int, value: str) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            routes[route_index].body_payload.text_body = value
            routes[route_index].message_payload = value
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.set_body_text(route_index, value)
        else:
            routes = self._get_active_routes()
            routes[route_index].body_payload.text_body = value
            self._set_active_routes(routes)

    def add_active_body_field(self, route_index: int) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            routes[route_index].body_payload.fields.append(default_kv_item())
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.add_body_field(route_index)
        else:
            routes = self._get_active_routes()
            routes[route_index].body_payload.fields.append(default_kv_item())
            self._set_active_routes(routes)

    def remove_active_body_field(self, route_index: int, field_index: int) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            if routes[route_index].body_payload.fields:
                routes[route_index].body_payload.fields.pop(field_index)
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.remove_body_field(route_index, field_index)
        else:
            routes = self._get_active_routes()
            if routes[route_index].body_payload.fields:
                routes[route_index].body_payload.fields.pop(field_index)
            self._set_active_routes(routes)

    def update_active_body_field(self, route_index: int, field_index: int, field_name: str, value: str) -> None:
        if self.active_scenario_kind == "websocket":
            routes = self._get_active_ws_routes()
            setattr(routes[route_index].body_payload.fields[field_index], field_name, value)
            self._set_active_ws_routes(routes)
        elif self.active_scenario_id == "main":
            self.update_body_field(route_index, field_index, field_name, value)
        else:
            routes = self._get_active_routes()
            setattr(routes[route_index].body_payload.fields[field_index], field_name, value)
            self._set_active_routes(routes)

    # ── Active-scenario extractors ─────────────────────────────────────────────

    def add_active_extractor(self, route_index: int) -> None:
        routes = self._get_active_routes()
        routes[route_index].extractors.append(ExtractorConfig())
        self._set_active_routes(routes)

    def remove_active_extractor(self, route_index: int, idx: int) -> None:
        routes = self._get_active_routes()
        if 0 <= idx < len(routes[route_index].extractors):
            routes[route_index].extractors.pop(idx)
        self._set_active_routes(routes)

    def update_active_extractor(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        setattr(routes[route_index].extractors[idx], field, value)
        self._set_active_routes(routes)

    # ── Active-scenario injections ─────────────────────────────────────────────

    def add_active_injection(self, route_index: int) -> None:
        routes = self._get_active_routes()
        routes[route_index].injections.append(InjectionConfig())
        self._set_active_routes(routes)

    def remove_active_injection(self, route_index: int, idx: int) -> None:
        routes = self._get_active_routes()
        if 0 <= idx < len(routes[route_index].injections):
            routes[route_index].injections.pop(idx)
        self._set_active_routes(routes)

    def update_active_injection(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        setattr(routes[route_index].injections[idx], field, value)
        self._set_active_routes(routes)

    def add_active_dataset_injection(self, route_index: int) -> None:
        routes = self._get_active_routes()
        routes[route_index].dataset_injections.append(InjectionConfig())
        self._set_active_routes(routes)

    def remove_active_dataset_injection(self, route_index: int, idx: int) -> None:
        routes = self._get_active_routes()
        if 0 <= idx < len(routes[route_index].dataset_injections):
            routes[route_index].dataset_injections.pop(idx)
        self._set_active_routes(routes)

    def update_active_dataset_injection(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        setattr(routes[route_index].dataset_injections[idx], field, value)
        self._set_active_routes(routes)

    # ── Active-scenario HTTP validators ───────────────────────────────────────

    def add_active_http_validator(self, route_index: int) -> None:
        routes = self._get_active_routes()
        routes[route_index].validators.append(ValidatorConfig())
        self._set_active_routes(routes)

    def remove_active_http_validator(self, route_index: int, idx: int) -> None:
        routes = self._get_active_routes()
        if 0 <= idx < len(routes[route_index].validators):
            routes[route_index].validators.pop(idx)
        self._set_active_routes(routes)

    def update_active_http_validator(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        setattr(routes[route_index].validators[idx], field, value)
        self._set_active_routes(routes)

    # ── Active-scenario body params ────────────────────────────────────────────

    def add_active_body_param(self, route_index: int) -> None:
        routes = self._get_active_routes()
        routes[route_index].body_params.append(BodyParamConfig())
        self._set_active_routes(routes)

    def remove_active_body_param(self, route_index: int, idx: int) -> None:
        routes = self._get_active_routes()
        if 0 <= idx < len(routes[route_index].body_params):
            routes[route_index].body_params.pop(idx)
        self._set_active_routes(routes)

    def update_active_body_param(self, route_index: int, idx: int, field: str, value: str) -> None:
        routes = self._get_active_routes()
        setattr(routes[route_index].body_params[idx], field, value)
        self._set_active_routes(routes)

    # ── Import dialog ──────────────────────────────────────────────────────────

    def open_import_dialog(self, route_index: int, collection: str) -> None:
        self.import_scenario_id = self.active_scenario_id
        self.import_dialog_for_route = route_index
        self.import_route_index = route_index
        self.import_collection = collection
        self.import_key = ""
        self.import_strategy = "round-robin"
        self.import_mode = "single"
        self.import_text = ""

    def close_import_dialog(self) -> None:
        self.import_dialog_for_route = -1
        self.import_text = ""

    def set_import_key(self, value: str) -> None:
        self.import_key = value

    def set_import_strategy(self, value: str) -> None:
        self.import_strategy = value

    def set_import_text(self, value: str) -> None:
        self.import_text = value

    def set_import_collection(self, collection: str) -> None:
        self.import_collection = collection

    def set_import_mode(self, mode: str) -> None:
        self.import_mode = mode

    def set_run_type(self, value: str) -> None:
        self.run_type = value

    def set_cron_expression(self, value: str) -> None:
        self.cron_expression = value
        fields = value.strip().split()
        self.cron_valid = len(fields) == 5 or value == ""

    def submit_import_items(self) -> None:
        if not self.import_text.strip():
            return
        if not self.import_collection or self.import_route_index < 0:
            return

        # Get routes for the scenario that was active when dialog opened.
        use_ws_routes = False
        if self.import_scenario_id == "main":
            use_ws_routes = self.active_tab == "websocket"
            source_routes = self.ws_routes if use_ws_routes else self.http_routes
            if self.import_route_index >= len(source_routes):
                return
            routes = deepcopy(source_routes)
        else:
            target_sc = next((s for s in self.scenarios if s.scenario_id == self.import_scenario_id), None)
            if not target_sc:
                return
            use_ws_routes = target_sc.kind == "websocket"
            source_routes = target_sc.ws_routes if use_ws_routes else target_sc.http_routes
            if self.import_route_index >= len(source_routes):
                return
            routes = deepcopy(source_routes)

        if use_ws_routes and self.import_collection not in ("headers", "query_params", "body_fields"):
            return

        if self.import_collection == "body_params" and not use_ws_routes:
            body_params = routes[self.import_route_index].body_params
            if self.import_mode == "multi":
                for line in self.import_text.splitlines():
                    line = line.strip()
                    if not line or "=" not in line:
                        continue
                    name, _, vals = line.partition("=")
                    name = name.strip()
                    if not name:
                        continue
                    existing_idx = next((i for i, p in enumerate(body_params) if p.name == name), None)
                    param = BodyParamConfig(name=name, values_str=vals.strip())
                    if existing_idx is not None:
                        body_params[existing_idx] = param
                    else:
                        body_params.append(param)
            else:
                if not self.import_key.strip():
                    return
                lines = [line.strip() for line in self.import_text.splitlines() if line.strip()]
                if not lines:
                    return
                name = self.import_key.strip()
                param = BodyParamConfig(name=name, values_str=", ".join(lines))
                existing_idx = next((i for i, p in enumerate(body_params) if p.name == name), None)
                if existing_idx is not None:
                    body_params[existing_idx] = param
                else:
                    body_params.append(param)
        else:
            if self.import_collection == "body_fields":
                items = routes[self.import_route_index].body_payload.fields
            else:
                items = getattr(routes[self.import_route_index], self.import_collection, [])
            if self.import_mode == "multi":
                for line in self.import_text.splitlines():
                    line = line.strip()
                    if not line or "=" not in line:
                        continue
                    key, _, val = line.partition("=")
                    key = key.strip()
                    val = val.strip()
                    if not key:
                        continue
                    new_item = KeyValueItem(key=key, value=val, values=[val], strategy="single")
                    existing_idx = next((i for i, item in enumerate(items) if item.key == key), None)
                    if existing_idx is not None:
                        items[existing_idx] = new_item
                    else:
                        items.append(new_item)
            else:
                if not self.import_key.strip():
                    return
                lines = [line.strip() for line in self.import_text.splitlines() if line.strip()]
                if not lines:
                    return
                new_item = KeyValueItem(
                    key=self.import_key, value=lines[0], values=lines, strategy=self.import_strategy
                )
                existing_idx = next((i for i, item in enumerate(items) if item.key == self.import_key), None)
                if existing_idx is not None:
                    items[existing_idx] = new_item
                else:
                    items.append(new_item)

        if self.import_scenario_id == "main":
            if use_ws_routes:
                self.ws_routes = routes
            else:
                self.http_routes = routes
        else:
            scenarios = deepcopy(self.scenarios)
            for sc in scenarios:
                if sc.scenario_id == self.import_scenario_id:
                    if use_ws_routes:
                        sc.ws_routes = routes
                    else:
                        sc.http_routes = routes
                    break
            self.scenarios = scenarios

        self.close_import_dialog()

    def reset_http_form(self) -> None:
        self.test_name = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.http_routes = [default_route()]
        self.scenarios = []
        self.active_scenario_id = "main"
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_rps = ""
        self.warmup_workers = ""
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    def reset_ws_form(self) -> None:
        self.test_name = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.ws_routes = [default_ws_route()]
        self.scenarios = []
        self.active_scenario_id = "main"
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_mode = "rps"
        self.warmup_rps = ""
        self.warmup_workers = ""
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    def reset_grpc_form(self) -> None:
        self.test_name = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.grpc_routes = [default_grpc_route()]
        self.scenarios = []
        self.active_scenario_id = "main"
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_rps = ""
        self.warmup_workers = ""
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    # ── Computed vars ──────────────────────────────────────────────────────────

    @rx.var
    def pre_scenarios(self) -> list[ScenarioConfig]:
        return sorted([s for s in self.scenarios if s.role == "pre"], key=lambda s: s.order)

    @rx.var
    def post_scenarios(self) -> list[ScenarioConfig]:
        return sorted([s for s in self.scenarios if s.role == "post"], key=lambda s: s.order)

    @rx.var
    def pre_scenario_count(self) -> int:
        return len(self.pre_scenarios)

    @rx.var
    def post_scenario_count(self) -> int:
        return len(self.post_scenarios)

    @rx.var
    def active_is_main(self) -> bool:
        return self.active_scenario_id == "main"

    @rx.var
    def active_scenario_target_url(self) -> str:
        if self.active_scenario_id == "main":
            return self.target_url
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.target_url
        return ""

    @rx.var
    def active_scenario_test_name(self) -> str:
        if self.active_scenario_id == "main":
            return self.test_name
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.test_name
        return ""

    @rx.var
    def active_scenario_http_routes(self) -> list[HTTPRouteConfig]:
        if self.active_scenario_id == "main":
            return self.http_routes
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.http_routes
        return [default_route()]

    @rx.var
    def active_scenario_route_count_label(self) -> str:
        count = len(self.active_scenario_http_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def active_scenario_kind(self) -> str:
        if self.active_scenario_id == "main":
            return self.active_tab
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.kind
        return "http"

    @rx.var
    def active_scenario_is_ws(self) -> bool:
        if self.active_scenario_id == "main":
            return self.active_tab == "websocket"
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.kind == "websocket"
        return False

    @rx.var
    def active_scenario_ws_routes(self) -> list[WebSocketRouteConfig]:
        if self.active_scenario_id == "main":
            return self.ws_routes
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.ws_routes
        return [default_ws_route()]

    @rx.var
    def active_scenario_ws_route_count_label(self) -> str:
        count = len(self.active_scenario_ws_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def ws_route_count_label(self) -> str:
        count = len(self.ws_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def active_scenario_is_grpc(self) -> bool:
        if self.active_scenario_id == "main":
            return self.active_tab == "grpc"
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.kind == "grpc"
        return False

    @rx.var
    def active_scenario_grpc_routes(self) -> list[GRPCRouteConfig]:
        if self.active_scenario_id == "main":
            return self.grpc_routes
        for sc in self.scenarios:
            if sc.scenario_id == self.active_scenario_id:
                return sc.grpc_routes
        return [default_grpc_route()]

    @rx.var
    def active_scenario_grpc_route_count_label(self) -> str:
        count = len(self.active_scenario_grpc_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def grpc_route_count_label(self) -> str:
        count = len(self.grpc_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def scenario_kind_options(self) -> list[str]:
        return Protocol.all()

    @rx.var
    def warmup_mode(self) -> str:
        return self.load_mode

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

    # ── Route serialization helper ────────────────────────────────────────────

    def _build_route_dicts(self, routes: list[HTTPRouteConfig]) -> list[dict]:
        result = []
        for route in routes:
            body_payload = self._build_body_payload_for_request(route.body_payload, route.body_params)
            body_template = ""
            if not route.body_params and route.body_payload.content_type == "json" and route.body_payload.text_body:
                try:
                    parsed_json = json.loads(route.body_payload.text_body)
                    if not isinstance(parsed_json, dict):
                        body_payload = {}
                        body_template = route.body_payload.text_body
                except (json.JSONDecodeError, ValueError):
                    pass

            rd: dict = {
                "method": route.method,
                "path": route.path,
                "scheme": None if route.scheme == "inherit" else route.scheme,
                "http_version": None if route.http_version == "inherit" else route.http_version,
                "headers": self._items_to_dict(route.headers),
                "query_params": self._items_to_dict(route.query_params),
                "path_params": self._items_to_dict(route.path_params),
                "body_payload": body_payload,
                "weight": int(route.weight or "0"),
                "timeout_ms": int(route.timeout_ms or "0"),
                "success_criteria": {
                    "expected_status_code": int(route.expected_status_code or "0"),
                    "p99_latency_ms": int(route.p99_latency_ms or "0"),
                },
            }
            if route.body_params:
                rd["body_template"] = route.body_payload.text_body
                rd["body_params"] = [
                    {"name": p.name, "values": [v.strip() for v in p.values_str.split(",") if v.strip()]}
                    for p in route.body_params
                    if p.name
                ]
            elif body_template:
                rd["body_template"] = body_template
            if route.extractors:
                rd["extractors"] = [
                    {"source": e.source, "rule": e.rule, "var_name": e.var_name} for e in route.extractors
                ]
            all_injections = list(route.injections) + list(route.dataset_injections)
            if all_injections:
                rd["injections"] = [
                    {"into": inj.into, "key": inj.key, "var_name": inj.var_name}
                    for inj in all_injections
                    if inj.key and inj.var_name
                ]
            if route.validators:
                rd["validators"] = [{"type": v.type, "rule": v.rule} for v in route.validators if v.rule]
            result.append(rd)
        return result

    @rx.var
    def http_payload(self) -> dict:
        main_routes = self._build_route_dicts(self.http_routes)

        scenario_list = []
        for sc in self.pre_scenarios:
            scenario_list.append(
                {
                    "role": "pre",
                    "label": sc.label,
                    "order": sc.order,
                    "target_url": sc.target_url,
                    "routes": self._build_route_dicts(sc.http_routes),
                }
            )
        for sc in self.post_scenarios:
            scenario_list.append(
                {
                    "role": "post",
                    "label": sc.label,
                    "order": sc.order,
                    "target_url": sc.target_url,
                    "routes": self._build_route_dicts(sc.http_routes),
                }
            )

        load_shape = {
            "load_value": int(self.load_value or "0") if self.load_value else None,
            "ramp_up_seconds": int(self.ramp_up_seconds or "0") if self.ramp_up_seconds else None,
            "duration_seconds": int(self.duration_seconds or "0") if self.duration_seconds else None,
        }
        if self.enable_warmup:
            load_shape["warmup_duration_seconds"] = (
                int(self.warmup_duration_seconds or "0") if self.warmup_duration_seconds else 0
            )
            if self.warmup_mode == "rps" and self.warmup_rps:
                load_shape["warmup_rps"] = int(self.warmup_rps or "0")
            elif self.warmup_mode == "workers" and self.warmup_workers:
                load_shape["warmup_workers"] = int(self.warmup_workers or "0")

        payload: dict = {
            "name": self.test_name or "Untitled load test",
            "kind": "http",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_mode": self.load_mode,
            "load_shape": load_shape,
            "routes": main_routes,
            "scenarios": scenario_list,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
        }
        if self.selected_dataset_id:
            payload["dataset_id"] = self.selected_dataset_id
        return payload

    @rx.var
    def http_payload_preview(self) -> str:
        return json.dumps(self.http_payload, indent=2, ensure_ascii=True)

    def _build_ws_route_dicts(self, routes: list[WebSocketRouteConfig]) -> list[dict]:
        result = []
        for route in routes:
            body_payload = self._build_body_payload_for_request(route.body_payload)
            if not body_payload and route.message_payload:
                body_payload = {"content_type": "text", "text_body": route.message_payload}
            rd: dict = {
                "method": "WS",
                "path": route.path,
                "headers": self._items_to_dict(route.headers),
                "query_params": self._items_to_dict(route.query_params),
                "body_payload": body_payload,
                "message_interval_ms": int(route.message_interval_ms or "0"),
                "read_timeout_ms": int(route.read_timeout_ms or "5000"),
                "timeout_ms": int(route.timeout_ms or "0"),
                "weight": int(route.weight or "100"),
                "success_criteria": {"expected_status_code": 200, "p99_latency_ms": int(route.p99_latency_ms or "5000")},
            }
            if route.extractors:
                rd["extractors"] = [
                    {"source": e.source, "rule": e.rule, "var_name": e.var_name}
                    for e in route.extractors
                    if e.var_name and e.rule
                ]
            all_injections = list(route.injections) + list(route.dataset_injections)
            if all_injections:
                rd["injections"] = [
                    {"into": inj.into, "key": inj.key, "var_name": inj.var_name}
                    for inj in all_injections
                    if inj.var_name and inj.key
                ]
            if route.validators:
                rd["validators"] = [{"type": v.type, "rule": v.rule} for v in route.validators if v.rule]
            result.append(rd)
        return result

    @rx.var
    def ws_payload(self) -> dict:
        main_routes = self._build_ws_route_dicts(self.ws_routes)

        scenario_list = []
        for sc in self.pre_scenarios:
            if sc.kind == "websocket":
                routes = self._build_ws_route_dicts(sc.ws_routes)
            else:
                routes = self._build_route_dicts(sc.http_routes)
            scenario_list.append(
                {
                    "role": "pre",
                    "label": sc.label,
                    "order": sc.order,
                    "target_url": sc.target_url,
                    "routes": routes,
                }
            )
        for sc in self.post_scenarios:
            if sc.kind == "websocket":
                routes = self._build_ws_route_dicts(sc.ws_routes)
            else:
                routes = self._build_route_dicts(sc.http_routes)
            scenario_list.append(
                {
                    "role": "post",
                    "label": sc.label,
                    "order": sc.order,
                    "target_url": sc.target_url,
                    "routes": routes,
                }
            )

        load_shape = {
            "load_value": int(self.load_value or "0") if self.load_value else None,
            "ramp_up_seconds": int(self.ramp_up_seconds or "0") if self.ramp_up_seconds else None,
            "duration_seconds": int(self.duration_seconds or "0") if self.duration_seconds else None,
        }
        if self.enable_warmup:
            load_shape["warmup_duration_seconds"] = (
                int(self.warmup_duration_seconds or "0") if self.warmup_duration_seconds else 0
            )
            if self.warmup_mode == "rps" and self.warmup_rps:
                load_shape["warmup_rps"] = int(self.warmup_rps or "0")
            elif self.warmup_mode == "workers" and self.warmup_workers:
                load_shape["warmup_workers"] = int(self.warmup_workers or "0")

        payload: dict = {
            "name": self.test_name or "Untitled load test",
            "kind": "websocket",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_mode": self.load_mode,
            "load_shape": load_shape,
            "routes": main_routes,
            "scenarios": scenario_list,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
            "ws_failure_percentage": int(self.ws_failure_percentage or "5") if self.ws_failure_percentage else 5,
        }
        if self.selected_dataset_id:
            payload["dataset_id"] = self.selected_dataset_id
        return payload

    @rx.var
    def ws_payload_preview(self) -> str:
        return json.dumps(self.ws_payload, indent=2, ensure_ascii=True)

    def _build_grpc_route_dicts(self, routes: list[GRPCRouteConfig]) -> list[dict]:
        result = []
        for route in routes:
            try:
                body = json.loads(route.body_payload) if route.body_payload.strip() else {}
            except (json.JSONDecodeError, AttributeError):
                body = {}

            rd = {
                "method": "POST",
                "path": route.path,
                "encoding": route.encoding or "json",
                "headers": self._items_to_dict(route.headers),
                "body_payload": body,
                "weight": int(route.weight or "100"),
                "timeout_ms": int(route.timeout_ms or "0"),
                "success_criteria": {
                    "expected_status_code": 200,
                    "p99_latency_ms": int(route.p99_latency_ms or "500"),
                },
            }
            if route.extractors:
                rd["extractors"] = [
                    {"source": e.source, "rule": e.rule, "var_name": e.var_name}
                    for e in route.extractors
                    if e.var_name and e.rule
                ]
            if route.injections:
                rd["injections"] = [
                    {"into": inj.into, "key": inj.key, "var_name": inj.var_name}
                    for inj in route.injections
                    if inj.var_name and inj.key
                ]
            result.append(rd)
        return result

    @rx.var
    def grpc_payload(self) -> dict:
        main_routes = self._build_grpc_route_dicts(self.grpc_routes)

        scenario_list = []
        for sc in self.pre_scenarios:
            if sc.kind == "grpc":
                routes = self._build_grpc_route_dicts(sc.grpc_routes)
            else:
                routes = self._build_route_dicts(sc.http_routes)
            scenario_list.append(
                {
                    "role": "pre",
                    "label": sc.label,
                    "order": sc.order,
                    "target_url": sc.target_url,
                    "routes": routes,
                }
            )
        for sc in self.post_scenarios:
            if sc.kind == "grpc":
                routes = self._build_grpc_route_dicts(sc.grpc_routes)
            else:
                routes = self._build_route_dicts(sc.http_routes)
            scenario_list.append(
                {
                    "role": "post",
                    "label": sc.label,
                    "order": sc.order,
                    "target_url": sc.target_url,
                    "routes": routes,
                }
            )

        load_shape = {
            "load_value": int(self.load_value or "0") if self.load_value else None,
            "ramp_up_seconds": int(self.ramp_up_seconds or "0") if self.ramp_up_seconds else None,
            "duration_seconds": int(self.duration_seconds or "0") if self.duration_seconds else None,
        }
        if self.enable_warmup:
            load_shape["warmup_duration_seconds"] = (
                int(self.warmup_duration_seconds or "0") if self.warmup_duration_seconds else 0
            )
            if self.warmup_mode == "rps" and self.warmup_rps:
                load_shape["warmup_rps"] = int(self.warmup_rps or "0")
            elif self.warmup_mode == "workers" and self.warmup_workers:
                load_shape["warmup_workers"] = int(self.warmup_workers or "0")

        return {
            "name": self.test_name or "Untitled gRPC test",
            "kind": "grpc",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_mode": "workers",
            "load_shape": load_shape,
            "routes": main_routes,
            "scenarios": scenario_list,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
        }

    @rx.var
    def grpc_payload_preview(self) -> str:
        return json.dumps(self.grpc_payload, indent=2, ensure_ascii=True)

    @rx.var
    def can_submit_grpc(self) -> bool:
        if not self.target_url.strip():
            return False
        return all(route.path.strip().startswith("/") for route in self.grpc_routes)

    def get_serialized_routes(self) -> list[dict]:
        return self._build_route_dicts(self.http_routes)

    @rx.var
    def route_count_label(self) -> str:
        count = len(self.http_routes)
        return f"{count} route" if count == 1 else f"{count} routes"

    @rx.var
    def can_submit_http(self) -> bool:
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

    @rx.var
    def can_submit_ws(self) -> bool:
        if not self.selected_project_iid or not self.selected_service_iid:
            return False
        if not self.target_url.strip():
            return False
        if not self.ws_routes:
            return False
        return all(route.path.strip() for route in self.ws_routes)

    # ── Submission ─────────────────────────────────────────────────────────────

    def _validate_numeric_fields(self) -> list[str]:
        """Return a list of human-readable validation error messages for numeric fields."""
        errors = []

        # Global load shape fields
        err = parse_positive_int(self.load_value or "", "Workers / Target RPS", 1)
        if err:
            errors.append(err)

        err = parse_positive_int(self.ramp_up_seconds or "0", "Ramp-Up Seconds", 0)
        if err:
            errors.append(err)

        err = parse_positive_int(self.duration_seconds or "", "Duration Seconds", 1)
        if err:
            errors.append(err)

        if self.enable_warmup:
            err = parse_positive_int(self.warmup_duration_seconds or "", "Warmup Duration", 1)
            if err:
                errors.append(err)
            if self.warmup_mode == "rps" and self.warmup_rps:
                err = parse_positive_int(self.warmup_rps, "Warmup RPS", 1)
                if err:
                    errors.append(err)
            if self.warmup_mode == "workers" and self.warmup_workers:
                err = parse_positive_int(self.warmup_workers, "Warmup Workers", 1)
                if err:
                    errors.append(err)

        self._validate_routes(errors)
        return errors

    def _validate_routes(self, errors: list[str]) -> None:
        """Validate per-route numeric fields. Routes can be HTTP or WebSocket depending on active tab."""
        routes = self.ws_routes if self.active_tab == "websocket" else self.http_routes
        route_type = "WS Route" if self.active_tab == "websocket" else "Route"

        for i, route in enumerate(routes):
            label = f"{route_type} {i + 1}"
            err = parse_positive_int(route.weight or "", f"{label}: Weight", 1)
            if err:
                errors.append(err)
            err = parse_positive_int(route.p99_latency_ms or "", f"{label}: P99 Max RT", 1)
            if err:
                errors.append(err)
            err = parse_positive_int(route.timeout_ms or "0", f"{label}: Request Timeout", 0)
            if err:
                errors.append(err)

            if self.active_tab == "websocket":
                err = parse_positive_int(route.read_timeout_ms or "0", f"{label}: Read Timeout", 0)
                if err:
                    errors.append(err)

    def submit_http_test(self) -> None:
        self.is_submitting = True
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

        # Validate numeric fields before sending
        field_errors = self._validate_numeric_fields()
        if field_errors:
            for msg in field_errors:
                yield rx.toast.error(msg, duration=5000)
            self.is_submitting = False
            return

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

        # Select payload based on active tab
        if self.active_tab == "websocket":
            payload = deepcopy(self.ws_payload)
        elif self.active_tab == "grpc":
            payload = deepcopy(self.grpc_payload)
        else:
            payload = deepcopy(self.http_payload)

        payload["run_type"] = self.run_type
        if self.run_type == "scheduled":
            payload["cron_expression"] = self.cron_expression

        if self.run_type == "scheduled":
            response = self._create_scheduled_run(payload)
            scheduled_run_id = response.get("data", {}).get("scheduled_run_id")
            if response.get("ok") and scheduled_run_id:
                self.submission_message = f"Scheduled run created: {scheduled_run_id}"
            else:
                error = response.get("error", "Unknown error")
                if "already exists" in error:
                    self.submission_message = (
                        "A scheduled run already exists for this service with this cron expression."
                    )
                else:
                    self.submission_message = f"Scheduled run creation failed: {error}"
        else:
            response = create_run_safe(payload)
            run_id = response.get("data", {}).get("run_id")
            if response.get("ok") and run_id:
                self.submission_message = f"Run request created for {run_id}."
                self.is_submitting = False
                yield rx.redirect(f"/analytics/run?run_id={run_id}")
                return
            else:
                error = response.get("error", "Unknown error")
                self.submission_message = f"Run request failed: {error}"
                yield rx.toast.error(f"Run failed: {error}", duration=6000)

        self.is_submitting = False
        self.submission_error = not response.get("ok")
        self.last_response = json.dumps(response.get("data", {}), indent=2, ensure_ascii=True)

    def _create_scheduled_run(self, payload: dict) -> dict:
        try:
            return ScheduledAPIClient.create_scheduled_run(payload)
        except Exception as e:
            return {"ok": False, "error": str(e)}

    def submit_scheduled_run_edit(self) -> None:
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
            self.submission_message = f"Error saving changes: {e!s}"

    # ── Prefill ────────────────────────────────────────────────────────────────

    def on_mount_prefill(self) -> list:
        try:
            url_str = str(self.router.url)
            params = parse_query_params(url_str)

            repeat_run_id = params.get("repeat_run_id")
            if repeat_run_id:
                return self._load_repeat_run(repeat_run_id)

            target_url = params.get("target_url")
            tab = params.get("tab")
            project_iid = params.get("project_iid")
            service_iid = params.get("service_iid")

            if target_url:
                self.target_url = target_url
            if tab and tab in ("http", "grpc", "websocket"):
                self.active_tab = tab
            if project_iid:
                self.on_select_project(project_iid)
            if service_iid:
                self.selected_service_iid = service_iid
        except Exception:
            pass
        return []

    def _load_ws_route_config(self, route_config: dict) -> WebSocketRouteConfig:
        """Deserialize a route config dict into WebSocketRouteConfig."""
        body_payload = route_config.get("body_payload", {})
        route = WebSocketRouteConfig(
            path=route_config.get("path", "/ws"),
            message_payload=body_payload.get("text_body", ""),
            message_interval_ms=str(route_config.get("message_interval_ms", "0")),
            read_timeout_ms=str(route_config.get("read_timeout_ms", "5000")),
            timeout_ms=str(route_config.get("timeout_ms", "0")),
            weight=str(route_config.get("weight", "100")),
            p99_latency_ms=str(route_config.get("success_criteria", {}).get("p99_latency_ms", "5000")),
        )
        if body_payload:
            route.body_payload.content_type = body_payload.get("content_type", "text")
            route.body_payload.text_body = body_payload.get("text_body", "")
            fields = body_payload.get("fields", {})
            if isinstance(fields, dict):
                for key, value in fields.items():
                    route.body_payload.fields.append(
                        KeyValueItem(key=key, value=str(value) if not isinstance(value, str) else value)
                    )
        for key, value in route_config.get("query_params", {}).items():
            if isinstance(value, dict) and "values" in value:
                route.query_params.append(
                    KeyValueItem(key=key, values=value.get("values", []), strategy=value.get("strategy", "single"))
                )
            else:
                route.query_params.append(KeyValueItem(key=key, value=str(value) if not isinstance(value, str) else value))
        for key, value in route_config.get("headers", {}).items():
            route.headers.append(KeyValueItem(key=key, value=value))
        for ext_config in route_config.get("extractors", []):
            route.extractors.append(
                ExtractorConfig(
                    source=ext_config.get("source", "body"),
                    rule=ext_config.get("rule", ""),
                    var_name=ext_config.get("var_name", ""),
                )
            )
        for inj_config in route_config.get("injections", []):
            route.injections.append(
                InjectionConfig(
                    into=inj_config.get("into", "path"),
                    key=inj_config.get("key", ""),
                    var_name=inj_config.get("var_name", ""),
                )
            )
        for val_config in route_config.get("validators", []):
            route.validators.append(
                ValidatorConfig(
                    type=val_config.get("type", "exact"),
                    rule=val_config.get("rule", ""),
                )
            )
        return route

    def _load_grpc_route_config(self, route_config: dict) -> GRPCRouteConfig:
        """Deserialize a route config dict into GRPCRouteConfig."""
        body_payload = route_config.get("body_payload", {})
        route = GRPCRouteConfig(
            path=route_config.get("path", "/package.Service/Method"),
            encoding=route_config.get("encoding", "json"),
            body_payload=json.dumps(body_payload) if body_payload else "{}",
            weight=str(route_config.get("weight", "100")),
            p99_latency_ms=str(route_config.get("success_criteria", {}).get("p99_latency_ms", "500")),
        )
        for key, value in route_config.get("headers", {}).items():
            route.headers.append(KeyValueItem(key=key, value=value))
        for ext_config in route_config.get("extractors", []):
            route.extractors.append(
                ExtractorConfig(
                    source=ext_config.get("source", "body"),
                    rule=ext_config.get("rule", ""),
                    var_name=ext_config.get("var_name", ""),
                )
            )
        for inj_config in route_config.get("injections", []):
            route.injections.append(
                InjectionConfig(
                    into=inj_config.get("into", "path"),
                    key=inj_config.get("key", ""),
                    var_name=inj_config.get("var_name", ""),
                )
            )
        return route

    def _load_route_config(self, route_config: dict) -> HTTPRouteConfig:
        """Helper to deserialize a route config dict into HTTPRouteConfig."""
        route = HTTPRouteConfig(
            method=route_config.get("method", "GET"),
            path=route_config.get("path", "/"),
            scheme=route_config.get("scheme") or "inherit",
            http_version=route_config.get("http_version") or "inherit",
            weight=str(route_config.get("weight", "100")),
            expected_status_code=str(route_config.get("success_criteria", {}).get("expected_status_code", "200")),
            p99_latency_ms=str(route_config.get("success_criteria", {}).get("p99_latency_ms", "199")),
            timeout_ms=str(route_config.get("timeout_ms", "0")),
        )

        def _load_kv_dict(items_dict: dict, target_list: list) -> None:
            for key, value in items_dict.items():
                if isinstance(value, dict) and "values" in value:
                    target_list.append(
                        KeyValueItem(key=key, values=value.get("values", []), strategy=value.get("strategy", "single"))
                    )
                else:
                    target_list.append(KeyValueItem(key=key, value=str(value) if not isinstance(value, str) else value))

        _load_kv_dict(route_config.get("headers", {}), route.headers)
        _load_kv_dict(route_config.get("query_params", {}), route.query_params)
        _load_kv_dict(route_config.get("path_params", {}), route.path_params)

        body = route_config.get("body_payload", {})
        if body:
            content_type = body.get("content_type")
            if content_type:
                route.body_payload.content_type = content_type
                route.body_payload.text_body = body.get("text_body", "")
                for key, value in body.get("fields", {}).items():
                    route.body_payload.fields.append(
                        KeyValueItem(key=key, value=str(value) if not isinstance(value, str) else value)
                    )
            else:
                # JSON body was stored as a parsed object (not wrapped with content_type key)
                route.body_payload.content_type = "json"
                route.body_payload.text_body = json.dumps(body)

        # Load extractors
        for ext_config in route_config.get("extractors", []):
            route.extractors.append(
                ExtractorConfig(
                    source=ext_config.get("source", "body"),
                    rule=ext_config.get("rule", ""),
                    var_name=ext_config.get("var_name", ""),
                )
            )

        # Load injections
        for inj_config in route_config.get("injections", []):
            route.injections.append(
                InjectionConfig(
                    into=inj_config.get("into", "path"),
                    key=inj_config.get("key", ""),
                    var_name=inj_config.get("var_name", ""),
                )
            )

        # Load body params
        body_template = route_config.get("body_template", "")
        if body_template:
            route.body_payload.text_body = body_template
            route.body_payload.content_type = "json"
        for bp_config in route_config.get("body_params", []):
            values = bp_config.get("values", [])
            route.body_params.append(
                BodyParamConfig(
                    name=bp_config.get("name", ""),
                    values_str=", ".join(values),
                )
            )

        # Load validators
        for val_config in route_config.get("validators", []):
            route.validators.append(
                ValidatorConfig(
                    type=val_config.get("type", "exact"),
                    rule=val_config.get("rule", ""),
                )
            )

        return route

    def _apply_config_dict(self, config: dict) -> None:
        """Apply a parsed config dict to form state. Shared by repeat-run and paste-import."""
        self.test_name = config.get("name", "")
        self.target_url = config.get("target_url", "")
        self.active_tab = config.get("kind", "http")
        self.load_profile = config.get("load_profile", "smoke")
        self.load_mode = config.get("load_mode", "workers")

        load_shape = config.get("load_shape", {})
        self.load_value = str(load_shape.get("load_value", "10"))
        self.ramp_up_seconds = str(load_shape.get("ramp_up_seconds", "10"))
        self.duration_seconds = str(load_shape.get("duration_seconds", "60"))

        # Always reset warmup first so stale values don't carry over
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_rps = ""
        self.warmup_workers = ""
        warmup_duration = load_shape.get("warmup_duration_seconds", 0)
        if warmup_duration > 0:
            self.enable_warmup = True
            self.warmup_duration_seconds = str(warmup_duration)
            warmup_rps = load_shape.get("warmup_rps", 0)
            if warmup_rps > 0:
                self.warmup_rps = str(warmup_rps)
            warmup_workers = load_shape.get("warmup_workers", 0)
            if warmup_workers > 0:
                self.warmup_workers = str(warmup_workers)

        # Always reassign routes/scenarios so stale state from previous form is cleared
        if self.active_tab == "http":
            routes = config.get("routes", [])
            self.http_routes = [self._load_route_config(r) for r in routes] if routes else [default_route()]
            self.scenarios = []
            scenarios_data = config.get("scenarios", [])
            if scenarios_data:
                loaded_scenarios = []
                for sc in scenarios_data:
                    scenario_routes = [self._load_route_config(r) for r in sc.get("routes", [])]
                    loaded_scenarios.append(
                        ScenarioConfig(
                            scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                            label=sc.get("label", ""),
                            role=sc.get("role", "pre"),
                            order=sc.get("order", 0),
                            target_url=sc.get("target_url", ""),
                            test_name="",
                            http_routes=scenario_routes,
                        )
                    )
                self.scenarios = loaded_scenarios
        elif self.active_tab == "websocket":
            routes = config.get("routes", [])
            self.ws_routes = [self._load_ws_route_config(r) for r in routes] if routes else []
            self.scenarios = []
            scenarios_data = config.get("scenarios", [])
            if scenarios_data:
                loaded_scenarios = []
                for sc in scenarios_data:
                    scenario_routes = sc.get("routes", [])
                    is_ws_scenario = any(str(r.get("method", "")).upper() == "WS" for r in scenario_routes)
                    if is_ws_scenario:
                        loaded_scenarios.append(
                            ScenarioConfig(
                                scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                                label=sc.get("label", ""),
                                role=sc.get("role", "pre"),
                                order=sc.get("order", 0),
                                kind="websocket",
                                target_url=sc.get("target_url", ""),
                                test_name="",
                                ws_routes=[self._load_ws_route_config(r) for r in scenario_routes],
                                http_routes=[],
                            )
                        )
                    else:
                        loaded_scenarios.append(
                            ScenarioConfig(
                                scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                                label=sc.get("label", ""),
                                role=sc.get("role", "pre"),
                                order=sc.get("order", 0),
                                kind="http",
                                target_url=sc.get("target_url", ""),
                                test_name="",
                                http_routes=[self._load_route_config(r) for r in scenario_routes],
                                ws_routes=[],
                            )
                        )
                self.scenarios = loaded_scenarios
            ws_failure = config.get("ws_failure_percentage", 5)
            self.ws_failure_percentage = str(ws_failure)
        elif self.active_tab == "grpc":
            routes = config.get("routes", [])
            self.grpc_routes = [self._load_grpc_route_config(r) for r in routes] if routes else [default_grpc_route()]

        dataset_id = config.get("dataset_id", "")
        if dataset_id:
            self.on_select_dataset(dataset_id)
        else:
            self.selected_dataset_id = ""
            self.selected_dataset_name = ""
            self.selected_dataset_columns = []

    def _load_repeat_run(self, run_id: str) -> list:
        """Returns list of warning strings for resources that no longer exist."""
        warnings = []
        try:
            run_data = AnalyticsAPIClient.get_run(run_id)
            if not run_data:
                return warnings
            config_json = (
                run_data.get("config_json") if isinstance(run_data, dict) else getattr(run_data, "config_json", None)
            )
            project_iid = (
                run_data.get("project_iid") if isinstance(run_data, dict) else getattr(run_data, "project_iid", None)
            )
            service_iid = (
                run_data.get("service_iid") if isinstance(run_data, dict) else getattr(run_data, "service_iid", None)
            )
            if not config_json:
                return warnings
            config = json.loads(config_json)
            self._apply_config_dict(config)

            if project_iid:
                self.on_select_project(project_iid)
                if project_iid not in self.projects_list:
                    self.selected_project_iid = ""
                    warnings.append(f"Project '{project_iid}' no longer exists — project cleared.")

            if service_iid:
                if service_iid in self.services_list:
                    self.selected_service_iid = service_iid
                else:
                    warnings.append(f"Service '{service_iid}' no longer exists — service cleared.")

            dataset_id = config.get("dataset_id", "")
            if dataset_id and not self.selected_dataset_id:
                warnings.append("The dataset attached to this run no longer exists — dataset cleared.")

        except Exception:
            pass
        return warnings

    def prefill_from_scheduled_run(self, run_data: dict) -> None:
        try:
            self.is_editing_scheduled_run = True
            self.editing_sched_id = run_data.get("scheduled_run_id", "")
            self._load_projects()

            self.test_name = run_data.get("name", "")
            self.target_url = run_data.get("target_url", "")
            self.active_tab = run_data.get("kind", "http")
            self.load_profile = run_data.get("load_profile", "smoke")
            self.load_mode = run_data.get("load_mode", "workers")
            self.load_value = str(run_data.get("load_value", "10"))
            self.ramp_up_seconds = str(run_data.get("ramp_up_seconds", "10"))
            self.duration_seconds = str(run_data.get("duration_seconds", "60"))
            self.run_type = "scheduled"
            self.cron_expression = run_data.get("cron_expression", "")

            routes = run_data.get("routes", [])
            if routes and self.active_tab == "http":
                http_routes = []
                for route_config in routes:
                    route = self._load_route_config(route_config)
                    http_routes.append(route)
                self.http_routes = http_routes

            project_iid = run_data.get("project_iid", "")
            service_iid = run_data.get("service_iid", "")
            if project_iid:
                self.on_select_project(project_iid)
            if service_iid:
                self.selected_service_iid = service_iid
        except Exception:
            pass

    def open_paste_dialog(self):
        self.paste_dialog_open = True
        self.paste_payload_text = ""
        self.paste_payload_error = ""

    def close_paste_dialog(self):
        self.paste_dialog_open = False

    def import_from_paste(self):
        try:
            config = json.loads(self.paste_payload_text)
        except Exception:
            self.paste_payload_error = "Invalid JSON — check your paste and try again."
            return
        self._load_projects()
        self.load_datasets()
        self._apply_config_dict(config)

        warnings = []
        proj = config.get("project_iid", "")
        svc = config.get("service_iid", "")
        if proj:
            self.on_select_project(proj)
            if proj not in self.projects_list:
                self.selected_project_iid = ""
                warnings.append(f"Project '{proj}' no longer exists — project cleared.")
        if svc:
            if svc in self.services_list:
                self.selected_service_iid = svc
            else:
                warnings.append(f"Service '{svc}' no longer exists — service cleared.")
        dataset_id = config.get("dataset_id", "")
        if dataset_id and not self.selected_dataset_id:
            warnings.append("The dataset attached to this test no longer exists — dataset cleared.")

        self.paste_dialog_open = False
        self.paste_payload_error = ""
        yield rx.toast.success("Payload imported", duration=3000)
        for w in warnings:
            yield rx.toast.warning(w, duration=6000)

    # ── Internal helpers ───────────────────────────────────────────────────────

    def _parse_value(self, raw_value: str):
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
            if item.values and len(item.values) > 1:
                payload[key] = {"values": item.values, "strategy": item.strategy}
            else:
                payload[key] = item.values[0] if item.values else item.value
        return payload

    def _build_body_payload_for_request(self, body_config: BodyPayloadConfig, body_params: list | None = None) -> dict:
        if body_config.content_type == "none":
            return {}
        if body_config.content_type in ("json", "text", "raw", "binary"):
            # When body_params are set, backend handles template substitution — skip JSON parsing here
            if body_params:
                return {}
            # For JSON, parse text_body as JSON and return the object directly
            if body_config.content_type == "json" and body_config.text_body:
                try:
                    return json.loads(body_config.text_body)
                except (json.JSONDecodeError, ValueError):
                    # Silent failure for incomplete JSON (user still typing) — return empty dict
                    return {}
            # For text/raw, return as-is wrapped (backend will handle)
            return {"content_type": body_config.content_type, "text_body": body_config.text_body}
        if body_config.content_type in ("form-data", "urlencoded"):
            return {"content_type": body_config.content_type, "fields": self._items_to_dict(body_config.fields)}
        return {}
