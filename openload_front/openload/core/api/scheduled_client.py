"""Scheduled runs API client."""

import logging

import httpx

from ...shared.models import (
    MutationResponse,
    ScheduledRunEntity,
)
from ...shared.models.response import ExecutionsResponse
from ._base import BaseAPIClient

logger = logging.getLogger(__name__)


class ScheduledAPIClient(BaseAPIClient):
    """Client for scheduled runs API."""

    @classmethod
    def list_scheduled_runs(cls, **filters) -> list[ScheduledRunEntity]:
        """List scheduled runs. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/scheduled-runs", params=filters)
            response.raise_for_status()
            return [ScheduledRunEntity.model_validate(r) for r in response.json()]
        except httpx.HTTPError as exc:
            logger.warning("list_scheduled_runs failed: %s", exc)
            return []

    @classmethod
    def get_scheduled_run(cls, scheduled_run_id: str) -> ScheduledRunEntity | None:
        """Get a specific scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}")
            response.raise_for_status()
            return ScheduledRunEntity.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_scheduled_run(%s) failed: %s", scheduled_run_id, exc)
            return None

    @classmethod
    def create_scheduled_run(cls, payload: dict) -> MutationResponse:
        """Create a new scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(f"{base_url}/api/v1/scheduled-runs", json=payload)
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return MutationResponse(
                ok=False,
                status_code=response.status_code if response else None,
                error=response.text if response else str(exc),
            )
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def delete_scheduled_run(cls, scheduled_run_id: str) -> MutationResponse:
        """Delete a scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.delete(f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}")
            response.raise_for_status()
            return MutationResponse(ok=True)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def toggle_scheduled_run(cls, scheduled_run_id: str, is_active: bool) -> MutationResponse:
        """Toggle a scheduled run's active status. Returns updated entity in data on success."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.put(
                f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}/toggle",
                json={"is_active": is_active},
            )
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def update_scheduled_run(cls, scheduled_run_id: str, payload: dict) -> MutationResponse:
        """Update an existing scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.put(
                f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}",
                json=payload,
            )
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return MutationResponse(
                ok=False,
                status_code=response.status_code if response else None,
                error=response.text if response else str(exc),
            )
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def get_scheduled_run_executions(
        cls, scheduled_run_id: str, page: int = 1, page_size: int = 10
    ) -> ExecutionsResponse:
        """Get paginated execution history for a scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(
                f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}/executions",
                params={"page": page, "page_size": page_size},
            )
            response.raise_for_status()
            return ExecutionsResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_scheduled_run_executions(%s) failed: %s", scheduled_run_id, exc)
            return ExecutionsResponse(page=page, page_size=page_size, error=str(exc))
