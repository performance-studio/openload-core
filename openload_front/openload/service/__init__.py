"""Data services for OpenLoad frontend.

DEPRECATED: This module re-exports from core.services for backward compatibility.
New code should import directly from openload.core.services.
"""

from ..core.services import (
    get_history_data,
    get_request_stats,
    get_run,
    get_runs,
    get_projects,
    get_project,
    create_project,
    get_services,
    get_service,
    create_service,
)

__all__ = [
    "get_runs",
    "get_run",
    "get_history_data",
    "get_request_stats",
    "get_projects",
    "get_project",
    "create_project",
    "get_services",
    "get_service",
    "create_service",
]
