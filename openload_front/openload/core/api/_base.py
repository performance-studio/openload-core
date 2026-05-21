"""Shared HTTP client utilities."""

import os
import threading

from typing import ClassVar

import httpx


class BaseAPIClient:
    """Base class for API clients with shared HTTP utilities.

    Each concrete subclass (AnalyticsAPIClient, ProjectAPIClient, …) gets its own
    class-level _client and _base_url because Python attribute assignment on a subclass
    creates a new attribute that shadows the parent's — the ClassVar annotations make
    this shadowing intent explicit.
    """

    _base_url: ClassVar[str | None] = None
    _client: ClassVar[httpx.Client | None] = None
    _lock: ClassVar[threading.Lock] = threading.Lock()

    @classmethod
    def _get_base_url(cls) -> str:
        if cls._base_url is None:
            cls._base_url = os.getenv(
                "BACKEND_URL",
                "http://openload-backend:8182",
            )
        return cls._base_url

    @classmethod
    def _get_client(cls) -> httpx.Client:
        """Return the per-subclass shared HTTP client, creating it on first use."""
        if cls._client is None:
            with cls._lock:
                if cls._client is None:
                    cls._client = httpx.Client(
                        timeout=30.0,
                        # Explicit pool limits prevent exhaustion under heavy live-poll load.
                        # 20 keepalive connections per subclass covers analytics + project
                        # calls; 40 total gives headroom across all four client subclasses.
                        limits=httpx.Limits(
                            max_connections=40,
                            max_keepalive_connections=20,
                        ),
                    )
        return cls._client
