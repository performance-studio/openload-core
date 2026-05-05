"""Run data entities (mirroring Go backend models)."""

from dataclasses import dataclass


@dataclass
class Run:
    """Run entity representing a single load test execution."""

    run_id: str
    name: str
    total_requests: int
    failures: int
    median_time: float
    avg_time: float
    min_time: float
    max_time: float
    project_iid: str = ""
    service_iid: str = ""
    created_at: str = ""
    scheduled_run_id: str = ""
    status: str = ""
    config_json: str = ""
    started_at: str = ""
    ended_at: str = ""
    kind: str = "http"  # Protocol type: http, websocket, grpc

    @classmethod
    def from_dict(cls, data: dict) -> "Run":
        """Create a Run from API response dictionary."""
        return cls(
            run_id=data.get("run_id", ""),
            name=data.get("name", ""),
            total_requests=int(data.get("total_requests", 0) or 0),
            failures=int(data.get("failures", 0) or 0),
            median_time=float(data.get("median_time", 0) or 0),
            avg_time=float(data.get("avg_time", 0) or 0),
            min_time=float(data.get("min_time", 0) or 0),
            max_time=float(data.get("max_time", 0) or 0),
            project_iid=data.get("project_iid", ""),
            service_iid=data.get("service_iid", ""),
            created_at=data.get("created_at", ""),
            scheduled_run_id=data.get("scheduled_run_id", ""),
            status=data.get("status", ""),
            config_json=data.get("config_json", ""),
            started_at=data.get("started_at", ""),
            ended_at=data.get("ended_at", ""),
            kind=data.get("kind", "http"),
        )


@dataclass
class RequestStat:
    """Per-route request statistics."""

    type: str
    name: str
    requests: int
    failures: int
    median: float
    avg: float
    min: float
    max: float
    p50: float
    p75: float
    p95: float
    p99: float

    @classmethod
    def from_dict(cls, data: dict) -> "RequestStat":
        """Create a RequestStat from API response dictionary."""
        return cls(
            type=data.get("type", ""),
            name=data.get("name", ""),
            requests=int(data.get("requests", 0) or 0),
            failures=int(data.get("failures", 0) or 0),
            median=float(data.get("median", 0) or 0),
            avg=float(data.get("avg", 0) or 0),
            min=float(data.get("min", 0) or 0),
            max=float(data.get("max", 0) or 0),
            p50=float(data.get("p50", 0) or 0),
            p75=float(data.get("p75", 0) or 0),
            p95=float(data.get("p95", 0) or 0),
            p99=float(data.get("p99", 0) or 0),
        )


@dataclass
class HistoryData:
    """Per-1s historical data point."""

    timestamp: int
    req_per_sec: float
    failures_per_sec: float
    median: float
    avg: float
    p50: float
    p75: float
    p95: float
    p99: float

    @classmethod
    def from_dict(cls, data: dict) -> "HistoryData":
        """Create a HistoryData from API response dictionary."""
        return cls(
            timestamp=int(data.get("timestamp", 0) or 0),
            req_per_sec=float(data.get("req_per_sec", 0) or 0),
            failures_per_sec=float(data.get("failures_per_sec", 0) or 0),
            median=float(data.get("median", 0) or 0),
            avg=float(data.get("avg", 0) or 0),
            p50=float(data.get("p50", 0) or 0),
            p75=float(data.get("p75", 0) or 0),
            p95=float(data.get("p95", 0) or 0),
            p99=float(data.get("p99", 0) or 0),
        )


@dataclass
@dataclass
class ErrorEvent:
    """Failed request event with error details."""

    timestamp: float
    route_method: str
    route_path: str
    status_code: int
    response_time_ms: float
    request_headers: str = ""
    query_params: str = ""
    request_body: str = ""

    @classmethod
    def from_dict(cls, data: dict) -> "ErrorEvent":
        """Create an ErrorEvent from API response dictionary."""
        return cls(
            timestamp=float(data.get("timestamp", 0) or 0),
            route_method=data.get("route_method", ""),
            route_path=data.get("route_path", ""),
            status_code=int(data.get("status_code", 0) or 0),
            response_time_ms=float(data.get("response_time_ms", 0) or 0),
            request_headers=data.get("request_headers", "") or "",
            query_params=data.get("query_params", "") or "",
            request_body=data.get("request_body", "") or "",
        )


@dataclass
class AggregatedErrorItem:
    """Aggregated error statistics for a unique error combination."""

    timestamp: int
    count: int
    method: str
    path: str
    status_code: int
    avg_response_time_ms: float
    request_headers: str = ""
    query_params: str = ""
    request_body: str = ""
