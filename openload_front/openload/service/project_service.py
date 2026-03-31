"""Project and Service service layer."""

from ..external.api_client import ProjectAPIClient


def get_projects() -> list[dict]:
    """Get all projects."""
    return ProjectAPIClient.list_projects()


def get_project(iid: str) -> dict | None:
    """Get a specific project."""
    return ProjectAPIClient.get_project(iid)


def get_services(project_iid: str) -> list[dict]:
    """Get services for a project."""
    return ProjectAPIClient.list_services(project_iid)


def get_service(project_iid: str, service_iid: str) -> dict | None:
    """Get a specific service."""
    return ProjectAPIClient.get_service(project_iid, service_iid)


def create_project(iid: str, name: str, description: str = "") -> dict:
    """Create a new project."""
    return ProjectAPIClient.create_project(
        {"iid": iid, "name": name, "description": description}
    )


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
) -> dict:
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
    return ProjectAPIClient.create_service(project_iid, payload)


def update_project(iid: str, name: str, description: str = "", new_iid: str = "") -> dict:
    """Update an existing project."""
    payload: dict = {"name": name, "description": description}
    if new_iid and new_iid != iid:
        payload["iid"] = new_iid
    return ProjectAPIClient.update_project(iid, payload)


def delete_project(iid: str) -> dict:
    """Delete a project."""
    return ProjectAPIClient.delete_project(iid)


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
) -> dict:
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
    return ProjectAPIClient.update_service(project_iid, service_iid, payload)


def delete_service(project_iid: str, service_iid: str) -> dict:
    """Delete a service."""
    return ProjectAPIClient.delete_service(project_iid, service_iid)
