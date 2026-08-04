"""Pydantic entity models for type-safe API responses (eliminates manual .get() unpacking)."""

from pydantic import BaseModel, ConfigDict, Field, field_validator


class RunEntity(BaseModel):
    """Run entity representing a single load test execution."""

    model_config = ConfigDict(extra="ignore")

    run_id: str
    name: str
    description: str = ""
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
    has_report: bool = False

    @field_validator("status", mode="before")
    @classmethod
    def normalise_status(cls, v: object) -> str:
        return (str(v) if v is not None else "").lower()

    @field_validator("kind", mode="before")
    @classmethod
    def normalise_kind(cls, v: object) -> str:
        kind = (str(v) if v is not None else "").lower().strip()
        if kind == "ws":
            return "websocket"
        return kind or "http"


class RequestStatEntity(BaseModel):
    """Per-route request statistics."""

    type: str
    name: str
    scenario_role: str = ""
    requests: int = 0
    failures: int = 0
    handshake_count: int = 0
    message_count: int = 0
    median: float = 0.0
    avg: float = 0.0
    min: float = 0.0
    max: float = 0.0
    p50: float = 0.0
    p75: float = 0.0
    p95: float = 0.0
    p99: float = 0.0
    pass_p50: float = 0.0
    pass_p75: float = 0.0
    pass_p95: float = 0.0
    pass_p99: float = 0.0
    fail_p50: float = 0.0
    fail_p75: float = 0.0
    fail_p95: float = 0.0
    fail_p99: float = 0.0
    handshake_avg: float = 0.0
    handshake_p50: float = 0.0
    handshake_p75: float = 0.0
    handshake_p95: float = 0.0
    handshake_p99: float = 0.0
    handshake_pass_p50: float = 0.0
    handshake_pass_p75: float = 0.0
    handshake_pass_p95: float = 0.0
    handshake_pass_p99: float = 0.0
    handshake_fail_p50: float = 0.0
    handshake_fail_p75: float = 0.0
    handshake_fail_p95: float = 0.0
    handshake_fail_p99: float = 0.0
    message_avg: float = 0.0
    message_p50: float = 0.0
    message_p75: float = 0.0
    message_p95: float = 0.0
    message_p99: float = 0.0
    message_pass_p50: float = 0.0
    message_pass_p75: float = 0.0
    message_pass_p95: float = 0.0
    message_pass_p99: float = 0.0
    message_fail_p50: float = 0.0
    message_fail_p75: float = 0.0
    message_fail_p95: float = 0.0
    message_fail_p99: float = 0.0


class HistoryDataEntity(BaseModel):
    """Timeseries data point for analytics charts."""

    timestamp: int = 0
    req_per_sec: float = 0.0
    failures_per_sec: float = 0.0
    median: float = 0.0
    avg: float = 0.0
    p50: float = 0.0
    p75: float = 0.0
    p95: float = 0.0
    p99: float = 0.0
    pass_p50: float = 0.0
    pass_p75: float = 0.0
    pass_p95: float = 0.0
    pass_p99: float = 0.0
    fail_p50: float = 0.0
    fail_p75: float = 0.0
    fail_p95: float = 0.0
    fail_p99: float = 0.0
    handshake_p50: float = 0.0
    handshake_p75: float = 0.0
    handshake_p95: float = 0.0
    handshake_p99: float = 0.0
    handshake_pass_p50: float = 0.0
    handshake_pass_p75: float = 0.0
    handshake_pass_p95: float = 0.0
    handshake_pass_p99: float = 0.0
    handshake_fail_p50: float = 0.0
    handshake_fail_p75: float = 0.0
    handshake_fail_p95: float = 0.0
    handshake_fail_p99: float = 0.0
    message_p50: float = 0.0
    message_p75: float = 0.0
    message_p95: float = 0.0
    message_p99: float = 0.0
    message_pass_p50: float = 0.0
    message_pass_p75: float = 0.0
    message_pass_p95: float = 0.0
    message_pass_p99: float = 0.0
    message_fail_p50: float = 0.0
    message_fail_p75: float = 0.0
    message_fail_p95: float = 0.0
    message_fail_p99: float = 0.0


class ErrorEventEntity(BaseModel):
    """Single error event from a failed request."""

    timestamp: float = 0.0
    route_method: str = ""
    route_path: str = ""
    status_code: int = 0
    response_time_ms: float = 0.0
    request_headers: str = ""
    query_params: str = ""
    request_body: str = ""
    response_body: str = ""
    response_headers: str = ""

    @field_validator("timestamp", "response_time_ms", mode="before")
    @classmethod
    def coerce_float(cls, v):
        return float(v or 0)

    @field_validator("status_code", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)


class AggregatedErrorEntity(BaseModel):
    """Aggregated error summary."""

    error: str
    count: int = 0
    latest_timestamp: str = ""


class SubRunProgressEntity(BaseModel):
    """Live progress for a single sub-run arm within a composite run."""

    name: str = ""
    run_id: str = ""
    status: str = ""
    elapsed_sec: int = 0
    duration_sec: int = 0
    total_requests: int = 0
    total_failures: int = 0
    model_config = ConfigDict(extra="ignore")


class RunProgressEntity(BaseModel):
    """Live progress snapshot for a running test."""

    run_id: str = ""
    status: str = ""
    elapsed_sec: int = 0
    duration_sec: int = 0
    total_requests: int = 0
    total_failures: int = 0
    req_per_sec: float = 0.0
    # None means the backend didn't include the field (triggers DB fallback in poll_progress).
    # An empty list means the backend explicitly reported zero error events.
    error_events: list[ErrorEventEntity] | None = None
    history: list[HistoryDataEntity] | None = None
    sub_run_progress: list[SubRunProgressEntity] = Field(default_factory=list)
    model_config = ConfigDict(extra="ignore")

    @field_validator("status", mode="before")
    @classmethod
    def normalise_status(cls, v: object) -> str:
        return (str(v) if v is not None else "").lower()


class ScheduledRunEntity(BaseModel):
    """A single scheduled run record."""

    scheduled_run_id: str = ""
    name: str = ""
    cron_expression: str = ""
    target_url: str = ""
    load_profile: str = ""
    load_mode: str = "workers"
    load_value: int = 0
    load_shape: dict = {}
    routes: list[dict] = []
    scenarios: list[dict] = []
    global_pre_hook: dict = {}
    global_post_hook: dict = {}
    sub_runs: list[dict] = []
    ws_failure_percentage: int = 0
    dataset_id: str = ""
    project_iid: str = ""
    service_iid: str = ""
    is_active: bool = True
    last_run_at: str = ""
    next_run_at: str = ""
    created_at: str = ""
    kind: str = "http"
    model_config = ConfigDict(extra="ignore")


class DatasetEntity(BaseModel):
    """A single dataset record."""

    dataset_id: str = ""
    name: str = ""
    description: str = ""
    status: str = "draft"
    scope: str = "global"
    visibility: str = "owner"
    row_count: int = 0
    version: int = 1
    retention_days: int = 0
    project_iid: str = ""
    service_iid: str = ""
    created_at: str = ""
    updated_at: str = ""
    columns: list[str] = []
    model_config = ConfigDict(extra="ignore")


class BatchRunItem(BaseModel):
    """One entry in a batch_get_runs response."""

    run: RunEntity = Field(default_factory=RunEntity)
    stats: list[RequestStatEntity] = Field(default_factory=list)
