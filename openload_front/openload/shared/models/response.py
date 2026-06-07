"""Pydantic response models for API endpoints."""

from pydantic import BaseModel, ConfigDict

from ...core.entities.project_models import ProjectModel, ServiceModel
from .entities import (
    ErrorEventEntity,
    RunEntity,
)


class PagedResponse(BaseModel):
    """Base class for all paginated API responses."""

    model_config = ConfigDict(extra="ignore")

    total: int = 0
    page: int = 1
    page_size: int = 20
    error: str = ""  # Non-empty when the request failed (network down, 5xx, etc.)

    @property
    def total_pages(self) -> int:
        """Calculate total number of pages."""
        return max(1, (self.total + self.page_size - 1) // self.page_size)

    @property
    def has_next(self) -> bool:
        """Check if there's a next page."""
        return self.page < self.total_pages

    @property
    def has_prev(self) -> bool:
        """Check if there's a previous page."""
        return self.page > 1


class RunsResponse(PagedResponse):
    """Paginated response for runs list endpoint."""

    runs: list[RunEntity] = []


class ProjectsResponse(PagedResponse):
    """Paginated response for projects list endpoint."""

    projects: list[ProjectModel] = []


class ServicesResponse(PagedResponse):
    """Paginated response for services list endpoint."""

    services: list[ServiceModel] = []


class RowsResponse(PagedResponse):
    """Paginated response for dataset rows endpoint."""

    rows: list[dict] = []


class PreviewResponse(BaseModel):
    """Response for the dataset preview endpoint (not paginated)."""

    model_config = ConfigDict(extra="ignore")

    rows: list[dict] = []
    error: str = ""


class ErrorEventsResponse(PagedResponse):
    """Paginated response for error events endpoint."""

    events: list[ErrorEventEntity] = []
    offset: int = 0
    limit: int = 25


class MutationResponse(BaseModel):
    """Generic response for create/update/delete operations."""

    model_config = ConfigDict(extra="ignore")

    ok: bool = False
    data: dict | None = None
    error: str = ""
    status_code: int = 0


class ScheduledRunsResponse(PagedResponse):
    """Response for scheduled runs list endpoint."""

    scheduled_runs: list[dict] = []


class ExecutionsResponse(PagedResponse):
    """Paginated response for execution history endpoint."""

    runs: list[RunEntity] = []
