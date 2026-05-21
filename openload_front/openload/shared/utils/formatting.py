"""Formatting utilities for common data types."""

import re

from datetime import datetime


def format_date(date_str: str) -> str:
    """Format ISO 8601 datetime to human-readable format like '26 May 2025'."""
    try:
        dt = datetime.fromisoformat(date_str.replace("Z", "+00:00"))
        return dt.strftime("%-d %b %Y")
    except Exception:
        return date_str


def _truncate_long_values(obj: object, max_len: int = 100) -> object:
    """Recursively truncate string values longer than max_len to prevent layout issues."""
    if isinstance(obj, str):
        if len(obj) > max_len:
            return obj[:80] + "... [truncated]"
        return obj
    elif isinstance(obj, dict):
        return {k: _truncate_long_values(v, max_len) for k, v in obj.items()}
    elif isinstance(obj, list):
        return [_truncate_long_values(item, max_len) for item in obj]
    return obj


def format_json(json_str: str | None) -> str:
    """Format JSON string with indentation for display, truncating very long values."""
    if not json_str:
        return ""
    try:
        import json

        parsed = json.loads(json_str)
        truncated = _truncate_long_values(parsed, max_len=100)
        return json.dumps(truncated, indent=2)
    except Exception:
        return json_str or ""


def get_protocol_badge_info(kind: str) -> tuple[str, str, str]:
    """Get protocol badge information (icon, label, color_scheme).

    **Note**: Only works with string types, NOT Reflex Vars. For Reflex Var handling,
    use the protocol_badge() or protocol_badge_small() components from shared.components.badges instead.

    Args:
        kind: Protocol type as string ("http", "websocket", "grpc")

    Returns:
        Tuple of (icon_name, display_label, color_scheme) for badge rendering
    """
    kind_lower = (kind or "http").lower().strip()

    match kind_lower:
        case "http":
            return ("globe", "HTTP", "blue")
        case "websocket":
            return ("wifi", "WebSocket", "cyan")
        case "grpc":
            return ("network", "gRPC", "purple")
        case _:
            return ("info", kind or "HTTP", "gray")


def _iid_from_name(name: str) -> str:
    """Convert a name to a slugified IID (lowercase, hyphen-separated)."""
    slug = re.sub(r"[^a-z0-9]+", "-", name.lower().strip())
    return slug.strip("-")
