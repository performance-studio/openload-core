"""App info API client."""

import logging

from ._base import BaseAPIClient

logger = logging.getLogger(__name__)


class AppInfoAPIClient(BaseAPIClient):
    """Client for the /api/v1/app-info endpoint."""

    @classmethod
    def get_app_info(cls) -> dict:
        """Fetch app info / health metrics. Returns empty dict on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            resp = client.get(f"{base_url}/api/v1/app-info")
            resp.raise_for_status()
            return resp.json()
        except Exception as exc:
            logger.warning("app-info fetch failed: %s", exc)
            return {}
