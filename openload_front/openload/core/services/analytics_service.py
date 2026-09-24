"""Analytics service: fetch and transform data from API."""

from ...shared.models.entities import HistoryDataEntity
from ...shared.models.response import ErrorEventsResponse, RunsResponse
from ..api import AnalyticsAPIClient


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
) -> RunsResponse:
    """Get paginated runs with typed response."""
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


def get_run(run_id: str):
    """Get a single run by ID with type-safe response."""
    return AnalyticsAPIClient.get_run(run_id)


def get_request_stats(run_id: str, scenario_role: str = ""):
    """Get request statistics for a run with type-safe response."""
    return AnalyticsAPIClient.get_request_stats(run_id, scenario_role)


def get_history_data(run_id: str):
    """Get history data for a run with type-safe response."""
    return AnalyticsAPIClient.get_run_history(run_id)


def get_run_shards(run_id: str) -> list[dict]:
    """Get the per-shard breakdown of a distributed run. Empty if not distributed."""
    return AnalyticsAPIClient.get_run_shards(run_id)


def get_analytics_chart_data(history: list[HistoryDataEntity], max_points: int = 300) -> list[dict]:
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
            "pass_p50": h.pass_p50,
            "pass_p75": h.pass_p75,
            "pass_p95": h.pass_p95,
            "pass_p99": h.pass_p99,
            "fail_p50": h.fail_p50,
            "fail_p75": h.fail_p75,
            "fail_p95": h.fail_p95,
            "fail_p99": h.fail_p99,
            "handshake_p50": h.handshake_p50,
            "handshake_p75": h.handshake_p75,
            "handshake_p95": h.handshake_p95,
            "handshake_p99": h.handshake_p99,
            "handshake_pass_p50": h.handshake_pass_p50,
            "handshake_pass_p75": h.handshake_pass_p75,
            "handshake_pass_p95": h.handshake_pass_p95,
            "handshake_pass_p99": h.handshake_pass_p99,
            "handshake_fail_p50": h.handshake_fail_p50,
            "handshake_fail_p75": h.handshake_fail_p75,
            "handshake_fail_p95": h.handshake_fail_p95,
            "handshake_fail_p99": h.handshake_fail_p99,
            "message_p50": h.message_p50,
            "message_p75": h.message_p75,
            "message_p95": h.message_p95,
            "message_p99": h.message_p99,
            "message_pass_p50": h.message_pass_p50,
            "message_pass_p75": h.message_pass_p75,
            "message_pass_p95": h.message_pass_p95,
            "message_pass_p99": h.message_pass_p99,
            "message_fail_p50": h.message_fail_p50,
            "message_fail_p75": h.message_fail_p75,
            "message_fail_p95": h.message_fail_p95,
            "message_fail_p99": h.message_fail_p99,
        }
        for h in history
    ]
    if len(points) > max_points:
        stride = (len(points) + max_points - 1) // max_points
        points = points[::stride]
    return points


def get_error_events(run_id: str, offset: int = 0, limit: int = 100) -> ErrorEventsResponse:
    """Get paginated error events for a run with type-safe response."""
    return AnalyticsAPIClient.get_error_events(run_id, offset, limit)


def parse_history_raw(raw: list) -> list[HistoryDataEntity]:
    """Convert raw history data dicts to HistoryDataEntity entities (Pydantic-validated)."""
    return [HistoryDataEntity.model_validate(h) for h in raw]
