"""Service API calls."""

from ...core.services.project_service import (
    get_services,
    get_service,
    create_service,
    update_service,
    delete_service,
)

__all__ = ["get_services", "get_service", "create_service", "update_service", "delete_service"]
