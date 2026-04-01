"""Project feature state (extracted from mega-state)."""

import re
import reflex as rx
from pydantic import BaseModel

from ...shared.utils import format_date
from . import api


class HTTPURLItem(BaseModel):
    """HTTP URL definition."""
    method: str
    path: str
    description: str = ""


class GRPCMethodItem(BaseModel):
    """gRPC method definition."""
    name: str
    description: str = ""
    request_type: str = ""
    response_type: str = ""


class ServiceModel(BaseModel):
    """Service model for state."""
    id: int
    project_id: int
    iid: str
    name: str
    description: str = ""
    protocol: str = "http"
    http_base_url: str = ""
    grpc_base_url: str = ""
    http_urls: list = []
    grpc_methods: list = []
    created_at: str = ""
    updated_at: str = ""


class ProjectModel(BaseModel):
    """Project model for state."""
    id: int
    iid: str
    name: str
    description: str = ""
    meta: dict = {}
    services: list = []
    created_at: str = ""
    updated_at: str = ""


class ProjectState(rx.State):
    """Project feature state."""

    # Current data
    projects: list[ProjectModel] = []
    current_project: ProjectModel = ProjectModel(id=0, iid="", name="")
    current_service: ServiceModel = ServiceModel(id=0, project_id=0, iid="", name="")

    # Form states for project editing
    p_edit_iid: str = ""
    p_edit_name: str = ""
    p_edit_description: str = ""
    editing_p_iid: bool = False

    # Form states for service editing
    se_edit_iid: str = ""
    se_edit_name: str = ""
    se_edit_description: str = ""
    se_edit_protocol: str = "http"
    se_http_base_url: str = ""
    se_grpc_base_url: str = ""
    se_http_urls: list[dict] = []
    se_grpc_methods: list[dict] = []
    editing_se_iid: bool = False

    # Form states for routes editing
    re_http_urls: list[dict] = []
    re_grpc_methods: list[dict] = []

    # UI states
    is_submitting: bool = False
    error_message: str = ""
    success_message: str = ""

    def on_load(self):
        """Load projects on initial mount."""
        projects_data = api.list_projects()
        self.projects = [self._parse_project(p) for p in (projects_data or [])]

    def _parse_service(self, data: dict) -> ServiceModel:
        """Parse service data from API."""
        return ServiceModel(
            id=int(data.get("id") or 0),
            project_id=int(data.get("project_id") or 0),
            iid=data.get("iid", ""),
            name=data.get("name", ""),
            description=data.get("description", ""),
            protocol=data.get("protocol", "http"),
            http_base_url=data.get("http_base_url", ""),
            grpc_base_url=data.get("grpc_base_url", ""),
            http_urls=[HTTPURLItem(**u) for u in (data.get("http_urls") or [])],
            grpc_methods=[GRPCMethodItem(**m) for m in (data.get("grpc_methods") or [])],
            created_at=format_date(data.get("created_at", "")),
            updated_at=format_date(data.get("updated_at", "")),
        )

    def _parse_project(self, data: dict) -> ProjectModel:
        """Parse project data from API."""
        return ProjectModel(
            id=int(data.get("id") or 0),
            iid=data.get("iid", ""),
            name=data.get("name", ""),
            description=data.get("description", ""),
            meta=data.get("meta") or {},
            services=[self._parse_service(s) for s in (data.get("services") or [])],
            created_at=format_date(data.get("created_at", "")),
            updated_at=format_date(data.get("updated_at", "")),
        )

    @staticmethod
    def _iid_from_name(name: str) -> str:
        """Generate IID from name."""
        slug = re.sub(r"[^a-z0-9]+", "-", name.lower().strip())
        return slug.strip("-")
