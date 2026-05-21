"""Pydantic models for prepare-data feature."""

from pydantic import BaseModel, ConfigDict, Field

BODY_CONTENT_TYPE_OPTIONS = ["none", "json", "text", "form-data", "urlencoded", "raw"]


class BodyParamModel(BaseModel):
    name: str = ""
    values_str: str = ""


class RouteModel(BaseModel):
    target_url: str = ""
    method: str = "GET"
    path: str = "/"
    scheme: str = "inherit"
    http_version: str = "inherit"
    headers: list[dict] = Field(default_factory=list)
    query_params: list[dict] = Field(default_factory=list)
    path_params: list[dict] = Field(default_factory=list)
    body_params: list[BodyParamModel] = Field(default_factory=list)
    body_payload: dict = Field(default_factory=lambda: {"content_type": "none", "text_body": "", "fields": []})
    expected_status_code: str = "200"
    timeout_ms: str = "0"


class ExtractorModel(BaseModel):
    column: str = ""
    extractor_type: str = "jsonpath"
    path: str = ""


class DatasetModel(BaseModel):
    model_config = ConfigDict(extra="ignore")

    dataset_id: str = ""
    name: str = ""
    description: str = ""
    target_url: str = ""
    routes: list[dict] = Field(default_factory=list)
    pre_routes: list[dict] = Field(default_factory=list)
    post_routes: list[dict] = Field(default_factory=list)
    extractors: list[dict] = Field(default_factory=list)
    collect_mode: str = "repeat"
    repeat_count: int = 1
    batch_array_path: str = ""
    columns: list[str] = Field(default_factory=list)
    sample_rows: list[dict] = Field(default_factory=list)
    row_count: int = 0
    status: str = "draft"
    error_message: str = ""
    version: int = 1
    scope: str = "global"
    visibility: str = "owner"
    retention_days: int = 0
    project_iid: str = ""
    service_iid: str = ""
    created_at: str = ""
    updated_at: str = ""
