"""Load test state - manages all load test creation flow state."""

import contextlib
import json
import logging
import uuid

from collections.abc import Generator
from copy import deepcopy

import reflex as rx

from ..core.api import (
    AnalyticsAPIClient,
    ProjectAPIClient,
    create_run_safe,
)
from ..core.services.project_service import get_projects
from ..core.services.scheduled_service import (
    create_scheduled_run,
    update_scheduled_run,
)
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
    GlobalHookConfig,
    GRPCRouteConfig,
    HTTPRouteConfig,
    InjectionConfig,
    KeyValueItem,
    ScenarioConfig,
    SubRunConfig,
    ValidatorConfig,
    WebSocketRouteConfig,
    default_grpc_route,
    default_kv_item,
    default_route,
    default_ws_route,
)
from ..shared.models.response import MutationResponse
from ..shared.utils import normalize_editor_config_kind
from ..shared.utils.load_test import SUPPORTED_EDITOR_KINDS
from ..shared.utils.url import parse_query_params
from ..shared.utils.validation import parse_positive_int
from .grpc_route_state import GrpcRouteState

logger = logging.getLogger(__name__)


class LoadTestState(GrpcRouteState):
    active_tab: str = "http"
    test_name: str = ""
    test_description: str = ""
    target_url: str = ""
    load_profile: str = "smoke"
    load_mode: str = "rps"
    load_value: str = LOAD_PROFILE_DEFAULTS["smoke"]["load_value"]
    max_concurrency: str = ""
    ramp_up_seconds: str = LOAD_PROFILE_DEFAULTS["smoke"]["ramp_up_seconds"]
    duration_seconds: str = LOAD_PROFILE_DEFAULTS["smoke"]["duration_seconds"]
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

    # --- Global hooks ---
    # One-shot setup/teardown executed once per entire test (not per-VU).
    # Only configurable when Main scenario is active; hidden for pre/post scenarios.
    global_pre_hook_enabled: bool = False
    global_pre_hook: GlobalHookConfig = GlobalHookConfig()
    global_post_hook_enabled: bool = False
    global_post_hook: GlobalHookConfig = GlobalHookConfig()

    def set_global_pre_hook_enabled(self, val: bool) -> None:
        self.global_pre_hook_enabled = val

    def set_global_post_hook_enabled(self, val: bool) -> None:
        self.global_post_hook_enabled = val

    def set_pre_hook_target_url(self, val: str) -> None:
        hook = self.global_pre_hook.model_copy()
        hook.target_url = val
        self.global_pre_hook = hook

    def set_pre_hook_timeout(self, val: str) -> None:
        hook = self.global_pre_hook.model_copy()
        hook.timeout_seconds = int(val or "0")
        self.global_pre_hook = hook

    def set_pre_hook_abort(self, val: bool) -> None:
        hook = self.global_pre_hook.model_copy()
        hook.abort_on_failure = val
        self.global_pre_hook = hook

    def set_post_hook_target_url(self, val: str) -> None:
        hook = self.global_post_hook.model_copy()
        hook.target_url = val
        self.global_post_hook = hook

    def set_post_hook_timeout(self, val: str) -> None:
        hook = self.global_post_hook.model_copy()
        hook.timeout_seconds = int(val or "0")
        self.global_post_hook = hook

    def set_post_hook_abort(self, val: bool) -> None:
        hook = self.global_post_hook.model_copy()
        hook.abort_on_failure = val
        self.global_post_hook = hook

    def set_hook_kind(self, is_pre: bool, kind: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.kind = kind
        # Ensure at least one route of the right type exists.
        match kind:
            case "websocket" if not hook.ws_routes:
                hook.ws_routes = [default_ws_route()]
            case "http" if not hook.http_routes:
                hook.http_routes = [default_route()]
            case "grpc" if not hook.grpc_routes:
                hook.grpc_routes = [default_grpc_route()]
        self._set_hook(is_pre, hook)

    # Pre-hook route CRUD
    def _get_hook(self, is_pre: bool) -> GlobalHookConfig:
        return self.global_pre_hook if is_pre else self.global_post_hook

    def _set_hook(self, is_pre: bool, hook: GlobalHookConfig) -> None:
        if is_pre:
            self.global_pre_hook = hook
        else:
            self.global_post_hook = hook

    def set_hook_retry_count(self, is_pre: bool, val: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.retry_count = int(val or "0")
        self._set_hook(is_pre, hook)

    def add_hook_route(self, is_pre: bool) -> None:
        hook = self._get_hook(is_pre).model_copy()
        match hook.kind:
            case "websocket":
                hook.ws_routes.append(default_ws_route())
            case "grpc":
                hook.grpc_routes.append(default_grpc_route())
            case _:
                hook.http_routes.append(default_route())
        self._set_hook(is_pre, hook)

    def remove_hook_route(self, is_pre: bool, idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        match hook.kind:
            case "websocket":
                if len(hook.ws_routes) > 1:
                    hook.ws_routes.pop(idx)
            case "grpc":
                if len(hook.grpc_routes) > 1:
                    hook.grpc_routes.pop(idx)
            case _:
                if len(hook.http_routes) > 1:
                    hook.http_routes.pop(idx)
        self._set_hook(is_pre, hook)

    def _update_hook_route(self, hook: GlobalHookConfig, idx: int, field: str, value: str) -> GlobalHookConfig:
        if hook.kind == "websocket":
            if 0 <= idx < len(hook.ws_routes):
                route = hook.ws_routes[idx]
                setattr(route, field, value)
            return hook
        elif hook.kind == "grpc":
            if 0 <= idx < len(hook.grpc_routes):
                route = hook.grpc_routes[idx]
                setattr(route, field, value)
            return hook
        else:
            if not (0 <= idx < len(hook.http_routes)):
                return hook
            route = hook.http_routes[idx]
            if field == "body_payload.text_body":
                route.body_payload.text_body = value
                route.body_payload.content_type = "json" if value.strip() else "none"
                route.body_payload.fields = []
                return hook
            setattr(route, field, value)
            return hook

    def update_hook_route(self, is_pre: bool, idx: int, field: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook = self._update_hook_route(hook, idx, field, value)
        self._set_hook(is_pre, hook)

    # Hook route item CRUD (headers, query_params, path_params)
    def _get_hook_routes(self, hook: GlobalHookConfig) -> list:
        match hook.kind:
            case "websocket":
                return hook.ws_routes
            case "grpc":
                return hook.grpc_routes
            case _:
                return hook.http_routes

    def add_hook_route_item(self, is_pre: bool, route_idx: int, collection: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        routes = self._get_hook_routes(hook)
        getattr(routes[route_idx], collection).append(default_kv_item())
        self._set_hook(is_pre, hook)

    def remove_hook_route_item(self, is_pre: bool, route_idx: int, collection: str, item_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        routes = self._get_hook_routes(hook)
        items = getattr(routes[route_idx], collection)
        if 0 <= item_idx < len(items):
            items.pop(item_idx)
        self._set_hook(is_pre, hook)

    def update_hook_route_item(
        self, is_pre: bool, route_idx: int, collection: str, item_idx: int, field: str, value: str
    ) -> None:
        hook = self._get_hook(is_pre).model_copy()
        routes = self._get_hook_routes(hook)
        setattr(getattr(routes[route_idx], collection)[item_idx], field, value)
        self._set_hook(is_pre, hook)

    # Hook body payload
    def set_hook_body_content_type(self, is_pre: bool, route_idx: int, val: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].body_payload.content_type = val
        self._set_hook(is_pre, hook)

    def set_hook_body_text(self, is_pre: bool, route_idx: int, val: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].body_payload.text_body = val
        self._set_hook(is_pre, hook)

    def add_hook_body_field(self, is_pre: bool, route_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].body_payload.fields.append(default_kv_item())
        self._set_hook(is_pre, hook)

    def remove_hook_body_field(self, is_pre: bool, route_idx: int, field_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        fields = hook.http_routes[route_idx].body_payload.fields
        if 0 <= field_idx < len(fields):
            fields.pop(field_idx)
        self._set_hook(is_pre, hook)

    def update_hook_body_field(self, is_pre: bool, route_idx: int, field_idx: int, field_name: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        setattr(hook.http_routes[route_idx].body_payload.fields[field_idx], field_name, value)
        self._set_hook(is_pre, hook)

    # Hook extractors
    def add_hook_extractor(self, is_pre: bool, route_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].extractors.append(ExtractorConfig())
        self._set_hook(is_pre, hook)

    def remove_hook_extractor(self, is_pre: bool, route_idx: int, idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        extractors = hook.http_routes[route_idx].extractors
        if 0 <= idx < len(extractors):
            extractors.pop(idx)
        self._set_hook(is_pre, hook)

    def update_hook_extractor(self, is_pre: bool, route_idx: int, idx: int, field: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        setattr(hook.http_routes[route_idx].extractors[idx], field, value)
        self._set_hook(is_pre, hook)

    # Hook injections
    def add_hook_injection(self, is_pre: bool, route_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].injections.append(InjectionConfig())
        self._set_hook(is_pre, hook)

    def remove_hook_injection(self, is_pre: bool, route_idx: int, idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        injections = hook.http_routes[route_idx].injections
        if 0 <= idx < len(injections):
            injections.pop(idx)
        self._set_hook(is_pre, hook)

    def update_hook_injection(self, is_pre: bool, route_idx: int, idx: int, field: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        setattr(hook.http_routes[route_idx].injections[idx], field, value)
        self._set_hook(is_pre, hook)

    # Hook dataset injections
    def add_hook_dataset_injection(self, is_pre: bool, route_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].dataset_injections.append(InjectionConfig())
        self._set_hook(is_pre, hook)

    def remove_hook_dataset_injection(self, is_pre: bool, route_idx: int, idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        items = hook.http_routes[route_idx].dataset_injections
        if 0 <= idx < len(items):
            items.pop(idx)
        self._set_hook(is_pre, hook)

    def update_hook_dataset_injection(self, is_pre: bool, route_idx: int, idx: int, field: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        setattr(hook.http_routes[route_idx].dataset_injections[idx], field, value)
        self._set_hook(is_pre, hook)

    # Hook validators
    def add_hook_validator(self, is_pre: bool, route_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].validators.append(ValidatorConfig())
        self._set_hook(is_pre, hook)

    def remove_hook_validator(self, is_pre: bool, route_idx: int, idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        validators = hook.http_routes[route_idx].validators
        if 0 <= idx < len(validators):
            validators.pop(idx)
        self._set_hook(is_pre, hook)

    def update_hook_validator(self, is_pre: bool, route_idx: int, idx: int, field: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        setattr(hook.http_routes[route_idx].validators[idx], field, value)
        self._set_hook(is_pre, hook)

    # Hook body params
    def add_hook_body_param(self, is_pre: bool, route_idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        hook.http_routes[route_idx].body_params.append(BodyParamConfig())
        self._set_hook(is_pre, hook)

    def remove_hook_body_param(self, is_pre: bool, route_idx: int, idx: int) -> None:
        hook = self._get_hook(is_pre).model_copy()
        params = hook.http_routes[route_idx].body_params
        if 0 <= idx < len(params):
            params.pop(idx)
        self._set_hook(is_pre, hook)

    def update_hook_body_param(self, is_pre: bool, route_idx: int, idx: int, field: str, value: str) -> None:
        hook = self._get_hook(is_pre).model_copy()
        setattr(hook.http_routes[route_idx].body_params[idx], field, value)
        self._set_hook(is_pre, hook)

    # --- Composite runs ---
    is_composite: bool = False
    sub_runs: list[SubRunConfig] = []
    active_sub_run_index: int = 0
    composite_raw_config: dict = {}
    composite_import_warning: str = ""

    # ── Composite sub-run sync ─────────────────────────────────────────────────

    def _sync_flat_to_sub_run(self) -> None:
        """Persist current flat form fields into the active sub_run."""
        if not self.is_composite or self.active_sub_run_index >= len(self.sub_runs):
            return
        sr = self.sub_runs[self.active_sub_run_index]
        sr.kind = self.active_tab
        sr.target_url = self.target_url
        sr.load_mode = self.load_mode
        sr.load_value = self.load_value
        sr.max_concurrency = self.max_concurrency
        sr.ramp_up_seconds = self.ramp_up_seconds
        sr.duration_seconds = self.duration_seconds
        sr.ws_failure_percentage = self.ws_failure_percentage
        sr.enable_warmup = self.enable_warmup
        sr.warmup_duration_seconds = self.warmup_duration_seconds
        sr.warmup_rps = self.warmup_rps
        sr.warmup_workers = self.warmup_workers
        match self.active_tab:
            case "websocket":
                sr.ws_routes = deepcopy(self.ws_routes)
            case "grpc":
                sr.grpc_routes = deepcopy(self.grpc_routes)
            case _:
                sr.http_routes = deepcopy(self.http_routes)
        sr.scenarios = deepcopy(self.scenarios)
        self.sub_runs[self.active_sub_run_index] = sr

    def _sync_sub_run_to_flat(self) -> None:
        """Load the active sub_run's fields into the flat form state."""
        if not self.is_composite or self.active_sub_run_index >= len(self.sub_runs):
            return
        sr = self.sub_runs[self.active_sub_run_index]
        self.active_tab = sr.kind if sr.kind in SUPPORTED_EDITOR_KINDS else "http"
        self.target_url = sr.target_url
        self.load_mode = sr.load_mode
        self.load_value = sr.load_value
        self.max_concurrency = sr.max_concurrency
        self.ramp_up_seconds = sr.ramp_up_seconds
        self.duration_seconds = sr.duration_seconds
        self.load_profile = "custom"
        self.ws_failure_percentage = sr.ws_failure_percentage
        self.enable_warmup = sr.enable_warmup
        self.warmup_duration_seconds = sr.warmup_duration_seconds
        self.warmup_rps = sr.warmup_rps
        self.warmup_workers = sr.warmup_workers
        match sr.kind:
            case "websocket":
                self.ws_routes = deepcopy(sr.ws_routes) if sr.ws_routes else [default_ws_route()]
            case "grpc":
                self.grpc_routes = deepcopy(sr.grpc_routes) if sr.grpc_routes else [default_grpc_route()]
            case _:
                self.http_routes = deepcopy(sr.http_routes) if sr.http_routes else [default_route()]
        self.scenarios = deepcopy(sr.scenarios) if sr.scenarios else []
        self.active_scenario_id = "main"

    def set_active_sub_run(self, index: int) -> None:
        """Switch to a different sub-run tab, persisting current edits first."""
        if index == self.active_sub_run_index:
            return
        if 0 <= index < len(self.sub_runs):
            self._sync_flat_to_sub_run()
            self.active_sub_run_index = index
            self._sync_sub_run_to_flat()

    def add_sub_run(self) -> None:
        """Append a new sub-run to the composite config."""
        new_sr = SubRunConfig(name=f"Sub-run {len(self.sub_runs) + 1}")
        self._sync_flat_to_sub_run()
        self.sub_runs.append(new_sr)
        self.active_sub_run_index = len(self.sub_runs) - 1
        self._sync_sub_run_to_flat()

    def remove_sub_run(self, index: int) -> None:
        """Remove a sub-run from the composite config."""
        if len(self.sub_runs) <= 1:
            return
        if 0 <= index < len(self.sub_runs):
            self._sync_flat_to_sub_run()
            self.sub_runs.pop(index)
            if self.active_sub_run_index >= len(self.sub_runs):
                self.active_sub_run_index = len(self.sub_runs) - 1
            self._sync_sub_run_to_flat()

    def move_sub_run(self, index: int, direction: int) -> None:
        """Reorder a sub-run by swapping it with a neighbour.

        direction is -1 to move left (earlier) or +1 to move right (later).
        The active tab follows the sub-run it was pointing at so the user keeps
        editing the same arm after a reorder.
        """
        target = index + direction
        if not (0 <= index < len(self.sub_runs)):
            return
        if not (0 <= target < len(self.sub_runs)):
            return
        self._sync_flat_to_sub_run()
        runs = list(self.sub_runs)
        runs[index], runs[target] = runs[target], runs[index]
        self.sub_runs = runs
        if self.active_sub_run_index == index:
            self.active_sub_run_index = target
        elif self.active_sub_run_index == target:
            self.active_sub_run_index = index
        self._sync_sub_run_to_flat()

    def update_sub_run_name(self, index: int, name: str) -> None:
        if 0 <= index < len(self.sub_runs):
            sr = self.sub_runs[index]
            sr.name = name
            self.sub_runs[index] = sr

    def update_sub_run_start_after(self, index: int, value: str) -> None:
        if 0 <= index < len(self.sub_runs):
            sr = self.sub_runs[index]
            with contextlib.suppress(ValueError):
                sr.start_after_seconds = int(value or "0")
            self.sub_runs[index] = sr

    # Convenience setters for the active sub-run (used as on_change handlers)
    def set_active_sub_run_name(self, value: str) -> None:
        self.update_sub_run_name(self.active_sub_run_index, value)

    def set_active_sub_run_start_after(self, value: str) -> None:
        self.update_sub_run_start_after(self.active_sub_run_index, value)

    def toggle_composite_mode(self, enabled: bool) -> None:
        """Enable or disable composite mode. Migrates current form state on enable."""
        if enabled and not self.is_composite:
            # Turn ON: capture current form as the first sub-run
            sr = SubRunConfig(
                name="Sub-run 1",
                kind=self.active_tab,
                target_url=self.target_url,
                load_mode=self.load_mode,
                load_value=self.load_value,
                max_concurrency=self.max_concurrency,
                ramp_up_seconds=self.ramp_up_seconds,
                duration_seconds=self.duration_seconds,
                ws_failure_percentage=self.ws_failure_percentage,
                enable_warmup=self.enable_warmup,
                warmup_duration_seconds=self.warmup_duration_seconds,
                warmup_rps=self.warmup_rps,
                warmup_workers=self.warmup_workers,
                ws_routes=deepcopy(self.ws_routes) if self.active_tab == "websocket" else [],
                grpc_routes=deepcopy(self.grpc_routes) if self.active_tab == "grpc" else [],
                http_routes=deepcopy(self.http_routes) if self.active_tab == "http" else [default_route()],
                scenarios=deepcopy(self.scenarios),
            )
            self.is_composite = True
            self.sub_runs = [sr]
            self.active_sub_run_index = 0
            self.composite_raw_config = {}
            self.composite_import_warning = ""
        elif not enabled and self.is_composite:
            # Turn OFF: restore first sub-run into flat fields
            if self.sub_runs:
                self._sync_flat_to_sub_run()  # save any pending edits
                sr = self.sub_runs[0]
                self.active_tab = sr.kind if sr.kind in SUPPORTED_EDITOR_KINDS else "http"
                self.target_url = sr.target_url
                self.load_mode = sr.load_mode
                self.load_value = sr.load_value
                self.max_concurrency = sr.max_concurrency
                self.ramp_up_seconds = sr.ramp_up_seconds
                self.duration_seconds = sr.duration_seconds
                self.load_profile = "custom"
                self.ws_failure_percentage = sr.ws_failure_percentage
                self.enable_warmup = sr.enable_warmup
                self.warmup_duration_seconds = sr.warmup_duration_seconds
                self.warmup_rps = sr.warmup_rps
                self.warmup_workers = sr.warmup_workers
                match sr.kind:
                    case "websocket":
                        self.ws_routes = deepcopy(sr.ws_routes) if sr.ws_routes else [default_ws_route()]
                    case "grpc":
                        self.grpc_routes = deepcopy(sr.grpc_routes) if sr.grpc_routes else [default_grpc_route()]
                    case _:
                        self.http_routes = deepcopy(sr.http_routes) if sr.http_routes else [default_route()]
                self.scenarios = deepcopy(sr.scenarios) if sr.scenarios else []
            self.is_composite = False
            self.sub_runs = []
            self.active_sub_run_index = 0
            self.composite_raw_config = {}
            self.composite_import_warning = ""
            self.active_scenario_id = "main"

    # Paste payload dialog
    paste_dialog_open: bool = False
    paste_payload_text: str = ""
    paste_payload_error: str = ""

    # ── Basic setters ──────────────────────────────────────────────────────────

    def set_active_tab(self, value: str) -> None:
        self.active_tab = value

    def set_test_name(self, value: str) -> None:
        self.test_name = value

    def set_test_description(self, value: str) -> None:
        # Enforce the backend limit (512 chars) client-side too.
        self.test_description = value[:512]

    def set_target_url(self, value: str) -> None:
        self.target_url = value

    def _mark_custom_profile(self) -> None:
        self.load_profile = "custom"

    def set_load_mode(self, value: str) -> None:
        self.load_mode = value

    def set_load_value(self, value: str) -> None:
        self.load_value = value
        self._mark_custom_profile()

    def set_max_concurrency(self, value: str) -> None:
        self.max_concurrency = value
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
            self.projects_list = [p.iid for p in projects]
        except Exception as e:
            logger.error(f"Failed to load projects for load test: {e}", exc_info=True)
            self.projects_list = []

    def on_mount_combined(self):
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""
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
                if project:
                    self.services_list = [s.iid for s in project.services]
                    if not self.services_list:
                        self.show_no_services_toast = True
            except Exception:
                logger.warning("failed to load services for project %s", iid, exc_info=True)
                self.services_list = []

    def on_select_service(self, iid: str) -> None:
        self.selected_service_iid = iid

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
                match value:
                    case "websocket" if not sc.ws_routes:
                        sc.ws_routes = [default_ws_route()]
                    case "http" if not sc.http_routes:
                        sc.http_routes = [default_route()]
                    case "grpc" if not sc.grpc_routes:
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

    def update_active_ws_route_bool(self, index: int, field: str, value: bool) -> None:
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

    def _reset_all(self) -> None:
        """Reset all form state to defaults (called after successful submission)."""
        self.active_tab = "http"
        self.test_name = ""
        self.test_description = ""
        self.target_url = ""
        self.is_composite = False
        self.composite_raw_config = {}
        self.composite_import_warning = ""
        self.sub_runs = []
        self.active_sub_run_index = 0
        self.set_load_profile("smoke")
        self.http_routes = [default_route()]
        self.ws_routes = [default_ws_route()]
        self.grpc_routes = [default_grpc_route()]
        self.scenarios = []
        self.active_scenario_id = "main"
        self.editing_scenario_id = ""
        self.editing_scenario_label = ""
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_rps = ""
        self.warmup_workers = ""
        self.max_concurrency = ""
        self.run_type = "single"
        self.cron_expression = ""
        self.cron_valid = True
        self.is_editing_scheduled_run = False
        self.editing_sched_id = ""
        self.global_pre_hook_enabled = False
        self.global_pre_hook = GlobalHookConfig()
        self.global_post_hook_enabled = False
        self.global_post_hook = GlobalHookConfig()
        self.selected_project_iid = ""
        self.selected_service_iid = ""
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""
        self.is_submitting = False
        self.paste_dialog_open = False
        self.paste_payload_text = ""
        self.paste_payload_error = ""

    def reset_http_form(self) -> None:
        self.test_name = ""
        self.test_description = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.http_routes = [default_route()]
        self.scenarios = []
        self.active_scenario_id = "main"
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_rps = ""
        self.warmup_workers = ""
        self.max_concurrency = ""
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    def reset_ws_form(self) -> None:
        self.test_name = ""
        self.test_description = ""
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
        self.max_concurrency = ""
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

    def reset_grpc_form(self) -> None:
        self.test_name = ""
        self.test_description = ""
        self.target_url = ""
        self.set_load_profile("smoke")
        self.grpc_routes = [default_grpc_route()]
        self.scenarios = []
        self.active_scenario_id = "main"
        self.enable_warmup = False
        self.warmup_duration_seconds = "0"
        self.warmup_rps = ""
        self.warmup_workers = ""
        self.max_concurrency = ""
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
                    body_payload = {}
                    if "{{" in route.body_payload.text_body:
                        body_template = route.body_payload.text_body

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
            # RPS mode is closed-loop: the worker pool, not the rate limiter,
            # decides whether the target RPS is reachable. Omitted => backend
            # auto-sizes one worker per unit of target RPS.
            "max_concurrency": (
                int(self.max_concurrency or "0") if self.load_mode == "rps" and self.max_concurrency else None
            ),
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
            "description": self.test_description,
            "kind": "http",
            "target_url": self.target_url,
            "load_profile": self.load_profile,
            "load_mode": self.load_mode,
            "load_shape": load_shape,
            "routes": main_routes,
            "scenarios": scenario_list,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
            "run_type": self.run_type,
        }

        # Global hooks
        if self.global_pre_hook_enabled:
            payload["global_pre_hook"] = self._build_global_hook_dict(self.global_pre_hook)
        if self.global_post_hook_enabled:
            payload["global_post_hook"] = self._build_global_hook_dict(self.global_post_hook)

        if self.run_type == "scheduled" and self.cron_expression:
            payload["cron_expression"] = self.cron_expression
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
                "method": route.method,
                "path": route.path,
                "headers": self._items_to_dict(route.headers),
                "query_params": self._items_to_dict(route.query_params),
                "body_payload": body_payload,
                "message_interval_ms": int(route.message_interval_ms or "0"),
                "read_timeout_ms": int(route.read_timeout_ms or "5000"),
                "timeout_ms": int(route.timeout_ms or "0"),
                "weight": int(route.weight or "100"),
                "rotate_on_reconnect": bool(route.rotate_on_reconnect),
                "hold_connection": bool(route.hold_connection),
                "close_code": int(route.close_code or "1000"),
                "close_reason": route.close_reason or "",
                "success_criteria": {
                    "expected_status_code": int(route.expected_status_code or "200"),
                    "p99_latency_ms": int(route.p99_latency_ms or "5000"),
                },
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
            # RPS mode is closed-loop: the worker pool, not the rate limiter,
            # decides whether the target RPS is reachable. Omitted => backend
            # auto-sizes one worker per unit of target RPS.
            "max_concurrency": (
                int(self.max_concurrency or "0") if self.load_mode == "rps" and self.max_concurrency else None
            ),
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
            "description": self.test_description,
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
        if self.global_pre_hook_enabled:
            payload["global_pre_hook"] = self._build_global_hook_dict(self.global_pre_hook)
        if self.global_post_hook_enabled:
            payload["global_post_hook"] = self._build_global_hook_dict(self.global_post_hook)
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
            # RPS mode is closed-loop: the worker pool, not the rate limiter,
            # decides whether the target RPS is reachable. Omitted => backend
            # auto-sizes one worker per unit of target RPS.
            "max_concurrency": (
                int(self.max_concurrency or "0") if self.load_mode == "rps" and self.max_concurrency else None
            ),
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

        result = {
            "name": self.test_name or "Untitled gRPC test",
            "description": self.test_description,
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
        if self.global_pre_hook_enabled:
            result["global_pre_hook"] = self._build_global_hook_dict(self.global_pre_hook)
        if self.global_post_hook_enabled:
            result["global_post_hook"] = self._build_global_hook_dict(self.global_post_hook)
        return result

    @rx.var
    def grpc_payload_preview(self) -> str:
        return json.dumps(self.grpc_payload, indent=2, ensure_ascii=True)

    @rx.var
    def composite_payload(self) -> dict:
        """Build the full composite payload from current sub_runs and global hooks."""
        if not self.sub_runs:
            return {
                "name": self.test_name or "Untitled composite test",
                "description": self.test_description,
                "kind": "composite",
                "sub_runs": [],
            }

        safe_active_index = self.active_sub_run_index if self.active_sub_run_index < len(self.sub_runs) else 0
        sub_runs_data = []
        for i, sr in enumerate(self.sub_runs):
            if i == safe_active_index:
                sub_runs_data.append(self._build_sub_run_dict_from_flat())
            else:
                sub_runs_data.append(self._build_sub_run_dict(sr))

        payload: dict = {
            "name": self.test_name or "Untitled composite test",
            "description": self.test_description,
            "kind": "composite",
            "sub_runs": sub_runs_data,
            "project_iid": self.selected_project_iid,
            "service_iid": self.selected_service_iid,
        }
        if self.run_type == "scheduled" and self.cron_expression:
            payload["cron_expression"] = self.cron_expression
        if self.selected_dataset_id:
            payload["dataset_id"] = self.selected_dataset_id
        if self.global_pre_hook_enabled:
            payload["global_pre_hook"] = self._build_global_hook_dict(self.global_pre_hook)
        if self.global_post_hook_enabled:
            payload["global_post_hook"] = self._build_global_hook_dict(self.global_post_hook)
        return payload

    @rx.var
    def composite_payload_preview(self) -> str:
        return json.dumps(self.composite_payload, indent=2, ensure_ascii=True)

    @rx.var
    def sub_run_counter_label(self) -> str:
        """Return 'Sub-run 2 / 3' style label for the active sub-run position."""
        total = len(self.sub_runs)
        if total == 0:
            return "Sub-run — / —"
        return f"Sub-run {self.active_sub_run_index + 1} / {total}"

    @rx.var
    def composite_sub_runs_count_label(self) -> str:
        """Return '3 sub-runs' style label."""
        total = len(self.sub_runs)
        return f"{total} sub-run" if total == 1 else f"{total} sub-runs"

    @rx.var
    def test_description_counter(self) -> str:
        """Return 'N / 512' style character counter for the description field."""
        return f"{len(self.test_description)} / 512"

    @rx.var
    def timeline_segments(self) -> list[dict]:
        """Pre-computed timeline data: name, kind, dur, offset for each sub_run.

        Returns plain Python dicts (no Var proxies) safe for rendering.
        """
        segments: list[dict] = []
        for i, sr in enumerate(self.sub_runs):
            try:
                dur = max(int(sr.duration_seconds or "60"), 1)
            except (ValueError, TypeError):
                dur = 60
            try:
                offset = int(sr.start_after_seconds or 0)
            except (ValueError, TypeError):
                offset = 0
            segments.append(
                {
                    "index": i,
                    "name": sr.name or f"Sub-run {i + 1}",
                    "kind": sr.kind,
                    "duration": dur,
                    "offset": offset,
                    "width_pct": max(dur / 6, 8),
                    "offset_pct": min(offset / 6, 50),
                }
            )
        return segments

    def _build_sub_run_dict_from_flat(self) -> dict:
        """Build a sub_run dict from the current flat form fields (active sub-run)."""
        idx = self.active_sub_run_index
        safe_idx = idx if idx < len(self.sub_runs) else 0
        sr_stored = self.sub_runs[safe_idx] if safe_idx < len(self.sub_runs) else None

        load_shape = {
            "load_value": int(self.load_value or "0"),
            "ramp_up_seconds": int(self.ramp_up_seconds or "0"),
            "duration_seconds": int(self.duration_seconds or "0"),
        }
        if self.load_mode == "rps" and self.max_concurrency:
            load_shape["max_concurrency"] = int(self.max_concurrency or "0")
        # Warmup fields (only included when enabled)
        if self.enable_warmup:
            wds = int(self.warmup_duration_seconds or "0")
            if wds > 0:
                load_shape["warmup_duration_seconds"] = wds
            if self.warmup_mode == "rps" and self.warmup_rps:
                load_shape["warmup_rps"] = int(self.warmup_rps or "0")
            elif self.warmup_mode == "workers" and self.warmup_workers:
                load_shape["warmup_workers"] = int(self.warmup_workers or "0")

        sr_dict: dict = {
            "name": sr_stored.name if sr_stored else "",
            "kind": self.active_tab,
            "target_url": self.target_url,
            "load_mode": self.load_mode,
            "load_shape": load_shape,
            "start_after_seconds": sr_stored.start_after_seconds if sr_stored else 0,
        }
        # ws_failure_percentage for WebSocket sub-runs
        ws_fail = int(self.ws_failure_percentage or "5")
        if ws_fail != 5:
            sr_dict["ws_failure_percentage"] = ws_fail

        match self.active_tab:
            case "websocket":
                sr_dict["routes"] = self._build_ws_route_dicts(self.ws_routes)
            case "grpc":
                sr_dict["routes"] = self._build_grpc_route_dicts(self.grpc_routes)
            case _:
                sr_dict["routes"] = self._build_route_dicts(self.http_routes)

        scenario_list = []
        for sc in self.scenarios:
            scenario_entry = {
                "role": sc.role,
                "label": sc.label,
                "order": sc.order,
                "target_url": sc.target_url,
            }
            if sc.kind == "websocket":
                scenario_entry["routes"] = self._build_ws_route_dicts(sc.ws_routes)
            elif sc.kind == "grpc":
                scenario_entry["routes"] = self._build_grpc_route_dicts(sc.grpc_routes)
            else:
                scenario_entry["routes"] = self._build_route_dicts(sc.http_routes)
            scenario_list.append(scenario_entry)
        if scenario_list:
            sr_dict["scenarios"] = scenario_list

        return sr_dict

    def _build_sub_run_dict(self, sr: SubRunConfig) -> dict:
        """Build a sub_run dict from a stored SubRunConfig (non-active sub-runs)."""
        load_shape = {
            "load_value": int(sr.load_value or "0"),
            "ramp_up_seconds": int(sr.ramp_up_seconds or "0"),
            "duration_seconds": int(sr.duration_seconds or "0"),
        }
        if sr.load_mode == "rps" and sr.max_concurrency:
            load_shape["max_concurrency"] = int(sr.max_concurrency or "0")
        # Warmup fields (only included when enabled on the stored sub-run)
        if sr.enable_warmup:
            wds = int(sr.warmup_duration_seconds or "0")
            if wds > 0:
                load_shape["warmup_duration_seconds"] = wds
            if sr.warmup_rps:
                load_shape["warmup_rps"] = int(sr.warmup_rps or "0")
            if sr.warmup_workers:
                load_shape["warmup_workers"] = int(sr.warmup_workers or "0")

        sr_dict: dict = {
            "name": sr.name,
            "kind": sr.kind,
            "target_url": sr.target_url,
            "load_mode": sr.load_mode,
            "load_shape": load_shape,
            "start_after_seconds": sr.start_after_seconds,
        }
        # ws_failure_percentage for WebSocket sub-runs (omit if default 5)
        ws_fail = int(sr.ws_failure_percentage or "5")
        if ws_fail != 5:
            sr_dict["ws_failure_percentage"] = ws_fail

        match sr.kind:
            case "websocket":
                sr_dict["routes"] = self._build_ws_route_dicts(sr.ws_routes)
            case "grpc":
                sr_dict["routes"] = self._build_grpc_route_dicts(sr.grpc_routes)
            case _:
                sr_dict["routes"] = self._build_route_dicts(sr.http_routes)

        scenario_list = []
        for sc in sr.scenarios:
            scenario_entry = {
                "role": sc.role,
                "label": sc.label,
                "order": sc.order,
                "target_url": sc.target_url,
            }
            if sc.kind == "websocket":
                scenario_entry["routes"] = self._build_ws_route_dicts(sc.ws_routes)
            elif sc.kind == "grpc":
                scenario_entry["routes"] = self._build_grpc_route_dicts(sc.grpc_routes)
            else:
                scenario_entry["routes"] = self._build_route_dicts(sc.http_routes)
            scenario_list.append(scenario_entry)
        if scenario_list:
            sr_dict["scenarios"] = scenario_list

        return sr_dict

    @rx.var
    def can_submit(self) -> bool:
        """Unified submit-eligibility check: composite-aware."""
        if self.is_composite:
            return self.can_submit_composite
        match self.active_tab:
            case "websocket":
                return self.can_submit_ws
            case "grpc":
                return self.can_submit_grpc
            case _:
                return self.can_submit_http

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

    @rx.var
    def can_submit_composite(self) -> bool:
        """Check if all sub-runs in a composite config are valid for submission."""
        if not self.is_composite:
            return False
        if not self.sub_runs:
            return False
        if not self.selected_project_iid or not self.selected_service_iid:
            return False
        for i, sr in enumerate(self.sub_runs):
            # Use flat fields for the active sub-run (live edits), stored data for others
            if i == self.active_sub_run_index:
                target = self.target_url
                lv = self.load_value
                dur = self.duration_seconds
                kind = self.active_tab
                routes = (
                    self.ws_routes if kind == "websocket" else self.grpc_routes if kind == "grpc" else self.http_routes
                )
            else:
                target = sr.target_url
                lv = sr.load_value
                dur = sr.duration_seconds
                kind = sr.kind
                routes = sr.ws_routes if kind == "websocket" else sr.grpc_routes if kind == "grpc" else sr.http_routes
            if not target.strip():
                return False
            if not lv.strip() or int(lv or "0") <= 0:
                return False
            if not dur.strip() or int(dur or "0") <= 0:
                return False
            # Validate routes per kind
            match kind:
                case "websocket":
                    if not routes:
                        return False
                    if not all(r.path.strip() for r in routes):
                        return False
                case "grpc":
                    if not routes:
                        return False
                    if not all(r.path.strip().startswith("/") for r in routes):
                        return False
                case _:
                    if not routes:
                        return False
                    for r in routes:
                        if not r.path.strip():
                            return False
                        if not r.expected_status_code.strip():
                            return False
                        if not r.p99_latency_ms.strip():
                            return False
        return True

    def _validate_composite_sub_runs(self) -> list[str]:
        """Validate all sub-runs in a composite config. Returns list of error messages."""
        errors: list[str] = []
        for i, sr in enumerate(self.sub_runs):
            prefix = f"Sub-run '{sr.name or f'#{i + 1}'}'"
            # Use flat fields for the active sub-run (live edits), stored data for others
            if i == self.active_sub_run_index:
                lv = self.load_value
                ramp = self.ramp_up_seconds
                dur = self.duration_seconds
                ew = self.enable_warmup
                wds = self.warmup_duration_seconds
                kind = self.active_tab
                routes = (
                    self.ws_routes if kind == "websocket" else self.grpc_routes if kind == "grpc" else self.http_routes
                )
            else:
                lv = sr.load_value
                ramp = sr.ramp_up_seconds
                dur = sr.duration_seconds
                ew = sr.enable_warmup
                wds = sr.warmup_duration_seconds
                kind = sr.kind
                routes = sr.ws_routes if kind == "websocket" else sr.grpc_routes if kind == "grpc" else sr.http_routes
            # Validate load_shape
            err = parse_positive_int(lv or "", f"{prefix}: Workers / Target RPS", 1)
            if err:
                errors.append(err)
            err = parse_positive_int(ramp or "0", f"{prefix}: Ramp-Up Seconds", 0)
            if err:
                errors.append(err)
            err = parse_positive_int(dur or "", f"{prefix}: Duration Seconds", 1)
            if err:
                errors.append(err)
            if ew:
                err = parse_positive_int(wds or "", f"{prefix}: Warmup Duration", 1)
                if err:
                    errors.append(err)
            # Validate routes
            match kind:
                case "websocket":
                    rt_label = "WS Route"
                case "grpc":
                    rt_label = "gRPC Route"
                case _:
                    rt_label = "Route"
            for j, route in enumerate(routes):
                label = f"{prefix}: {rt_label} {j + 1}"
                err = parse_positive_int(route.weight or "", f"{label}: Weight", 1)
                if err:
                    errors.append(err)
                err = parse_positive_int(route.p99_latency_ms or "", f"{label}: P99 Max RT", 1)
                if err:
                    errors.append(err)
                err = parse_positive_int(route.timeout_ms or "0", f"{label}: Request Timeout", 0)
                if err:
                    errors.append(err)
                if kind == "websocket":
                    err = parse_positive_int(route.read_timeout_ms or "0", f"{label}: Read Timeout", 0)
                    if err:
                        errors.append(err)
        return errors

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
        if self.active_tab == "websocket":
            routes = self.ws_routes
            route_type = "WS Route"
        elif self.active_tab == "grpc":
            routes = self.grpc_routes
            route_type = "gRPC Route"
        else:
            routes = self.http_routes
            route_type = "Route"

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

    def submit_http_test(self) -> Generator:
        self.is_submitting = True
        self.submission_error = False
        self.submission_message = ""
        self.last_response = ""

        # Validate numeric fields before sending
        field_errors = self._validate_numeric_fields()
        if field_errors:
            self.submission_error = True
            for msg in field_errors:
                yield rx.toast.error(msg, duration=5000)
            self.is_submitting = False
            return

        # For composite runs, validate ALL sub-runs (not just the active one)
        if self.is_composite:
            composite_errors = self._validate_composite_sub_runs()
            if composite_errors:
                self.submission_error = True
                for msg in composite_errors:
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
        if self.is_composite:
            # Sync any pending edits from flat fields, then build composite payload
            self._sync_flat_to_sub_run()
            payload = deepcopy(self.composite_payload)
        else:
            match self.active_tab:
                case "websocket":
                    payload = deepcopy(self.ws_payload)
                case "grpc":
                    payload = deepcopy(self.grpc_payload)
                case _:
                    payload = deepcopy(self.http_payload)

        payload["run_type"] = self.run_type
        if self.run_type == "scheduled":
            payload["cron_expression"] = self.cron_expression

        if self.run_type == "scheduled":
            response = self._create_scheduled_run(payload)
            scheduled_run_id = (response.data or {}).get("scheduled_run_id")
            if response.ok and scheduled_run_id:
                self._reset_all()
                yield rx.redirect("/scheduled-runs")
                return
            else:
                error = response.error or "Unknown error"
                if "already exists" in error:
                    self.submission_message = (
                        "A scheduled run already exists for this service with this cron expression."
                    )
                else:
                    self.submission_message = f"Scheduled run creation failed: {error}"
                self.is_submitting = False
                self.submission_error = True
                self.last_response = json.dumps(response.data or {}, indent=2, ensure_ascii=True)
        else:
            response = MutationResponse.model_validate(create_run_safe(payload))
            run_id = (response.data or {}).get("run_id")
            if response.ok and run_id:
                self._reset_all()
                yield rx.redirect(f"/analytics/run?run_id={run_id}")
                return
            else:
                error = response.error or "Unknown error"
                self.submission_message = f"Run request failed: {error}"
                self.is_submitting = False
                self.submission_error = True
                self.last_response = json.dumps(response.data or {}, indent=2, ensure_ascii=True)
                yield rx.toast.error(f"Run failed: {error}", duration=6000)

    def _create_scheduled_run(self, payload: dict) -> MutationResponse:
        try:
            return create_scheduled_run(payload)
        except Exception as e:
            return MutationResponse(ok=False, error=str(e))

    def submit_scheduled_run_edit(self) -> Generator:
        if not self.editing_sched_id:
            self.submission_error = True
            self.submission_message = "No scheduled run ID — cannot save."
            return

        field_errors = self._validate_numeric_fields()
        if field_errors:
            self.submission_error = True
            for msg in field_errors:
                yield rx.toast.error(msg, duration=5000)
            return

        # For composite runs, validate ALL sub-runs
        if self.is_composite:
            composite_errors = self._validate_composite_sub_runs()
            if composite_errors:
                self.submission_error = True
                for msg in composite_errors:
                    yield rx.toast.error(msg, duration=5000)
                return

        if not self.cron_expression.strip():
            self.submission_error = True
            self.submission_message = "Cron expression is required for scheduled runs."
            return
        if not self.cron_valid:
            self.submission_error = True
            self.submission_message = "Cron expression is invalid. Use 5 space-separated fields."
            return

        # Use the full payload builder (includes scenarios, routes, all fields)
        if self.is_composite:
            self._sync_flat_to_sub_run()
            payload = deepcopy(self.composite_payload)
        else:
            match self.active_tab:
                case "websocket":
                    payload = deepcopy(self.ws_payload)
                case "grpc":
                    payload = deepcopy(self.grpc_payload)
                case _:
                    payload = deepcopy(self.http_payload)

        payload["cron_expression"] = self.cron_expression

        try:
            response = update_scheduled_run(self.editing_sched_id, payload)
            if response.ok:
                sched_id = self.editing_sched_id
                self.is_editing_scheduled_run = False
                self.editing_sched_id = ""
                yield rx.redirect(f"/scheduled-runs/scheduled-run?sched_id={sched_id}")
            else:
                self.submission_error = True
                self.submission_message = response.error or "Failed to save changes"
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
            logger.debug("on_mount_prefill: failed to parse URL params", exc_info=True)
        return []

    def _load_ws_route_config(self, route_config: dict) -> WebSocketRouteConfig:
        """Deserialize a route config dict into WebSocketRouteConfig."""
        body_payload = route_config.get("body_payload", {})
        route = WebSocketRouteConfig(
            method=route_config.get("method", "GET"),
            path=route_config.get("path", "/ws"),
            message_payload=body_payload.get("text_body", ""),
            message_interval_ms=str(route_config.get("message_interval_ms", "0")),
            read_timeout_ms=str(route_config.get("read_timeout_ms", "5000")),
            timeout_ms=str(route_config.get("timeout_ms", "0")),
            weight=str(route_config.get("weight", "100")),
            expected_status_code=str(route_config.get("success_criteria", {}).get("expected_status_code", "200")),
            p99_latency_ms=str(route_config.get("success_criteria", {}).get("p99_latency_ms", "5000")),
            rotate_on_reconnect=bool(route_config.get("rotate_on_reconnect", False)),
            hold_connection=bool(route_config.get("hold_connection", False)),
            close_code=str(route_config.get("close_code", 1000)),
            close_reason=str(route_config.get("close_reason", "")),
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
                route.query_params.append(
                    KeyValueItem(key=key, value=str(value) if not isinstance(value, str) else value)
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
            injection = InjectionConfig(
                into=inj_config.get("into", "path"),
                key=inj_config.get("key", ""),
                var_name=inj_config.get("var_name", ""),
            )
            if injection.var_name in self.selected_dataset_columns:
                route.dataset_injections.append(injection)
            else:
                route.injections.append(injection)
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
            injection = InjectionConfig(
                into=inj_config.get("into", "path"),
                key=inj_config.get("key", ""),
                var_name=inj_config.get("var_name", ""),
            )
            if injection.var_name in self.selected_dataset_columns:
                route.dataset_injections.append(injection)
            else:
                route.injections.append(injection)
        return route

    def _load_global_hook_config(self, hook_config: dict | None) -> GlobalHookConfig:
        """Deserialize a stored global hook config into form state."""
        if not isinstance(hook_config, dict):
            return GlobalHookConfig()

        kind = hook_config.get("kind", "http")
        routes = hook_config.get("routes", [])

        if kind == "websocket":
            loaded_ws = [self._load_ws_route_config(r) for r in routes] if routes else [default_ws_route()]
            return GlobalHookConfig(
                target_url=hook_config.get("target_url", ""),
                timeout_seconds=int(hook_config.get("timeout_seconds", 30) or 30),
                retry_count=int(hook_config.get("retry_count", 0) or 0),
                abort_on_failure=bool(hook_config.get("abort_on_failure", True)),
                kind=kind,
                ws_routes=loaded_ws,
                http_routes=[],
            )
        elif kind == "grpc":
            loaded_grpc = [self._load_grpc_route_config(r) for r in routes] if routes else [default_grpc_route()]
            return GlobalHookConfig(
                target_url=hook_config.get("target_url", ""),
                timeout_seconds=int(hook_config.get("timeout_seconds", 30) or 30),
                retry_count=int(hook_config.get("retry_count", 0) or 0),
                abort_on_failure=bool(hook_config.get("abort_on_failure", True)),
                kind=kind,
                grpc_routes=loaded_grpc,
                http_routes=[],
            )
        else:
            loaded_routes = [self._load_route_config(route) for route in routes] if routes else [default_route()]
            return GlobalHookConfig(
                target_url=hook_config.get("target_url", ""),
                timeout_seconds=int(hook_config.get("timeout_seconds", 30) or 30),
                retry_count=int(hook_config.get("retry_count", 0) or 0),
                abort_on_failure=bool(hook_config.get("abort_on_failure", True)),
                kind=kind,
                http_routes=loaded_routes,
            )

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
                elif isinstance(value, dict) and value.get("from") == "pre_hook":
                    target_list.append(
                        KeyValueItem(
                            key=key,
                            from_pre_hook=True,
                            pre_hook_var_name=value.get("var_name", ""),
                            strategy=value.get("strategy", "single"),
                        )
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
        config, import_warning = normalize_editor_config_kind(config)

        # Detect composite: populate sub_runs list and show the first sub-run in the form.
        raw_kind = str(config.get("kind", "http") or "http").strip().lower()
        if raw_kind == "composite":
            self.is_composite = True
            self.composite_raw_config = dict(config)
            self.composite_raw_config.pop("_preview_kind", None)
            self.composite_import_warning = import_warning

            # Parse every sub_run into SubRunConfig models
            raw_sub_runs = config.get("sub_runs", [])
            parsed_sub_runs: list[SubRunConfig] = []
            if isinstance(raw_sub_runs, list):
                for sr in raw_sub_runs:
                    if not isinstance(sr, dict):
                        continue
                    sr_kind = str(sr.get("kind", "http") or "http").strip().lower()
                    load_shape = sr.get("load_shape", {})
                    wds = load_shape.get("warmup_duration_seconds", 0)
                    parsed = SubRunConfig(
                        name=sr.get("name", ""),
                        kind=sr_kind if sr_kind in SUPPORTED_EDITOR_KINDS else "http",
                        target_url=sr.get("target_url", ""),
                        load_mode=sr.get("load_mode", "workers"),
                        load_value=str(load_shape.get("load_value", "10")),
                        max_concurrency=(
                            str(load_shape.get("max_concurrency", "")) if load_shape.get("max_concurrency") else ""
                        ),
                        ramp_up_seconds=str(load_shape.get("ramp_up_seconds", "10")),
                        duration_seconds=str(load_shape.get("duration_seconds", "60")),
                        start_after_seconds=int(sr.get("start_after_seconds", 0)),
                        ws_failure_percentage=str(sr.get("ws_failure_percentage", "5")),
                        enable_warmup=bool(wds and int(wds) > 0),
                        warmup_duration_seconds=str(wds) if wds else "0",
                        warmup_rps=str(load_shape.get("warmup_rps", "")),
                        warmup_workers=str(load_shape.get("warmup_workers", "")),
                    )
                    # Parse routes
                    routes = sr.get("routes", [])
                    match parsed.kind:
                        case "websocket":
                            parsed.ws_routes = (
                                [self._load_ws_route_config(r) for r in routes] if routes else [default_ws_route()]
                            )
                        case "grpc":
                            parsed.grpc_routes = (
                                [self._load_grpc_route_config(r) for r in routes] if routes else [default_grpc_route()]
                            )
                        case _:
                            parsed.http_routes = (
                                [self._load_route_config(r) for r in routes] if routes else [default_route()]
                            )
                    # Parse sub-run scenarios
                    sr_scenarios = sr.get("scenarios", [])
                    if sr_scenarios:
                        loaded_scenarios = []
                        for sc in sr_scenarios:
                            sc_routes_raw = sc.get("routes", [])
                            if parsed.kind == "websocket":
                                sc_routes = [self._load_ws_route_config(r) for r in sc_routes_raw]
                                loaded_scenarios.append(
                                    ScenarioConfig(
                                        scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                                        label=sc.get("label", ""),
                                        role=sc.get("role", "pre"),
                                        order=sc.get("order", 0),
                                        kind="websocket",
                                        target_url=sc.get("target_url", ""),
                                        ws_routes=sc_routes,
                                    )
                                )
                            elif parsed.kind == "grpc":
                                sc_routes = [self._load_grpc_route_config(r) for r in sc_routes_raw]
                                loaded_scenarios.append(
                                    ScenarioConfig(
                                        scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                                        label=sc.get("label", ""),
                                        role=sc.get("role", "pre"),
                                        order=sc.get("order", 0),
                                        kind="grpc",
                                        target_url=sc.get("target_url", ""),
                                        grpc_routes=sc_routes,
                                    )
                                )
                            else:
                                sc_routes = [self._load_route_config(r) for r in sc_routes_raw]
                                loaded_scenarios.append(
                                    ScenarioConfig(
                                        scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                                        label=sc.get("label", ""),
                                        role=sc.get("role", "pre"),
                                        order=sc.get("order", 0),
                                        kind="http",
                                        target_url=sc.get("target_url", ""),
                                        http_routes=sc_routes,
                                    )
                                )
                        parsed.scenarios = loaded_scenarios
                    parsed_sub_runs.append(parsed)
            self.sub_runs = parsed_sub_runs if parsed_sub_runs else [SubRunConfig(name="Sub-run 1")]
            self.active_sub_run_index = 0

            # Load the first sub-run into flat fields for editing
            self._sync_sub_run_to_flat()

            # Top-level fields (not per-sub-run)
            self.test_name = config.get("name", "")
            # Imported configs may carry null or over-long descriptions — keep
            # the same 512-char invariant as the create form.
            self.test_description = str(config.get("description") or "")[:512]
            self.run_type = config.get("run_type", "single")
            self.cron_expression = config.get("cron_expression", "")
            cron_fields = self.cron_expression.strip().split()
            self.cron_valid = len(cron_fields) == 5 or self.cron_expression.strip() == ""

            self.global_pre_hook_enabled = False
            self.global_pre_hook = GlobalHookConfig()
            if config.get("global_pre_hook"):
                self.global_pre_hook_enabled = True
                self.global_pre_hook = self._load_global_hook_config(config.get("global_pre_hook"))

            self.global_post_hook_enabled = False
            self.global_post_hook = GlobalHookConfig()
            if config.get("global_post_hook"):
                self.global_post_hook_enabled = True
                self.global_post_hook = self._load_global_hook_config(config.get("global_post_hook"))

            if import_warning:
                self.submission_error = False
                self.submission_message = import_warning

            # Dataset — needs explicit handling since we skip the non-composite path
            dataset_id = config.get("dataset_id", "")
            if dataset_id:
                self.on_select_dataset(dataset_id)
            else:
                self.selected_dataset_id = ""
                self.selected_dataset_name = ""
                self.selected_dataset_columns = []

            return  # skip the rest — flat fields already loaded via _sync_sub_run_to_flat
        else:
            self.is_composite = False
            self.composite_raw_config = {}
            self.composite_import_warning = ""

        self.test_name = config.get("name", "")
        # Imported configs may carry null or over-long descriptions — keep
        # the same 512-char invariant as the create form.
        self.test_description = str(config.get("description") or "")[:512]
        self.target_url = config.get("target_url", "")
        self.active_tab = config.get("kind", "http")
        self.load_profile = config.get("load_profile", "smoke")
        self.load_mode = config.get("load_mode", "workers")
        self.run_type = config.get("run_type", "single")
        self.cron_expression = config.get("cron_expression", "")
        cron_fields = self.cron_expression.strip().split()
        self.cron_valid = len(cron_fields) == 5 or self.cron_expression.strip() == ""

        self.global_pre_hook_enabled = False
        self.global_pre_hook = GlobalHookConfig()
        if config.get("global_pre_hook"):
            self.global_pre_hook_enabled = True
            self.global_pre_hook = self._load_global_hook_config(config.get("global_pre_hook"))

        self.global_post_hook_enabled = False
        self.global_post_hook = GlobalHookConfig()
        if config.get("global_post_hook"):
            self.global_post_hook_enabled = True
            self.global_post_hook = self._load_global_hook_config(config.get("global_post_hook"))

        if import_warning:
            self.submission_error = False
            self.submission_message = import_warning

        load_shape = config.get("load_shape", {})
        self.load_value = str(load_shape.get("load_value", "10"))
        self.max_concurrency = str(load_shape.get("max_concurrency", "")) if load_shape.get("max_concurrency") else ""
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
        match self.active_tab:
            case "http":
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
            case "websocket":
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
            case "grpc":
                routes = config.get("routes", [])
                self.grpc_routes = (
                    [self._load_grpc_route_config(r) for r in routes] if routes else [default_grpc_route()]
                )
                self.scenarios = []
                scenarios_data = config.get("scenarios", [])
                if scenarios_data:
                    loaded_scenarios = []
                    for sc in scenarios_data:
                        scenario_routes = sc.get("routes", [])
                        is_grpc_scenario = any(str(r.get("encoding", "") or "").strip() for r in scenario_routes)
                        if is_grpc_scenario:
                            loaded_scenarios.append(
                                ScenarioConfig(
                                    scenario_id=f"{sc.get('role', 'pre')}_{len(loaded_scenarios)}",
                                    label=sc.get("label", ""),
                                    role=sc.get("role", "pre"),
                                    order=sc.get("order", 0),
                                    kind="grpc",
                                    target_url=sc.get("target_url", ""),
                                    test_name="",
                                    grpc_routes=[self._load_grpc_route_config(r) for r in scenario_routes],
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
                                    grpc_routes=[],
                                )
                            )
                    self.scenarios = loaded_scenarios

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
            config_json = run_data.config_json
            project_iid = run_data.project_iid
            service_iid = run_data.service_iid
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
            logger.warning("_check_prefill_warnings failed", exc_info=True)
        return warnings

    def prefill_from_scheduled_run(self, run_data: dict) -> None:
        try:
            self.is_editing_scheduled_run = True
            self.editing_sched_id = run_data.get("scheduled_run_id", "")
            self._load_projects()

            dataset_id = run_data.get("dataset_id", "")
            if dataset_id:
                self.on_select_dataset(dataset_id)

            load_shape = run_data.get("load_shape") or {
                "load_value": run_data.get("load_value", 10),
                "ramp_up_seconds": run_data.get("ramp_up_seconds", 10),
                "duration_seconds": run_data.get("duration_seconds", 60),
            }

            # Build a config dict in _apply_config_dict format so routes,
            # scenarios, warmup and all other fields are loaded correctly.
            config = {
                "name": run_data.get("name", ""),
                "description": run_data.get("description", ""),
                "kind": run_data.get("kind", "http"),
                "target_url": run_data.get("target_url", ""),
                "load_profile": run_data.get("load_profile", "smoke"),
                "load_mode": run_data.get("load_mode", "workers"),
                "run_type": "scheduled",
                "cron_expression": run_data.get("cron_expression", ""),
                "load_shape": load_shape,
                "routes": run_data.get("routes", []),
                "scenarios": run_data.get("scenarios", []),
                "global_pre_hook": run_data.get("global_pre_hook", {}),
                "global_post_hook": run_data.get("global_post_hook", {}),
                "ws_failure_percentage": run_data.get("ws_failure_percentage", 5),
                "sub_runs": run_data.get("sub_runs", []),
                "dataset_id": dataset_id,
            }
            self._apply_config_dict(config)

            project_iid = run_data.get("project_iid", "")
            service_iid = run_data.get("service_iid", "")
            if project_iid:
                self.on_select_project(project_iid)
            if service_iid:
                self.selected_service_iid = service_iid
        except Exception as e:
            logger.error(f"prefill_from_scheduled_run error: {e}", exc_info=True)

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
            if item.from_pre_hook and item.pre_hook_var_name:
                payload[key] = {
                    "from": "pre_hook",
                    "var_name": item.pre_hook_var_name,
                    "strategy": item.strategy if item.strategy != "single" else "round-robin",
                }
            elif item.values and len(item.values) > 1:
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

    def _build_global_hook_dict(self, hook: GlobalHookConfig) -> dict:
        """Build the API payload dict for a GlobalHookConfig."""
        if hook.kind == "websocket":
            routes = self._build_ws_route_dicts(hook.ws_routes)
        elif hook.kind == "grpc":
            routes = self._build_grpc_route_dicts(hook.grpc_routes)
        else:
            routes = self._build_route_dicts(hook.http_routes)
        return {
            "kind": hook.kind,
            "target_url": hook.target_url,
            "timeout_seconds": hook.timeout_seconds,
            "retry_count": hook.retry_count,
            "abort_on_failure": hook.abort_on_failure,
            "routes": routes,
        }
