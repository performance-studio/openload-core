"""Project and Service service layer."""

from ...shared.models.response import MutationResponse, ProjectsResponse
from ..api import ProjectAPIClient

# Simple in-memory cache for projects
_projects_cache: dict = {"data": None, "loaded": False}


def get_projects(use_cache: bool = True) -> list[dict]:
    """Get all projects.

    Args:
        use_cache: If True, use cached projects if available. If False, refresh from API.
    """
    if use_cache and _projects_cache["loaded"] and _projects_cache["data"] is not None:
        return _projects_cache["data"]

    projects = ProjectAPIClient.list_projects()
    _projects_cache["data"] = projects
    _projects_cache["loaded"] = True
    return projects


def invalidate_projects_cache():
    """Invalidate the projects cache."""
    _projects_cache["data"] = None
    _projects_cache["loaded"] = False


def list_projects_paginated(page: int = 1, page_size: int = 20) -> ProjectsResponse:
    """Get paginated projects list with typed response."""
    return ProjectAPIClient.list_projects_paginated(page=page, page_size=page_size)


def get_project(iid: str):
    """Get a specific project."""
    return ProjectAPIClient.get_project(iid)


def get_services(project_iid: str):
    """Get services for a project."""
    return ProjectAPIClient.list_services(project_iid)


def get_service(project_iid: str, service_iid: str):
    """Get a specific service."""
    return ProjectAPIClient.get_service(project_iid, service_iid)


def create_project(iid: str, name: str, description: str = "") -> MutationResponse:
    """Create a new project."""
    result = ProjectAPIClient.create_project({"iid": iid, "name": name, "description": description})
    invalidate_projects_cache()
    return result


def create_service(
    project_iid: str,
    iid: str,
    name: str,
    description: str,
    protocol: str,
    http_base_url: str,
    grpc_base_url: str,
    http_urls: list[dict],
    grpc_methods: list[dict],
) -> MutationResponse:
    """Create a new service."""
    payload: dict = {
        "iid": iid,
        "name": name,
        "description": description,
        "protocol": protocol,
    }
    if http_base_url:
        payload["http_base_url"] = http_base_url
    if grpc_base_url:
        payload["grpc_base_url"] = grpc_base_url
    if http_urls:
        payload["http_urls"] = http_urls
    if grpc_methods:
        payload["grpc_methods"] = grpc_methods
    result = ProjectAPIClient.create_service(project_iid, payload)
    invalidate_projects_cache()
    return result


def update_project(iid: str, name: str, description: str = "", new_iid: str = "") -> MutationResponse:
    """Update an existing project."""
    payload: dict = {"name": name, "description": description}
    if new_iid and new_iid != iid:
        payload["iid"] = new_iid
    result = ProjectAPIClient.update_project(iid, payload)
    invalidate_projects_cache()
    return result


def delete_project(iid: str) -> MutationResponse:
    """Delete a project."""
    result = ProjectAPIClient.delete_project(iid)
    invalidate_projects_cache()
    return result


def update_service(
    project_iid: str,
    service_iid: str,
    name: str,
    description: str,
    protocol: str,
    http_base_url: str,
    grpc_base_url: str,
    http_urls: list[dict],
    grpc_methods: list[dict],
    new_iid: str = "",
) -> MutationResponse:
    """Update an existing service."""
    payload: dict = {
        "name": name,
        "description": description,
        "protocol": protocol,
    }
    if new_iid and new_iid != service_iid:
        payload["iid"] = new_iid
    if http_base_url:
        payload["http_base_url"] = http_base_url
    if grpc_base_url:
        payload["grpc_base_url"] = grpc_base_url
    if http_urls:
        payload["http_urls"] = http_urls
    if grpc_methods:
        payload["grpc_methods"] = grpc_methods
    result = ProjectAPIClient.update_service(project_iid, service_iid, payload)
    invalidate_projects_cache()
    return result


def delete_service(project_iid: str, service_iid: str) -> MutationResponse:
    """Delete a service."""
    result = ProjectAPIClient.delete_service(project_iid, service_iid)
    invalidate_projects_cache()
    return result
