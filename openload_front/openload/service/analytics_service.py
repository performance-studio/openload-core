"""Analytics service: fetch and transform data from API."""

from ..entity import HistoryData, RequestStat, Run
from ..external.api_client import AnalyticsAPIClient


def get_runs() -> list[dict]:
    """Get all runs as raw dicts (used by state for searching)."""
    return AnalyticsAPIClient.get_runs()


def get_run(run_id: str) -> Run | None:
    """Get a single run by ID, transformed to Run entity."""
    raw = AnalyticsAPIClient.get_run(run_id)
    return Run.from_dict(raw) if raw else None


def get_request_stats(run_id: str) -> list[RequestStat]:
    """Get request statistics for a run, transformed to RequestStat entities."""
    raw_list = AnalyticsAPIClient.get_request_stats(run_id)
    return [RequestStat.from_dict(item) for item in raw_list] if raw_list else []


def get_history_data(run_id: str) -> list[HistoryData]:
    """Get history data for a run, transformed to HistoryData entities."""
    raw_list = AnalyticsAPIClient.get_run_history(run_id)
    return [HistoryData.from_dict(item) for item in raw_list] if raw_list else []


def get_analytics_chart_data(history: list[HistoryData]) -> list[dict]:
    """Transform history data into chart data format.

    Note: Response time percentiles are kept in ms (not divided by 1000).
    """
    return [
        {
            "name": f"{h.timestamp}s",
            "requests": h.req_per_sec,
            "failures": h.failures_per_sec,
            "p50": h.p50,
            "p75": h.p75,
            "p95": h.p95,
            "p99": h.p99,
        }
        for h in history
    ]
