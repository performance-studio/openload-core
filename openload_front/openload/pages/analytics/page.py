import reflex as rx

from ...shared.components import base_page
from ...shared.constants.filters import FilterValue, Protocol, RunStatus, SortField
from ...states import AnalyticsState
from ...states.compare_selection_state import CompareSelectionState
from .common import run_card


def sidebar_filters() -> rx.Component:
    """Sidebar with filters and controls."""
    return rx.box(
        rx.vstack(
            # Search
            rx.input(
                placeholder="Search tests...",
                value=AnalyticsState.search_query,
                on_change=AnalyticsState.set_search_query,
                width="100%",
                size="2",
            ),
            rx.divider(),
            # Project select
            rx.vstack(
                rx.text("Project", size="2", weight="bold"),
                rx.select(
                    AnalyticsState.projects_list,
                    value=AnalyticsState.filter_project_iid,
                    on_change=lambda iid: AnalyticsState.on_filter_project(iid),
                    placeholder="All projects",
                    width="100%",
                    size="2",
                ),
                width="100%",
                spacing="2",
            ),
            # Service select (appears when project selected)
            rx.cond(
                AnalyticsState.filter_project_iid != "all",
                rx.vstack(
                    rx.text("Service", size="2", weight="bold"),
                    rx.select(
                        AnalyticsState.services_list,
                        value=AnalyticsState.filter_service_iid,
                        on_change=lambda iid: AnalyticsState.on_filter_service(iid),
                        width="100%",
                        size="2",
                    ),
                    width="100%",
                    spacing="2",
                ),
                rx.box(),
            ),
            rx.divider(),
            # Status select
            rx.vstack(
                rx.text("Status", size="2", weight="bold"),
                rx.select(
                    [FilterValue.ALL, *RunStatus.all()],
                    value=AnalyticsState.filter_status,
                    on_change=AnalyticsState.set_filter_status,
                    width="100%",
                    size="2",
                ),
                width="100%",
                spacing="2",
            ),
            rx.divider(),
            # Run type filter
            rx.vstack(
                rx.text("Type", size="2", weight="bold"),
                rx.select(
                    ["all", "usual", "sched"],
                    value=AnalyticsState.filter_run_type,
                    on_change=AnalyticsState.set_filter_run_type,
                    width="100%",
                    size="2",
                ),
                width="100%",
                spacing="2",
            ),
            rx.divider(),
            # Protocol filter
            rx.vstack(
                rx.text("Protocol", size="2", weight="bold"),
                rx.select(
                    [FilterValue.ALL, *Protocol.all()],
                    value=AnalyticsState.filter_kind,
                    on_change=AnalyticsState.set_filter_kind,
                    width="100%",
                    size="2",
                ),
                width="100%",
                spacing="2",
            ),
            rx.divider(),
            # Sort by
            rx.vstack(
                rx.text("Sort by", size="2", weight="bold"),
                rx.select(
                    [SortField.CREATED_AT, SortField.NAME, SortField.STATUS],
                    value=AnalyticsState.sort_by,
                    on_change=AnalyticsState.set_sort_by,
                    placeholder="Date Created",
                    width="100%",
                    size="2",
                ),
                width="100%",
                spacing="2",
            ),
            # Order
            rx.vstack(
                rx.text("Order", size="2", weight="bold"),
                rx.select(
                    ["desc", "asc"],
                    value=AnalyticsState.sort_order,
                    on_change=AnalyticsState.set_sort_order,
                    placeholder="Descending",
                    width="100%",
                    size="2",
                ),
                width="100%",
                spacing="2",
            ),
            spacing="4",
            width="100%",
        ),
        width="18%",
        height="100%",
        padding="1.5rem",
        border_right=f"1px solid {rx.color('gray', 6)}",
        overflow_y="auto",
    )


@rx.page(route="/analytics", title="Analytics")
def analytics() -> rx.Component:
    return base_page(
        rx.box(
            rx.vstack(
                # Header
                rx.box(
                    rx.vstack(
                        rx.heading("Analytics", size="7", weight="bold"),
                        rx.text("View and analyze load test results", size="3", color=rx.color("gray", 11)),
                        spacing="2",
                        align="start",
                    ),
                    rx.divider(),
                    width="100%",
                    padding="1.5rem",
                ),
                # Split panel: sidebar + cards
                rx.hstack(
                    sidebar_filters(),
                    # Cards panel
                    rx.box(
                        rx.vstack(
                            rx.foreach(
                                AnalyticsState.paginated_runs_var,
                                lambda run: run_card(
                                    run=run,
                                    back_url=(AnalyticsState.current_page_url_encoded),
                                ),
                            ),
                            width="100%",
                            spacing="4",
                        ),
                        rx.box(
                            rx.hstack(
                                rx.button(
                                    "← Previous",
                                    on_click=AnalyticsState.prev_page,
                                    is_disabled=(~AnalyticsState.has_prev_page),
                                    size="1",
                                ),
                                rx.text(
                                    rx.cond(
                                        AnalyticsState.total_pages > 0,
                                        f"Page {AnalyticsState.current_page} / {AnalyticsState.total_pages}",
                                        "No results",
                                    ),
                                    size="2",
                                ),
                                rx.button(
                                    "Next →",
                                    on_click=AnalyticsState.next_page,
                                    is_disabled=(~AnalyticsState.has_next_page),
                                    size="1",
                                ),
                                spacing="2",
                                justify="center",
                            ),
                            position="sticky",
                            bottom="1.5em",
                            z_index="40",
                            padding_y="1rem",
                            width="100%",
                            display="flex",
                            justify_content="center",
                        ),
                        width="100%",
                        height="100%",
                        padding="1.5rem",
                        overflow_y="auto",
                        overflow_x="hidden",
                        display="flex",
                        flex_direction="column",
                    ),
                    width="100%",
                    height="calc(100vh - 130px)",
                    spacing="0",
                ),
                width="100%",
                height="100vh",
                spacing="0",
                overflow="hidden",
                on_mount=[AnalyticsState.on_mount, CompareSelectionState.clear_selection],
            ),
            # Floating action buttons (Compare and Select All)
            rx.box(
                rx.vstack(
                    # Select All / Deselect All toggle
                    rx.cond(
                        AnalyticsState.total_count > 0,
                        rx.button(
                            rx.hstack(
                                rx.icon("layers", size=16),
                                rx.cond(
                                    CompareSelectionState.count >= AnalyticsState.total_count,
                                    rx.text("Deselect All"),
                                    rx.text("Select All"),
                                ),
                                spacing="2",
                            ),
                            on_click=AnalyticsState.toggle_select_all,
                            size="2",
                            color_scheme=rx.cond(
                                CompareSelectionState.count >= AnalyticsState.total_count,
                                "red",
                                "gray",
                            ),
                            variant="surface",
                        ),
                        rx.box(),
                    ),
                    # Compare button — only when 2+ runs selected
                    rx.cond(
                        CompareSelectionState.can_compare,
                        rx.button(
                            rx.hstack(
                                rx.icon("git-compare-arrows", size=16),
                                rx.text(f"Compare ({CompareSelectionState.count})"),
                                spacing="2",
                            ),
                            on_click=CompareSelectionState.navigate_to_compare,
                            size="3",
                            color_scheme="blue",
                        ),
                        rx.box(),
                    ),
                    spacing="2",
                    align="end",
                ),
                position="fixed",
                bottom="2rem",
                right="2rem",
                z_index="50",
            ),
            width="100%",
            height="100vh",
            position="relative",
        )
    )
