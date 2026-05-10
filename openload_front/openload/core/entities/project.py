"""Project and Service data entities (Pydantic models)."""

from pydantic import BaseModel, field_validator


class HTTPURLDef(BaseModel):
    """HTTP URL definition."""

    method: str = "GET"
    path: str = ""
    description: str = ""


class GRPCMethodDef(BaseModel):
    """gRPC method definition."""

    name: str = ""
    description: str = ""
    request_type: str = ""
    response_type: str = ""


class Service(BaseModel):
    """Service model."""

    id: int = 0
    project_id: int = 0
    iid: str = ""
    name: str = ""
    description: str = ""
    protocol: str = "http"
    http_base_url: str = ""
    grpc_base_url: str = ""
    http_urls: list[HTTPURLDef] = []
    grpc_methods: list[GRPCMethodDef] = []
    created_at: str = ""
    updated_at: str = ""

    @field_validator("id", "project_id", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)

    @field_validator("http_urls", "grpc_methods", mode="before")
    @classmethod
    def coerce_list(cls, v):
        return v or []


class Project(BaseModel):
    """Project model."""

    id: int = 0
    iid: str = ""
    name: str = ""
    description: str = ""
    meta: dict = {}
    services: list[Service] = []
    created_at: str = ""
    updated_at: str = ""

    @field_validator("id", mode="before")
    @classmethod
    def coerce_int(cls, v):
        return int(v or 0)

    @field_validator("meta", mode="before")
    @classmethod
    def coerce_meta(cls, v):
        return v or {}

    @field_validator("services", mode="before")
    @classmethod
    def coerce_services(cls, v):
        return v or []
