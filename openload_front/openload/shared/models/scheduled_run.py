"""Scheduled run data models and serialization utilities."""

from __future__ import annotations

from pydantic import BaseModel, ConfigDict


def _kv_list_to_dict(items) -> dict:
    result = {}
    if isinstance(items, list):
        for item in items:
            if hasattr(item, "key") and item.key:
                result[item.key] = getattr(item, "value", "")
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
                "scheme": None if getattr(route, "scheme", "inherit") == "inherit" else route.scheme,
                "http_version": None if getattr(route, "http_version", "inherit") == "inherit" else route.http_version,
                "headers": _kv_list_to_dict(route.headers),
                "query_params": _kv_list_to_dict(route.query_params),
                "path_params": _kv_list_to_dict(route.path_params),
                "body_payload": {},
                "weight": int(getattr(route, "weight", "100") or "100"),
                "success_criteria": {
                    "expected_status_code": int(getattr(route, "expected_status_code", "200") or "200"),
                    "p99_latency_ms": int(getattr(route, "p99_latency_ms", "199") or "199"),
                },
            }
            routes.append(route_dict)
    return routes


class ScheduledRunData(BaseModel):
    """Scheduled run data model."""

    model_config = ConfigDict(extra="ignore")

    id: int = 0
    scheduled_run_id: str = ""
    name: str = ""
    description: str = ""
    kind: str = ""
    target_url: str = ""
    load_profile: str = ""
    load_mode: str = "workers"
    load_value: int = 0
    load_shape: dict = {}
    ramp_up_seconds: int = 0
    duration_seconds: int = 0
    cron_expression: str = ""
    is_active: bool = True
    project_iid: str = ""
    service_iid: str = ""
    routes: list[dict] = []
    scenarios: list[dict] = []
    global_pre_hook: dict = {}
    global_post_hook: dict = {}
    sub_runs: list[dict] = []
    ws_failure_percentage: int = 0
    dataset_id: str = ""
    last_run_at: str = ""
    next_run_at: str = ""
    created_at: str = ""
    updated_at: str = ""
