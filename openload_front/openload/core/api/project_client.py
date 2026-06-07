"""Project and services API client."""

import logging

import httpx

from ...shared.models import (
    MutationResponse,
    ProjectsResponse,
    ServicesResponse,
)
from ..entities.project_models import ProjectModel, ServiceModel
from ._base import BaseAPIClient

logger = logging.getLogger(__name__)


class ProjectAPIClient(BaseAPIClient):
    """Client for the OpenLoad projects/services API."""

    @classmethod
    def list_projects(cls) -> list[ProjectModel]:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects")
            response.raise_for_status()
            return [ProjectModel.model_validate(p) for p in response.json()]
        except httpx.HTTPError as exc:
            logger.warning("list_projects failed: %s", exc)
            return []

    @classmethod
    def list_projects_paginated(cls, page: int = 1, page_size: int = 20) -> ProjectsResponse:
        """Returns ProjectsResponse."""
        try:
            r = cls._get_client()
            response = r.get(
                f"{cls._get_base_url()}/api/v1/projects",
                params={"page": page, "page_size": page_size},
            )
            response.raise_for_status()
            return ProjectsResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("list_projects_paginated failed: %s", exc)
            return ProjectsResponse(projects=[], total=0, page=page, page_size=page_size, error=str(exc))

    @classmethod
    def list_services_paginated(
        cls,
        project_iid: str,
        page: int = 1,
        page_size: int = 20,
    ) -> ServicesResponse:
        """Returns ServicesResponse."""
        try:
            r = cls._get_client()
            base = cls._get_base_url()
            response = r.get(
                f"{base}/api/v1/projects/{project_iid}/services",
                params={"page": page, "page_size": page_size},
            )
            response.raise_for_status()
            return ServicesResponse.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("list_services_paginated(%s) failed: %s", project_iid, exc)
            return ServicesResponse(services=[], total=0, page=page, page_size=page_size, error=str(exc))

    @classmethod
    def get_project(cls, iid: str) -> ProjectModel | None:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects/{iid}")
            response.raise_for_status()
            return ProjectModel.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_project(%s) failed: %s", iid, exc)
            return None

    @classmethod
    def create_project(cls, payload: dict) -> MutationResponse:
        try:
            r = cls._get_client()
            response = r.post(f"{cls._get_base_url()}/api/v1/projects", json=payload)
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPStatusError as exc:
            return MutationResponse(ok=False, status_code=exc.response.status_code, error=exc.response.text)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def list_services(cls, project_iid: str) -> list[ServiceModel]:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services")
            response.raise_for_status()
            return [ServiceModel.model_validate(s) for s in response.json()]
        except httpx.HTTPError as exc:
            logger.warning("list_services(%s) failed: %s", project_iid, exc)
            return []

    @classmethod
    def get_service(cls, project_iid: str, service_iid: str) -> ServiceModel | None:
        try:
            r = cls._get_client()
            response = r.get(f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services/{service_iid}")
            response.raise_for_status()
            return ServiceModel.model_validate(response.json())
        except httpx.HTTPError as exc:
            logger.warning("get_service(%s/%s) failed: %s", project_iid, service_iid, exc)
            return None

    @classmethod
    def create_service(cls, project_iid: str, payload: dict) -> MutationResponse:
        try:
            r = cls._get_client()
            response = r.post(
                f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services",
                json=payload,
            )
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPStatusError as exc:
            return MutationResponse(ok=False, status_code=exc.response.status_code, error=exc.response.text)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def update_project(cls, iid: str, payload: dict) -> MutationResponse:
        try:
            r = cls._get_client()
            response = r.put(
                f"{cls._get_base_url()}/api/v1/projects/{iid}",
                json=payload,
            )
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPStatusError as exc:
            return MutationResponse(ok=False, status_code=exc.response.status_code, error=exc.response.text)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def delete_project(cls, iid: str) -> MutationResponse:
        try:
            r = cls._get_client()
            response = r.delete(f"{cls._get_base_url()}/api/v1/projects/{iid}")
            response.raise_for_status()
            return MutationResponse(ok=True)
        except httpx.HTTPStatusError as exc:
            return MutationResponse(ok=False, status_code=exc.response.status_code, error=exc.response.text)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def update_service(cls, project_iid: str, service_iid: str, payload: dict) -> MutationResponse:
        try:
            r = cls._get_client()
            response = r.put(
                f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services/{service_iid}",
                json=payload,
            )
            response.raise_for_status()
            return MutationResponse(ok=True, data=response.json())
        except httpx.HTTPStatusError as exc:
            return MutationResponse(ok=False, status_code=exc.response.status_code, error=exc.response.text)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))

    @classmethod
    def delete_service(cls, project_iid: str, service_iid: str) -> MutationResponse:
        try:
            r = cls._get_client()
            response = r.delete(f"{cls._get_base_url()}/api/v1/projects/{project_iid}/services/{service_iid}")
            response.raise_for_status()
            return MutationResponse(ok=True)
        except httpx.HTTPStatusError as exc:
            return MutationResponse(ok=False, status_code=exc.response.status_code, error=exc.response.text)
        except httpx.HTTPError as exc:
            return MutationResponse(ok=False, error=str(exc))
