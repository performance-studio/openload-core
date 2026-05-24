"""Scheduled runs list page."""

import reflex as rx

from ...shared.components import base_page
from ...states import ScheduledRunsState
from .common import scheduled_run_card


def _skeleton_run_card() -> rx.Component:
    """Skeleton placeholder that matches the shape of scheduled_run_card."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.skeleton(height="1.5rem", width="200px"),
                    rx.hstack(
                        rx.skeleton(height="1.25rem", width="60px"),
                        rx.skeleton(height="1.25rem", width="80px"),
                        spacing="2",
                    ),
                    spacing="1",
                    align="start",
                    width="100%",
                ),
                rx.spacer(),
                rx.skeleton(height="1.25rem", width="55px"),
                width="100%",
                align="center",
                spacing="3",
            ),
            rx.divider(),
            rx.hstack(
                rx.vstack(
                    rx.skeleton(height="0.875rem", width="40px"),
                    rx.skeleton(height="0.875rem", width="110px"),
                    spacing="1",
                ),
                rx.vstack(
                    rx.skeleton(height="0.875rem", width="50px"),
                    rx.skeleton(height="0.875rem", width="90px"),
                    spacing="1",
                ),
                rx.vstack(
                    rx.skeleton(height="0.875rem", width="55px"),
                    rx.skeleton(height="0.875rem", width="130px"),
                    spacing="1",
                ),
                rx.vstack(
                    rx.skeleton(height="0.875rem", width="55px"),
                    rx.skeleton(height="0.875rem", width="130px"),
                    spacing="1",
                ),
                width="100%",
                spacing="4",
                align="start",
            ),
            spacing="3",
            width="100%",
        ),
        width="100%",
    )


@rx.page(route="/scheduled-runs", title="Scheduled Runs", on_load=ScheduledRunsState.on_mount_list)
def scheduled_runs() -> rx.Component:
    """Scheduled runs list page."""
    return base_page(
        rx.vstack(
            # Header
            rx.box(
                rx.vstack(
                    rx.heading("Scheduled Runs", size="7", weight="bold"),
                    rx.text(
                        "Manage your recurring load tests.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="2",
                    align="start",
                ),
                rx.divider(),
                width="100%",
                padding="1.5rem",
            ),
            # Split panel: sidebar + runs list
            rx.hstack(
                # Left sidebar: filters (18% width)
                rx.box(
                    rx.vstack(
                        # Search
                        rx.vstack(
                            rx.text("Search", size="3", weight="bold"),
                            rx.input(
                                value=ScheduledRunsState.search_query,
                                placeholder="Search by name...",
                                on_change=ScheduledRunsState.set_search_query,
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        rx.divider(),
                        # Project filter
                        rx.vstack(
                            rx.text("Project", size="3", weight="bold"),
                            rx.select(
                                ScheduledRunsState.projects_list,
                                value=ScheduledRunsState.filter_project_iid,
                                placeholder="Select a project...",
                                on_change=ScheduledRunsState.on_filter_project,
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        rx.divider(),
                        # Service filter (always visible, disabled when no project selected)
                        rx.vstack(
                            rx.text("Service", size="3", weight="bold"),
                            rx.select(
                                ScheduledRunsState.services_list,
                                value=ScheduledRunsState.filter_service_iid,
                                placeholder=rx.cond(
                                    ScheduledRunsState.filter_project_iid == "all",
                                    "Select a project first",
                                    "Select a service...",
                                ),
                                on_change=ScheduledRunsState.on_filter_service,
                                disabled=ScheduledRunsState.filter_project_iid == "all",
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        rx.divider(),
                        # Status filter
                        rx.vstack(
                            rx.text("Status", size="3", weight="bold"),
                            rx.select(
                                ["all", "active", "inactive"],
                                value=ScheduledRunsState.filter_active,
                                on_change=ScheduledRunsState.set_filter_active,
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        spacing="4",
                        width="100%",
                        align="start",
                    ),
                    width="18%",
                    padding="1.5rem",
                    border_right=f"1px solid {rx.color('gray', 6)}",
                    height="100%",
                    overflow_y="auto",
                ),
                # Right panel: runs list (82% width)
                rx.box(
                    rx.cond(
                        ScheduledRunsState.is_loading,
                        rx.vstack(
                            _skeleton_run_card(),
                            _skeleton_run_card(),
                            _skeleton_run_card(),
                            _skeleton_run_card(),
                            _skeleton_run_card(),
                            spacing="3",
                            width="100%",
                        ),
                        rx.cond(
                            ScheduledRunsState.filtered_scheduled_runs.length() > 0,
                            rx.vstack(
                                rx.foreach(
                                    ScheduledRunsState.filtered_scheduled_runs,
                                    lambda sr: scheduled_run_card(scheduled_run=sr),
                                ),
                                spacing="3",
                                width="100%",
                            ),
                            rx.center(
                                rx.vstack(
                                    rx.text(
                                        "No scheduled runs yet.",
                                        size="3",
                                        color=rx.color("gray", 10),
                                    ),
                                    rx.link(
                                        rx.button("Create Scheduled Run", variant="soft"),
                                        href="/create-test",
                                    ),
                                    spacing="3",
                                    align="center",
                                )
                            ),
                        ),
                    ),
                    width="82%",
                    padding="1.5rem",
                    height="100%",
                    overflow_y="auto",
                    overflow_x="hidden",
                ),
                width="100%",
                height="calc(100vh - 140px)",
                spacing="0",
            ),
            width="100%",
            height="100vh",
            spacing="0",
            overflow="hidden",
        )
    )
