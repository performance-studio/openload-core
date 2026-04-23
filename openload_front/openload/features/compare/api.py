"""Compare feature API calls."""

import logging

from ...core.api.client import AnalyticsAPIClient
from ...core.services.analytics_service import (
    get_runs,
)

logger = logging.getLogger(__name__)


def fetch_run_summary(run_id: str) -> dict | None:
    """Fetch single run summary."""
    try:
        return AnalyticsAPIClient.get_run(run_id)
    except Exception as e:
        logger.error(f"Failed to fetch run {run_id}: {e}", exc_info=True)
        return None


def fetch_run_request_stats(run_id: str) -> list[dict]:
    """Fetch request statistics for a run."""
    try:
        return AnalyticsAPIClient.get_request_stats(run_id) or []
    except Exception as e:
        logger.error(f"Failed to fetch stats for {run_id}: {e}", exc_info=True)
        return []


def fetch_run_history(run_id: str) -> list[dict]:
    """Fetch history data for a run."""
    try:
        return AnalyticsAPIClient.get_run_history(run_id) or []
    except Exception as e:
        logger.error(f"Failed to fetch history for {run_id}: {e}", exc_info=True)
        return []


def fetch_available_runs(
    page: int = 1,
    page_size: int = 50,
    search: str = "",
) -> list[dict]:
    """Fetch available runs for the add runs modal."""
    try:
        result = get_runs(
            page=page,
            page_size=page_size,
            search=search,
        )
        return result.get("runs", [])
    except Exception as e:
        logger.error(f"Failed to fetch available runs: {e}", exc_info=True)
        return []


__all__ = [
    "fetch_available_runs",
    "fetch_run_history",
    "fetch_run_request_stats",
    "fetch_run_summary",
]
