"""Run data entities (Pydantic models)."""

from pydantic import BaseModel, field_validator


class Run(BaseModel):
    """Run entity representing a single load test execution."""

    run_id: str
    name: str
    total_requests: int = 0
    failures: int = 0
    median_time: float = 0.0
    avg_time: float = 0.0
    min_time: float = 0.0
    max_time: float = 0.0
    project_iid: str = ""
    service_iid: str = ""
    created_at: str = ""
    scheduled_run_id: str = ""
    status: str = ""
    config_json: str = ""
    started_at: str = ""
    ended_at: str = ""
    kind: str = "http"

    @field_validator("total_requests", "failures", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)

    @field_validator("median_time", "avg_time", "min_time", "max_time", mode="before")
    @classmethod
    def coerce_float(cls, v):
        return float(v or 0)


class RequestStat(BaseModel):
    """Per-route request statistics."""

    type: str = ""
    name: str = ""
    requests: int = 0
    failures: int = 0
    median: float = 0.0
    avg: float = 0.0
    min: float = 0.0
    max: float = 0.0
    p50: float = 0.0
    p75: float = 0.0
    p95: float = 0.0
    p99: float = 0.0

    @field_validator("requests", "failures", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)

    @field_validator("median", "avg", "min", "max", "p50", "p75", "p95", "p99", mode="before")
    @classmethod
    def coerce_float(cls, v):
        return float(v or 0)


class HistoryData(BaseModel):
    """Per-1s historical data point."""

    timestamp: int = 0
    req_per_sec: float = 0.0
    failures_per_sec: float = 0.0
    median: float = 0.0
    avg: float = 0.0
    p50: float = 0.0
    p75: float = 0.0
    p95: float = 0.0
    p99: float = 0.0

    @field_validator("timestamp", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)

    @field_validator("req_per_sec", "failures_per_sec", "median", "avg", "p50", "p75", "p95", "p99", mode="before")
    @classmethod
    def coerce_float(cls, v):
        return float(v or 0)


class ErrorEvent(BaseModel):
    """Failed request event with error details."""

    timestamp: float = 0.0
    route_method: str = ""
    route_path: str = ""
    status_code: int = 0
    response_time_ms: float = 0.0
    request_headers: str = ""
    query_params: str = ""
    request_body: str = ""

    @field_validator("timestamp", "response_time_ms", mode="before")
    @classmethod
    def coerce_float(cls, v):
        return float(v or 0)

    @field_validator("status_code", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)


class AggregatedErrorItem(BaseModel):
    """Aggregated error statistics for a unique error combination."""

    timestamp: int = 0
    count: int = 0
    method: str = ""
    path: str = ""
    status_code: int = 0
    avg_response_time_ms: float = 0.0
    request_headers: str = ""
    query_params: str = ""
    request_body: str = ""

    @field_validator("timestamp", "count", "status_code", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)

    @field_validator("avg_response_time_ms", mode="before")
    @classmethod
    def coerce_float(cls, v):
        return float(v or 0)

    @field_validator("request_headers", "query_params", "request_body", mode="before")
    @classmethod
    def coerce_string(cls, v):
        if v is None:
            return ""
        if isinstance(v, str):
            return v
        if isinstance(v, dict):
            import json

            return json.dumps(v)
        return str(v)
