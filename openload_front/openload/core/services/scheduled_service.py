"""Service layer for scheduled runs."""

from ...shared.models.response import ExecutionsResponse, MutationResponse
from ..api import ScheduledAPIClient


def list_scheduled_runs(**filters) -> list:
    """Get all scheduled runs matching the filters."""
    return ScheduledAPIClient.list_scheduled_runs(**filters)


def get_scheduled_run(scheduled_run_id: str):
    """Get a specific scheduled run by ID."""
    return ScheduledAPIClient.get_scheduled_run(scheduled_run_id)


def get_scheduled_run_executions(scheduled_run_id: str, page: int = 1, page_size: int = 10) -> ExecutionsResponse:
    """Get paginated execution history for a scheduled run."""
    return ScheduledAPIClient.get_scheduled_run_executions(scheduled_run_id, page=page, page_size=page_size)


def toggle_scheduled_run(scheduled_run_id: str, is_active: bool) -> MutationResponse:
    """Enable or disable a scheduled run."""
    return ScheduledAPIClient.toggle_scheduled_run(scheduled_run_id, is_active)


def delete_scheduled_run(scheduled_run_id: str) -> MutationResponse:
    """Delete a scheduled run."""
    return ScheduledAPIClient.delete_scheduled_run(scheduled_run_id)


def create_scheduled_run(payload: dict) -> MutationResponse:
    """Create a new scheduled run."""
    return ScheduledAPIClient.create_scheduled_run(payload)


def update_scheduled_run(scheduled_run_id: str, payload: dict) -> MutationResponse:
    """Update an existing scheduled run."""
    return ScheduledAPIClient.update_scheduled_run(scheduled_run_id, payload)
