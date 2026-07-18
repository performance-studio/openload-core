"""Load test configuration models and constants."""

from __future__ import annotations

from pydantic import BaseModel, Field

from ..constants.filters import HTTPMethod, LoadProfile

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
BODY_CONTENT_TYPE_OPTIONS = ["none", "json", "text", "form-data", "urlencoded", "raw", "binary"]


class KeyValueItem(BaseModel):
    key: str = ""
    value: str = ""
    values: list[str] = Field(default_factory=list)
    strategy: str = "single"
    from_pre_hook: bool = False  # When True, source values from global pre-hook instead of inline
    pre_hook_var_name: str = ""  # Name of the pre-hook extractor variable to read from


class BodyPayloadConfig(BaseModel):
    content_type: str = "none"
    text_body: str = ""
    fields: list[KeyValueItem] = Field(default_factory=list)


class ExtractorConfig(BaseModel):
    source: str = "body"  # "body" | "header" | "status"
    rule: str = ""  # JSONPath e.g. "$.id"  or regex e.g. "token=([^&]+)"
    var_name: str = ""  # name of the variable to store the extracted value


class InjectionConfig(BaseModel):
    into: str = "path"  # "path" | "header" | "body"
    key: str = ""  # path placeholder, header name, or body key
    var_name: str = ""  # which variable to inject


class ValidatorConfig(BaseModel):
    type: str = "exact"  # "exact" | "regex" | "jsonpath"
    rule: str = ""  # exact string, regex pattern, or jsonpath expression


class BodyParamConfig(BaseModel):
    name: str = ""  # variable name, used as $name in body template
    values_str: str = ""  # comma-separated list of values to cycle through


class HTTPRouteConfig(BaseModel):
    method: str = "GET"
    path: str = "/"
    scheme: str = "inherit"
    http_version: str = "inherit"
    headers: list[KeyValueItem] = Field(default_factory=list)
    query_params: list[KeyValueItem] = Field(default_factory=list)
    path_params: list[KeyValueItem] = Field(default_factory=list)
    body_payload: BodyPayloadConfig = Field(default_factory=BodyPayloadConfig)
    body_params: list[BodyParamConfig] = Field(default_factory=list)
    weight: str = "100"
    expected_status_code: str = "200"
    p99_latency_ms: str = "199"
    timeout_ms: str = "0"
    extractors: list[ExtractorConfig] = Field(default_factory=list)
    injections: list[InjectionConfig] = Field(default_factory=list)
    dataset_injections: list[InjectionConfig] = Field(default_factory=list)
    validators: list[ValidatorConfig] = Field(default_factory=list)


class WebSocketRouteConfig(BaseModel):
    method: str = "GET"  # "GET" or "WS" — preserved from original config
    path: str = "/ws"
    headers: list[KeyValueItem] = Field(default_factory=list)
    query_params: list[KeyValueItem] = Field(default_factory=list)
    body_payload: BodyPayloadConfig = Field(default_factory=lambda: BodyPayloadConfig(content_type="text"))
    message_payload: str = ""
    message_interval_ms: str = "0"
    read_timeout_ms: str = "5000"
    weight: str = "100"
    expected_status_code: str = "200"
    p99_latency_ms: str = "5000"
    timeout_ms: str = "0"
    rotate_on_reconnect: bool = False
    hold_connection: bool = False
    close_code: str = "1000"
    close_reason: str = ""
    extractors: list[ExtractorConfig] = Field(default_factory=list)
    injections: list[InjectionConfig] = Field(default_factory=list)
    dataset_injections: list[InjectionConfig] = Field(default_factory=list)
    validators: list[ValidatorConfig] = Field(default_factory=list)


class GRPCRouteConfig(BaseModel):
    path: str = "/package.Service/Method"
    encoding: str = "json"  # "json" | "protobuf"
    body_payload: str = "{}"
    headers: list[KeyValueItem] = Field(default_factory=list)
    weight: str = "100"
    p99_latency_ms: str = "500"
    timeout_ms: str = "0"
    extractors: list[ExtractorConfig] = Field(default_factory=list)
    injections: list[InjectionConfig] = Field(default_factory=list)


class ScenarioConfig(BaseModel):
    scenario_id: str = ""
    label: str = "Main"
    role: str = "main"  # "pre" | "main" | "post"
    order: int = 0
    kind: str = "http"  # "http" | "websocket" | "grpc"
    target_url: str = ""
    test_name: str = ""
    http_routes: list[HTTPRouteConfig] = Field(default_factory=lambda: [HTTPRouteConfig()])
    ws_routes: list[WebSocketRouteConfig] = Field(default_factory=list)
    grpc_routes: list[GRPCRouteConfig] = Field(default_factory=list)


class GlobalHookConfig(BaseModel):
    """One-shot setup/teardown phase executed once per entire run (not per-VU)."""

    target_url: str = ""
    timeout_seconds: int = 30
    retry_count: int = 0
    abort_on_failure: bool = True
    kind: str = "http"  # "http" | "websocket" | "grpc"
    http_routes: list[HTTPRouteConfig] = Field(default_factory=lambda: [HTTPRouteConfig()])
    ws_routes: list[WebSocketRouteConfig] = Field(default_factory=list)
    grpc_routes: list[GRPCRouteConfig] = Field(default_factory=list)


class SubRunConfig(BaseModel):
    """One arm of a composite load test."""

    name: str = ""
    kind: str = "http"  # "http" | "websocket" | "grpc"
    target_url: str = ""
    load_mode: str = "rps"
    load_value: str = "10"
    max_concurrency: str = ""
    ramp_up_seconds: str = "10"
    duration_seconds: str = "60"
    start_after_seconds: int = 0
    ws_failure_percentage: str = "5"
    enable_warmup: bool = False
    warmup_duration_seconds: str = "0"
    warmup_rps: str = ""
    warmup_workers: str = ""
    http_routes: list[HTTPRouteConfig] = Field(default_factory=lambda: [HTTPRouteConfig()])
    ws_routes: list[WebSocketRouteConfig] = Field(default_factory=list)
    grpc_routes: list[GRPCRouteConfig] = Field(default_factory=list)
    scenarios: list[ScenarioConfig] = Field(default_factory=list)


def default_kv_item() -> KeyValueItem:
    return KeyValueItem()


def default_route() -> HTTPRouteConfig:
    return HTTPRouteConfig()


def default_ws_route() -> WebSocketRouteConfig:
    return WebSocketRouteConfig()


def default_grpc_route() -> GRPCRouteConfig:
    return GRPCRouteConfig()
