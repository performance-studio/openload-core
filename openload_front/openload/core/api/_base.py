"""Shared HTTP client utilities."""

import os

import httpx


class BaseAPIClient:
    """Base class for API clients with shared HTTP utilities."""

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
