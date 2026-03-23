"""HTTP client for OpenLoad analytics API."""

import os

import httpx


class AnalyticsAPIClient:
    """Client for the OpenLoad analytics API."""

    _base_url: str | None = None
    _client: httpx.Client | None = None

    @classmethod
    def _get_base_url(cls) -> str:
        """Get or cache the base URL."""
        if cls._base_url is None:
            cls._base_url = os.getenv(
                "BACKEND_URL",
                "http://openload-backend:8182",
            )
        return cls._base_url

    @classmethod
    def _get_client(cls) -> httpx.Client:
        """Get or create shared HTTP client."""
        if cls._client is None:
            cls._client = httpx.Client(timeout=30.0)
        return cls._client

    @classmethod
    def get_runs(cls) -> list[dict]:
        """Get all runs. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def get_run(cls, run_id: str) -> dict | None:
        """Get a specific run by ID. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

    @classmethod
    def get_run_history(cls, run_id: str) -> list[dict]:
        """Get history data for a specific run. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}/history")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def get_request_stats(cls, run_id: str) -> list[dict]:
        """Get request statistics for a specific run. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}/request-stats")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def create_run(cls, payload: dict) -> dict | None:
        """Create a new run request. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/runs",
                json=payload,
            )
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None


def create_run_safe(payload: dict) -> dict:
    """Create a run request and return structured error details on failure."""
    try:
        data = AnalyticsAPIClient.create_run(payload)
        if data is not None:
            return {"ok": True, "data": data}
        return {"ok": False, "error": "Unknown API error"}
    except httpx.HTTPStatusError as exc:
        response = exc.response
        return {
            "ok": False,
            "status_code": (
                response.status_code if response is not None else None
            ),
            "error": response.text if response is not None else str(exc),
        }
    except httpx.HTTPError as exc:
        return {"ok": False, "error": str(exc)}
