"""Utilities for loading and normalizing create-test payloads."""

from typing import Any

SUPPORTED_EDITOR_KINDS = ("http", "grpc", "websocket")


def normalize_editor_config_kind(config: dict[str, Any]) -> tuple[dict[str, Any], str]:
    """Map imported payloads to a supported create-test tab.

    The create-test page currently renders only the HTTP, gRPC, and WebSocket
    editors. Repeated/imported payloads can still carry newer kinds such as
    composite; when that happens, pick the first supported sub-run so the form
    stays usable instead of rendering with no active content panel.
    """
    raw_kind = str(config.get("kind", "http") or "http").strip().lower()
    if raw_kind in SUPPORTED_EDITOR_KINDS:
        normalized = dict(config)
        normalized["kind"] = raw_kind
        return normalized, ""

    if raw_kind == "composite":
        sub_runs = config.get("sub_runs", [])
        if isinstance(sub_runs, list):
            for sub_run in sub_runs:
                if not isinstance(sub_run, dict):
                    continue
                sub_kind = str(sub_run.get("kind", "") or "").strip().lower()
                if sub_kind not in SUPPORTED_EDITOR_KINDS:
                    continue
                normalized = dict(config)
                normalized.update(
                    {
                        "kind": sub_kind,
                        "target_url": sub_run.get("target_url", config.get("target_url", "")),
                        "load_profile": sub_run.get("load_profile", config.get("load_profile", "smoke")),
                        "load_mode": sub_run.get("load_mode", config.get("load_mode", "workers")),
                        "load_shape": sub_run.get("load_shape", config.get("load_shape", {})),
                        "routes": sub_run.get("routes", []),
                        "scenarios": sub_run.get("scenarios", []),
                        "ws_failure_percentage": sub_run.get(
                            "ws_failure_percentage",
                            config.get("ws_failure_percentage", 5),
                        ),
                    }
                )
                return (
                    normalized,
                    "Composite payload loaded into the editor as its first supported sub-run.",
                )

    normalized = dict(config)
    normalized["kind"] = "http"
    return normalized, f"Unsupported payload kind '{raw_kind or 'unknown'}' opened in the HTTP editor."
