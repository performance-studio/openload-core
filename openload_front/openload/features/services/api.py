"""Service API calls."""

from ...core.services.project_service import (
    create_service,
    delete_service,
    get_service,
    get_services,
    update_service,
)

__all__ = ["create_service", "delete_service", "get_service", "get_services", "update_service"]
