"""Validation utilities for form fields."""


def parse_positive_int(value: str, field_name: str, min_value: int = 1) -> str | None:
    """
    Parse and validate a positive integer field.

    Args:
        value: String value to parse
        field_name: Display name for error messages
        min_value: Minimum allowed value (default 1 for positive, use 0 for non-negative)

    Returns:
        Error message string if invalid, None if valid
    """
    try:
        num = int(value or "")
        if num < min_value:
            threshold = "0 or greater" if min_value == 0 else f"{min_value} or greater"
            return f"{field_name} must be {threshold}."
        return None
    except (ValueError, TypeError):
        return f"{field_name} must be a valid integer."
