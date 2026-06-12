import reflex as rx

from ...shared.constants.filters import FilterValue, Protocol, RunStatus, SortField
from ...states import ProjectState
from ..analytics.common import run_card


def service_run_history_section() -> rx.Component:
    return rx.vstack(
        rx.divider(),
        # Header row
        rx.hstack(
            rx.heading("Run History", size="5", weight="bold"),
            rx.cond(
                ProjectState.srv_is_loading,
                rx.spinner(size="2"),
                rx.text(
                    f"{ProjectState.srv_total_count} runs",
                    size="2",
                    color=rx.color("gray", 11),
                ),
            ),
            spacing="3",
            align="center",
            width="100%",
        ),
        # Filter bar — each control labelled
        rx.hstack(
            rx.vstack(
                rx.text("Search", size="1", weight="medium", color=rx.color("gray", 11)),
                rx.input(
                    placeholder="Search runs...",
                    value=ProjectState.srv_search_query,
                    on_change=ProjectState.srv_set_search_query,
                    size="2",
                    width="180px",
                ),
                spacing="1",
            ),
            rx.vstack(
                rx.text("Status", size="1", weight="medium", color=rx.color("gray", 11)),
                rx.select(
                    [FilterValue.ALL, *RunStatus.all()],
                    value=ProjectState.srv_filter_status,
                    on_change=ProjectState.srv_set_filter_status,
                    size="2",
                ),
                spacing="1",
            ),
            rx.vstack(
                rx.text("Type", size="1", weight="medium", color=rx.color("gray", 11)),
                rx.select(
                    ["all", "usual", "sched"],
                    value=ProjectState.srv_filter_run_type,
                    on_change=ProjectState.srv_set_filter_run_type,
                    size="2",
                ),
                spacing="1",
            ),
            rx.vstack(
                rx.text("Protocol", size="1", weight="medium", color=rx.color("gray", 11)),
                rx.select(
                    [FilterValue.ALL, *Protocol.all()],
                    value=ProjectState.srv_filter_kind,
                    on_change=ProjectState.srv_set_filter_kind,
                    size="2",
                ),
                spacing="1",
            ),
            rx.vstack(
                rx.text("Sort by", size="1", weight="medium", color=rx.color("gray", 11)),
                rx.select(
                    [SortField.CREATED_AT, SortField.NAME, SortField.STATUS],
                    value=ProjectState.srv_sort_by,
                    on_change=ProjectState.srv_set_sort_by,
                    size="2",
                ),
                spacing="1",
            ),
            rx.vstack(
                rx.text("Order", size="1", weight="medium", color=rx.color("gray", 11)),
                rx.select(
                    ["desc", "asc"],
                    value=ProjectState.srv_sort_order,
                    on_change=ProjectState.srv_set_sort_order,
                    size="2",
                ),
                spacing="1",
            ),
            rx.button(
                "Reset",
                size="2",
                variant="ghost",
                color_scheme="gray",
                on_click=ProjectState.srv_reset_filters,
                align_self="end",
            ),
            spacing="3",
            flex_wrap="wrap",
            width="100%",
            align="end",
        ),
        # Scrollable runs list
        rx.cond(
            ProjectState.srv_is_loading,
            rx.box(
                rx.spinner(size="3"),
                display="flex",
                justify_content="center",
                padding="2rem",
                width="100%",
            ),
            rx.cond(
                ProjectState.srv_total_count > 0,
                rx.box(
                    rx.vstack(
                        rx.foreach(
                            ProjectState.srv_runs,
                            lambda run: run_card(
                                run=run,
                                back_url=ProjectState.service_detail_url_encoded,
                                show_checkbox=False,
                            ),
                        ),
                        spacing="4",
                        width="100%",
                        padding_right="0.5rem",
                    ),
                    max_height="560px",
                    overflow_y="auto",
                    width="100%",
                ),
                rx.box(
                    rx.vstack(
                        rx.icon("inbox", size=32, color=rx.color("gray", 7)),
                        rx.text("No runs found", size="3", color=rx.color("gray", 10)),
                        spacing="3",
                        align="center",
                    ),
                    display="flex",
                    justify_content="center",
                    padding="3rem",
                    width="100%",
                ),
            ),
        ),
        # Pagination
        rx.cond(
            ProjectState.srv_total_count > 0,
            rx.hstack(
                rx.button(
                    "← Previous",
                    on_click=ProjectState.srv_prev_page,
                    disabled=~ProjectState.srv_has_prev,
                    size="1",
                ),
                rx.text(
                    rx.cond(
                        ProjectState.srv_total_pages > 0,
                        f"Page {ProjectState.srv_current_page} / {ProjectState.srv_total_pages}",
                        "No results",
                    ),
                    size="2",
                ),
                rx.button(
                    "Next →",
                    on_click=ProjectState.srv_next_page,
                    disabled=~ProjectState.srv_has_next,
                    size="1",
                ),
                spacing="2",
                justify="center",
                width="100%",
            ),
        ),
        spacing="4",
        width="100%",
    )
