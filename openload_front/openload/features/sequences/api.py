import os
import httpx


class SequenceAPIClient:
    _base_url: str | None = None
    _client: httpx.Client | None = None

    @classmethod
    def _get_base_url(cls) -> str:
        if cls._base_url is None:
            cls._base_url = os.getenv("BACKEND_URL", "http://openload-backend:8182")
        return cls._base_url

    @classmethod
    def _get_client(cls) -> httpx.Client:
        if cls._client is None:
            cls._client = httpx.Client(timeout=30.0)
        return cls._client

    @classmethod
    def list_sequences(cls, project_iid: str | None = None, service_iid: str | None = None) -> dict:
        """List all sequences with optional filters. Returns {"ok": bool, "data": [...], "error": ...}"""
        try:
            params = {}
            if project_iid:
                params["project_iid"] = project_iid
            if service_iid:
                params["service_iid"] = service_iid
            response = cls._get_client().get(
                f"{cls._get_base_url()}/api/v1/sequences", params=params
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {
                "ok": False,
                "status_code": exc.response.status_code if exc.response else None,
                "error": exc.response.text if exc.response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def get_sequence(cls, sequence_id: str) -> dict:
        """Get a single sequence by ID. Returns {"ok": bool, "data": {...}, "error": ...}"""
        try:
            response = cls._get_client().get(
                f"{cls._get_base_url()}/api/v1/sequences/{sequence_id}"
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {
                "ok": False,
                "status_code": exc.response.status_code if exc.response else None,
                "error": exc.response.text if exc.response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def create_sequence(cls, payload: dict) -> dict:
        """Create a new sequence."""
        try:
            response = cls._get_client().post(
                f"{cls._get_base_url()}/api/v1/sequences", json=payload
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {
                "ok": False,
                "status_code": exc.response.status_code if exc.response else None,
                "error": exc.response.text if exc.response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def update_sequence(cls, sequence_id: str, payload: dict) -> dict:
        """Update an existing sequence."""
        try:
            response = cls._get_client().put(
                f"{cls._get_base_url()}/api/v1/sequences/{sequence_id}", json=payload
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {
                "ok": False,
                "status_code": exc.response.status_code if exc.response else None,
                "error": exc.response.text if exc.response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def delete_sequence(cls, sequence_id: str) -> dict:
        """Delete a sequence."""
        try:
            cls._get_client().delete(
                f"{cls._get_base_url()}/api/v1/sequences/{sequence_id}"
            ).raise_for_status()
            return {"ok": True}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def run_sequence(cls, sequence_id: str, payload: dict) -> dict:
        """Run a sequence with load configuration."""
        try:
            response = cls._get_client().post(
                f"{cls._get_base_url()}/api/v1/sequences/{sequence_id}/run",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {
                "ok": False,
                "status_code": exc.response.status_code if exc.response else None,
                "error": exc.response.text if exc.response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}
