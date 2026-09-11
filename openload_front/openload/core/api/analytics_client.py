"""Analytics API client."""

import logging

import httpx

from ...shared.models import (
    BatchRunItem,
    ErrorEventsResponse,
    HistoryDataEntity,
    MutationResponse,
    RequestStatEntity,
    RunEntity,
    RunProgressEntity,
    RunsResponse,
)
from ._base import BaseAPIClient

logger = logging.getLogger(__name__)


class AnalyticsAPIClient(BaseAPIClient):
    """Client for the OpenLoad analytics API."""

    @classmethod
    def get_runs(
        cls,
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
        """Get paginated runs. Returns RunsResponse or empty on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            params: dict = {
                "page": page,
                "page_size": page_size,
                "sort_by": sort_by,
                "sort_order": sort_order,
            }
            if search:
                params["search"] = search
            if status:
                params["status"] = status
            if project_iid:
                params["project_iid"] = project_iid
            if service_iid:
                params["service_iid"] = service_iid
            if run_type:
                params["run_type"] = run_type
            if kind:
                params["kind"] = kind
            response = client.get(f"{base_url}/api/v1/runs", params=params)
            response.raise_for_status()
            return RunsResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_runs failed: %s", exc)
            return RunsResponse(runs=[], total=0, page=page, page_size=page_size, error=str(exc))

    @classmethod
    def get_run(cls, run_id: str) -> RunEntity | None:
        """Get a specific run by ID. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}")
            response.raise_for_status()
            return RunEntity.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_run(%s) failed: %s", run_id, exc)
            return None

    @classmethod
    def get_run_history(cls, run_id: str) -> list[HistoryDataEntity]:
        """Get history data for a specific run. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}/history")
            response.raise_for_status()
            return [HistoryDataEntity.model_validate(i) for i in response.json()]
        except httpx.HTTPError as exc:
            logger.warning("get_run_history(%s) failed: %s", run_id, exc)
            return []

    @classmethod
    def get_run_shards(cls, run_id: str) -> list[dict]:
        """Get the per-shard breakdown of a distributed run.

        Returns an empty list both for a single-process run and on error: the
        caller only uses this to decide whether to draw a panel, and a run that
        simply was not distributed is not a failure worth surfacing.
        """
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}/shards")
            response.raise_for_status()
            payload = response.json()
            if not payload.get("distributed"):
                return []
            shards = payload.get("shards") or []
            return shards if isinstance(shards, list) else []
        except httpx.HTTPError as exc:
            logger.warning("get_run_shards(%s) failed: %s", run_id, exc)
            return []

    @classmethod
    def get_request_stats(cls, run_id: str, scenario_role: str = "") -> list[RequestStatEntity]:
        """Get request statistics for a specific run. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            url = f"{base_url}/api/v1/runs/{run_id}/request-stats"
            if scenario_role:
                url += f"?scenario_role={scenario_role}"
            response = client.get(url)
            response.raise_for_status()
            return [RequestStatEntity.model_validate(i) for i in response.json()]
        except httpx.HTTPError as exc:
            logger.warning("get_request_stats(%s) failed: %s", run_id, exc)
            return []

    @classmethod
    def get_error_events(cls, run_id: str, offset: int = 0, limit: int = 100) -> ErrorEventsResponse:
        """Get paginated error events for a specific run. Returns ErrorEventsResponse or empty on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            url = f"{base_url}/api/v1/runs/{run_id}/error-events?offset={offset}&limit={limit}"
            response = client.get(url)
            response.raise_for_status()
            return ErrorEventsResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_error_events(%s) failed: %s", run_id, exc)
            return ErrorEventsResponse(events=[], total=0, offset=offset, limit=limit, error=str(exc))

    @classmethod
    def get_run_progress(cls, run_id: str) -> RunProgressEntity | None:
        """Get live progress snapshot for a running or recently completed test. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}/progress", timeout=5.0)
            response.raise_for_status()
            return RunProgressEntity.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_run_progress(%s) failed: %s", run_id, exc)
            return None

    @classmethod
    def create_run(cls, payload: dict) -> RunEntity | None:
        """Create a new run request. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/runs",
                json=payload,
            )
            response.raise_for_status()
            return RunEntity.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("create_run failed: %s", exc)
            return None

    @classmethod
    def cancel_run(cls, run_id: str) -> MutationResponse:
        """Cancel a running test. Returns MutationResponse or error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(f"{base_url}/api/v1/runs/{run_id}/cancel")
            response.raise_for_status()
            return MutationResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("cancel_run(%s) failed: %s", run_id, exc)
            return MutationResponse()

    @classmethod
    def delete_run(cls, run_id: str) -> MutationResponse:
        """Delete a test run. Returns MutationResponse or error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.delete(f"{base_url}/api/v1/runs/{run_id}")
            response.raise_for_status()
            return MutationResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("delete_run(%s) failed: %s", run_id, exc)
            return MutationResponse()

    @classmethod
    def batch_get_runs(cls, run_ids: list[str]) -> dict[str, BatchRunItem]:
        """Fetch summary + stats for multiple runs in one request. Returns {run_id: BatchRunItem}."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/runs/batch",
                json={"run_ids": run_ids},
            )
            response.raise_for_status()
            return {k: BatchRunItem.model_validate(v) for k, v in response.json().items()}
        except httpx.HTTPError as exc:
            logger.warning("batch_get_runs failed: %s", exc)
            return {}

    @classmethod
    def expand_run_ranges(cls, ranges: str) -> list[str]:
        """Expand a compact ranges string (e.g. 'run_A-run_B,run_C') to a full list of run IDs."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/runs/expand-ranges",
                json={"ranges": ranges},
            )
            response.raise_for_status()
            return response.json().get("run_ids", [])
        except httpx.HTTPError as exc:
            logger.warning("expand_run_ranges failed: %s", exc)
            return []


def create_run_safe(payload: dict) -> MutationResponse:
    """Create a run request and return structured error details on failure."""
    data = AnalyticsAPIClient.create_run(payload)
    if data is not None:
        return MutationResponse(ok=True, data=data.model_dump())
    return MutationResponse(ok=False, error="Request failed — check backend logs")
