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
    ) -> dict:
        """Get paginated runs. Returns {runs, total, page, page_size} or empty on error."""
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
            return response.json()
        except httpx.HTTPError:
            return {
                "runs": [],
                "total": 0,
                "page": page,
                "page_size": page_size,
            }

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
    def get_request_stats(cls, run_id: str, scenario_role: str = "") -> list[dict]:
        """Get request statistics for a specific run. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            url = f"{base_url}/api/v1/runs/{run_id}/request-stats"
            if scenario_role:
                url += f"?scenario_role={scenario_role}"
            response = client.get(url)
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def get_error_events(cls, run_id: str, offset: int = 0, limit: int = 100) -> dict:
        """Get paginated error events for a specific run. Returns {events, total, offset, limit} or empty on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            url = f"{base_url}/api/v1/runs/{run_id}/error-events?offset={offset}&limit={limit}"
            response = client.get(url)
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return {"events": [], "total": 0, "offset": offset, "limit": limit}

    @classmethod
    def get_run_progress(cls, run_id: str) -> dict | None:
        """Get live progress snapshot for a running or recently completed test. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/runs/{run_id}/progress", timeout=5.0)
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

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

    @classmethod
    def cancel_run(cls, run_id: str) -> dict | None:
        """Cancel a running test. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(f"{base_url}/api/v1/runs/{run_id}/cancel")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

    @classmethod
    def delete_run(cls, run_id: str) -> dict | None:
        """Delete a test run. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.delete(f"{base_url}/api/v1/runs/{run_id}")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

    @classmethod
    def batch_get_runs(cls, run_ids: list[str]) -> dict[str, dict]:
        """Fetch summary + stats for multiple runs in one request. Returns {run_id: {run, stats}}."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/runs/batch",
                json={"run_ids": run_ids},
            )
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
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
        except httpx.HTTPError:
            return []


class ProjectAPIClient:
    """Client for the OpenLoad projects/services API."""

    @classmethod
    def _get_base_url(cls) -> str:
        return AnalyticsAPIClient._get_base_url()

    @classmethod
    def _get_client(cls) -> httpx.Client:
        return AnalyticsAPIClient._get_client()

    @classmethod
    def list_projects(cls) -> list[dict]:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def list_projects_paginated(cls, page: int = 1, page_size: int = 20) -> dict:
        """Returns {projects, total, page, page_size}."""
        try:
            r = cls._get_client()
            response = r.get(
                f"{cls._get_base_url()}/api/v1/projects",
                params={"page": page, "page_size": page_size},
            )
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return {
                "projects": [],
                "total": 0,
                "page": page,
                "page_size": page_size,
            }

    @classmethod
    def list_services_paginated(
        cls,
        project_iid: str,
        page: int = 1,
        page_size: int = 20,
    ) -> dict:
        """Returns {services, total, page, page_size}."""
        try:
            r = cls._get_client()
            base = cls._get_base_url()
            response = r.get(
                f"{base}/api/v1/projects/{project_iid}/services",
                params={"page": page, "page_size": page_size},
            )
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return {
                "services": [],
                "total": 0,
                "page": page,
                "page_size": page_size,
            }

    @classmethod
    def get_project(cls, iid: str) -> dict | None:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects/{iid}")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

    @classmethod
    def create_project(cls, payload: dict) -> dict:
        try:
            r = cls._get_client()
            response = r.post(f"{cls._get_base_url()}/api/v1/projects", json=payload)
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {"ok": False, "status_code": exc.response.status_code, "error": exc.response.text}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def list_services(cls, project_iid: str) -> list[dict]:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def get_service(cls, project_iid: str, service_iid: str) -> dict | None:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services/{service_iid}")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

    @classmethod
    def create_service(cls, project_iid: str, payload: dict) -> dict:
        try:
            r = cls._get_client()
            response = r.post(
                f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {"ok": False, "status_code": exc.response.status_code, "error": exc.response.text}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def update_project(cls, iid: str, payload: dict) -> dict:
        try:
            r = cls._get_client()
            response = r.put(
                f"{cls._get_base_url()}/api/v1/projects/{iid}",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {"ok": False, "status_code": exc.response.status_code, "error": exc.response.text}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def delete_project(cls, iid: str) -> dict:
        try:
            r = cls._get_client()
            response = r.delete(f"{cls._get_base_url()}/api/v1/projects/{iid}")
            response.raise_for_status()
            return {"ok": True}
        except httpx.HTTPStatusError as exc:
            return {"ok": False, "status_code": exc.response.status_code, "error": exc.response.text}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def update_service(cls, project_iid: str, service_iid: str, payload: dict) -> dict:
        try:
            r = cls._get_client()
            response = r.put(
                f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services/{service_iid}",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            return {"ok": False, "status_code": exc.response.status_code, "error": exc.response.text}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def delete_service(cls, project_iid: str, service_iid: str) -> dict:
        try:
            r = cls._get_client()
            response = r.delete(f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services/{service_iid}")
            response.raise_for_status()
            return {"ok": True}
        except httpx.HTTPStatusError as exc:
            return {"ok": False, "status_code": exc.response.status_code, "error": exc.response.text}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}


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
            "status_code": (response.status_code if response is not None else None),
            "error": response.text if response is not None else str(exc),
        }
    except httpx.HTTPError as exc:
        return {"ok": False, "error": str(exc)}


class ScheduledAPIClient:
    """Client for scheduled runs API."""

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
    def list_scheduled_runs(cls, **filters) -> list[dict]:
        """List scheduled runs. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/scheduled-runs", params=filters)
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def get_scheduled_run(cls, scheduled_run_id: str) -> dict:
        """Get a specific scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return {}

    @classmethod
    def create_scheduled_run(cls, payload: dict) -> dict:
        """Create a new scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(f"{base_url}/api/v1/scheduled-runs", json=payload)
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def delete_scheduled_run(cls, scheduled_run_id: str) -> dict:
        """Delete a scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.delete(f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}")
            response.raise_for_status()
            return {"ok": True}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def toggle_scheduled_run(cls, scheduled_run_id: str, is_active: bool) -> dict:
        """Toggle a scheduled run's active status."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.put(
                f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}/toggle",
                json={"is_active": is_active},
            )
            response.raise_for_status()
            return {"ok": True}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def update_scheduled_run(cls, scheduled_run_id: str, payload: dict) -> dict:
        """Update an existing scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.put(
                f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def get_scheduled_run_executions(cls, scheduled_run_id: str) -> list[dict]:
        """Get all runs executed by a scheduled run."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/scheduled-runs/{scheduled_run_id}/executions")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []


class PrepareDataAPIClient:
    """Client for the prepare-data (datasets) API."""

    @classmethod
    def _get_base_url(cls) -> str:
        """Get or cache the base URL."""
        return AnalyticsAPIClient._get_base_url()

    @classmethod
    def _get_client(cls) -> httpx.Client:
        """Get or create shared HTTP client."""
        return AnalyticsAPIClient._get_client()

    @classmethod
    def list_datasets(cls, **filters) -> list[dict]:
        """Get list of datasets. Returns empty list on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/datasets", params=filters)
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return []

    @classmethod
    def get_dataset(cls, dataset_id: str) -> dict | None:
        """Get a specific dataset. Returns None on error."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(f"{base_url}/api/v1/datasets/{dataset_id}")
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return None

    @classmethod
    def create_dataset(cls, payload: dict) -> dict:
        """Create a new dataset."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/datasets",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def update_dataset(cls, dataset_id: str, payload: dict) -> dict:
        """Update an existing dataset."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.put(
                f"{base_url}/api/v1/datasets/{dataset_id}",
                json=payload,
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def delete_dataset(cls, dataset_id: str) -> dict:
        """Delete a dataset."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.delete(f"{base_url}/api/v1/datasets/{dataset_id}")
            response.raise_for_status()
            return {"ok": True}
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def execute_dataset(cls, dataset_id: str) -> dict:
        """Execute a dataset (run requests and collect rows)."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/datasets/{dataset_id}/execute",
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def preview_dataset(cls, dataset_id: str) -> dict:
        """Preview dataset execution (run once, don't save)."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/datasets/{dataset_id}/preview",
            )
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError as exc:
            return {"rows": [], "error": str(exc)}

    @classmethod
    def regenerate_dataset(cls, dataset_id: str) -> dict:
        """Regenerate dataset rows with same config."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/datasets/{dataset_id}/regenerate",
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def clone_dataset(cls, dataset_id: str) -> dict:
        """Clone a dataset to create a copy."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.post(
                f"{base_url}/api/v1/datasets/{dataset_id}/clone",
            )
            response.raise_for_status()
            return {"ok": True, "data": response.json()}
        except httpx.HTTPStatusError as exc:
            response = exc.response
            return {
                "ok": False,
                "status_code": response.status_code if response else None,
                "error": response.text if response else str(exc),
            }
        except httpx.HTTPError as exc:
            return {"ok": False, "error": str(exc)}

    @classmethod
    def get_rows(cls, dataset_id: str, page: int = 1, page_size: int = 100) -> dict:
        """Get paginated rows from a dataset."""
        try:
            client = cls._get_client()
            base_url = cls._get_base_url()
            response = client.get(
                f"{base_url}/api/v1/datasets/{dataset_id}/rows",
                params={"page": page, "page_size": page_size},
            )
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError:
            return {"rows": [], "total": 0, "page": page, "page_size": page_size}
