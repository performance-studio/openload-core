"""Formatting utilities for common data types."""

from datetime import datetime


def format_date(date_str: str) -> str:
    """Format ISO 8601 datetime to human-readable format like '26 May 2025'."""
    try:
        dt = datetime.fromisoformat(date_str.replace("Z", "+00:00"))
        return dt.strftime("%-d %b %Y")
    except Exception:
        return date_str


def format_number(value: float | int, precision: int = 2) -> str:
    """Format a number with specified decimal precision."""
    if isinstance(value, float):
        return f"{value:.{precision}f}"
    return str(value)
