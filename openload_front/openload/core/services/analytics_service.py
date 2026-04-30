"""Analytics service: fetch and transform data from API."""

from ..api.client import AnalyticsAPIClient
from ..entities import ErrorEvent, HistoryData, RequestStat, Run


def get_runs(
    page: int = 1,
    page_size: int = 20,
    search: str = "",
    status: str = "",
    project_iid: str = "",
    service_iid: str = "",
    run_type: str = "",
    kind: str = "",
    sort_by: str = "created_at",
    sort_order: str = "desc",
) -> dict:
    """Get paginated runs. Returns {runs, total, page, page_size}."""
    return AnalyticsAPIClient.get_runs(
        page=page,
        page_size=page_size,
        search=search,
        status=status,
        project_iid=project_iid,
        service_iid=service_iid,
        run_type=run_type,
        kind=kind,
        sort_by=sort_by,
        sort_order=sort_order,
    )


def get_run(run_id: str) -> Run | None:
    """Get a single run by ID, transformed to Run entity."""
    raw = AnalyticsAPIClient.get_run(run_id)
    return Run.from_dict(raw) if raw else None


def get_request_stats(run_id: str, scenario_role: str = "") -> list[RequestStat]:
    """Get request statistics for a run."""
    raw_list = AnalyticsAPIClient.get_request_stats(run_id, scenario_role)
    return [RequestStat.from_dict(item) for item in raw_list] if raw_list else []


def get_history_data(run_id: str) -> list[HistoryData]:
    """Get history data for a run."""
    raw_list = AnalyticsAPIClient.get_run_history(run_id)
    return [HistoryData.from_dict(item) for item in raw_list] if raw_list else []


def get_analytics_chart_data(history: list[HistoryData], max_points: int = 300) -> list[dict]:
    """Transform history data into chart data format, downsampled to max_points.

    Note: Response time percentiles are kept in ms (not divided by 1000).
    """
    points = [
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
    if len(points) > max_points:
        stride = (len(points) + max_points - 1) // max_points
        points = points[::stride]
    return points


def get_error_events(run_id: str, offset: int = 0, limit: int = 100) -> tuple[list[ErrorEvent], int]:
    """Get paginated error events for a run. Returns (events, total_count)."""
    result = AnalyticsAPIClient.get_error_events(run_id, offset, limit)
    events = result.get("events", []) if isinstance(result, dict) else result
    total = result.get("total", 0) if isinstance(result, dict) else 0
    return ([ErrorEvent.from_dict(item) for item in events] if events else [], total)
