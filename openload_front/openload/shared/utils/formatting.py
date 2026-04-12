"""Formatting utilities for common data types."""

from datetime import datetime


def format_date(date_str: str) -> str:
    """Format ISO 8601 datetime to human-readable format like '26 May 2025'."""
    try:
        dt = datetime.fromisoformat(date_str.replace("Z", "+00:00"))
        return dt.strftime("%-d %b %Y")
    except Exception:
        return date_str


def format_json(json_str: str | None) -> str:
    """Format JSON string with indentation for display."""
    if not json_str:
        return ""
    try:
        import json
        parsed = json.loads(json_str)
        return json.dumps(parsed, indent=2)
    except Exception:
        return json_str or ""
