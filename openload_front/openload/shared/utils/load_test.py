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
        # Preserve the full composite config intact for direct API submission.
        # Find the first supported sub-run kind for editor preview purposes only.
        preview_kind = "http"
        sub_runs = config.get("sub_runs", [])
        if isinstance(sub_runs, list):
            for sub_run in sub_runs:
                if not isinstance(sub_run, dict):
                    continue
                sub_kind = str(sub_run.get("kind", "") or "").strip().lower()
                if sub_kind in SUPPORTED_EDITOR_KINDS:
                    preview_kind = sub_kind
                    break
        normalized = dict(config)
        # Keep kind as composite so _apply_config_dict can detect it and store
        # the raw config; add a _preview_kind key for the editor tab to show.
        normalized["kind"] = "composite"
        normalized["_preview_kind"] = preview_kind
        return (
            normalized,
            "Composite payload loaded. The form shows the first sub-run for preview only — "
            "the full composite config will be submitted as-is.",
        )

    normalized = dict(config)
    normalized["kind"] = "http"
    return normalized, f"Unsupported payload kind '{raw_kind or 'unknown'}' opened in the HTTP editor."
