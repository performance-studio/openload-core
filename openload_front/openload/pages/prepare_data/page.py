"""Prepare data list page."""

import reflex as rx

from ...features.prepare_data.state import PrepareDataState
from ...shared.components import base_page
from .common import dataset_card


@rx.page(route="/prepare-data", on_load=PrepareDataState.on_mount_list)
def prepare_data_page() -> rx.Component:
    """Prepare data list page."""
    return base_page(
        rx.vstack(
            # Header
            rx.box(
                rx.vstack(
                    rx.hstack(
                        rx.vstack(
                            rx.heading("Datasets", size="7", weight="bold"),
                            rx.text(
                                "Reusable data collections for load tests.",
                                size="3",
                                color=rx.color("gray", 11),
                            ),
                            spacing="1",
                            align="start",
                        ),
                        rx.spacer(),
                        rx.link(
                            rx.button("+ Create Dataset", size="2"),
                            href="/prepare-data/create",
                            _hover={"text_decoration": "none"},
                        ),
                        width="100%",
                        align="center",
                    ),
                    spacing="2",
                    align="start",
                ),
                rx.divider(),
                width="100%",
                padding="1.5rem",
            ),
            # Split panel: sidebar filters + content
            rx.hstack(
                # Left sidebar: filters (18%)
                rx.box(
                    rx.vstack(
                        rx.vstack(
                            rx.text("Search", size="3", weight="bold"),
                            rx.input(
                                placeholder="Name or description...",
                                value=PrepareDataState.search_query,
                                on_change=PrepareDataState.set_search_query,  # type: ignore[reportCallIssue]
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        rx.divider(),
                        rx.vstack(
                            rx.text("Status", size="3", weight="bold"),
                            rx.select(
                                ["all", "draft", "running", "completed", "failed"],
                                value=PrepareDataState.filter_status,
                                on_change=PrepareDataState.set_filter_status,  # type: ignore[reportCallIssue]
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        rx.divider(),
                        rx.vstack(
                            rx.text("Scope", size="3", weight="bold"),
                            rx.select(
                                ["all", "global", "project", "service"],
                                value=PrepareDataState.filter_scope,
                                on_change=PrepareDataState.set_filter_scope,  # type: ignore[reportCallIssue]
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
                # Right panel: dataset cards (82%)
                rx.box(
                    rx.cond(
                        PrepareDataState.is_loading,
                        rx.center(rx.spinner()),
                        rx.cond(
                            PrepareDataState.filtered_datasets.length() > 0,
                            rx.vstack(
                                rx.foreach(
                                    PrepareDataState.filtered_datasets,
                                    dataset_card,
                                ),
                                spacing="3",
                                width="100%",
                            ),
                            rx.center(
                                rx.cond(
                                    PrepareDataState.is_filtered & PrepareDataState.has_any_datasets,
                                    rx.text(
                                        "No datasets match your filters.",
                                        size="3",
                                        color=rx.color("gray", 10),
                                    ),
                                    rx.vstack(
                                        rx.text(
                                            "No datasets yet. Create one to get started.",
                                            size="3",
                                            color=rx.color("gray", 10),
                                        ),
                                        rx.link(
                                            rx.button("+ Create Dataset", size="2"),
                                            href="/prepare-data/create",
                                            _hover={"text_decoration": "none"},
                                        ),
                                        align="center",
                                        spacing="3",
                                    ),
                                ),
                            ),
                        ),
                    ),
                    rx.cond(
                        PrepareDataState.error_message != "",
                        rx.box(
                            rx.text(
                                PrepareDataState.error_message,
                                size="2",
                                color=rx.color("red", 10),
                            ),
                            width="100%",
                            padding="0.75rem",
                            border=f"1px solid {rx.color('red', 4)}",
                            border_radius="0.5rem",
                            background_color=rx.color("red", 2),
                            margin_top="1rem",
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
