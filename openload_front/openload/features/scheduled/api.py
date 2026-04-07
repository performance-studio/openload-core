"""Scheduled runs feature API wrapper."""

from ...core.api.client import ScheduledAPIClient


def list_scheduled_runs(**params) -> list[dict] | None:
    """List all scheduled runs, optionally filtered."""
    return ScheduledAPIClient.list_scheduled_runs(**params)


def get_scheduled_run(run_id: str) -> dict | None:
    """Get a specific scheduled run by ID."""
    return ScheduledAPIClient.get_scheduled_run(run_id)


def create_scheduled_run(payload: dict) -> dict:
    """Create a new scheduled run."""
    return ScheduledAPIClient.create_scheduled_run(payload)


def toggle_scheduled_run(scheduled_run_id: str, is_active: bool) -> dict:
    """Toggle a scheduled run's active status."""
    return ScheduledAPIClient.toggle_scheduled_run(scheduled_run_id, is_active)


def delete_scheduled_run(scheduled_run_id: str) -> dict:
    """Delete a scheduled run."""
    return ScheduledAPIClient.delete_scheduled_run(scheduled_run_id)


def get_scheduled_run_executions(scheduled_run_id: str) -> list[dict] | None:
    """Get execution history for a scheduled run."""
    return ScheduledAPIClient.get_scheduled_run_executions(scheduled_run_id)
