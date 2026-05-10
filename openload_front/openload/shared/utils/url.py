"""URL parsing and manipulation utilities."""

from urllib.parse import parse_qs, urlparse


def parse_query_param(url: str, param_name: str) -> str:
    """Extract a single query parameter from a URL.

    Args:
        url: The full URL string.
        param_name: The name of the parameter to extract.

    Returns:
        The parameter value, or empty string if not found.
    """
    try:
        parsed = urlparse(str(url))
        params = parse_qs(parsed.query)
        values = params.get(param_name, [])
        return values[0] if values else ""
    except Exception:
        return ""


def parse_query_params(url: str) -> dict[str, str]:
    """Parse all query parameters from a URL.

    Args:
        url: The full URL string.

    Returns:
        A dictionary mapping parameter names to their values.
    """
    try:
        parsed = urlparse(str(url))
        params = parse_qs(parsed.query)
        # parse_qs returns lists, so extract the first value for each key
        return {key: values[0] for key, values in params.items() if values}
    except Exception:
        return {}


def _url_path(router) -> str:
    """Extract the current URL path from the router, trying multiple attributes."""
    try:
        url = router.url
        if hasattr(url, "path"):
            return str(url.path)
        url_str = str(url)
        if url_str:
            if "://" in url_str:
                url_str = url_str.split("://", 1)[1]
                url_str = url_str.split("/", 1)[1] if "/" in url_str else ""
                return "/" + url_str
            return url_str
    except Exception:
        pass
    return ""
