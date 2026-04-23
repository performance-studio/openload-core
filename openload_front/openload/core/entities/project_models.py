"""Pydantic models for project/service state management (used by ProjectState)."""

from pydantic import BaseModel


class HTTPURLItem(BaseModel):
    """HTTP URL definition for state."""

    method: str = "GET"
    path: str = ""
    description: str = ""


class GRPCMethodItem(BaseModel):
    """gRPC method definition for state."""

    name: str = ""
    description: str = ""
    request_type: str = ""
    response_type: str = ""


class ServiceModel(BaseModel):
    """Service model for state."""

    id: int = 0
    project_id: int = 0
    iid: str = ""
    name: str = ""
    description: str = ""
    protocol: str = "http"
    http_base_url: str = ""
    grpc_base_url: str = ""
    http_urls: list[HTTPURLItem] = []
    grpc_methods: list[GRPCMethodItem] = []
    created_at: str = ""
    updated_at: str = ""


class ProjectModel(BaseModel):
    """Project model for state."""

    id: int = 0
    iid: str = ""
    name: str = ""
    description: str = ""
    meta: dict = {}
    services: list[ServiceModel] = []
    created_at: str = ""
    updated_at: str = ""
