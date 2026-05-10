"""API response handling and transformation utilities."""


def _to_dict_list(items) -> list[dict]:
    """Convert a list of Pydantic models (or dicts) to a list of plain dicts.

    Args:
        items: List of Pydantic models or dict-like objects

    Returns:
        List of plain dictionaries
    """
    return [item.model_dump() if hasattr(item, "model_dump") else dict(item) for item in items]
