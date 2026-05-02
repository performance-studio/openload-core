"""Common components for prepare-data pages."""

from typing import Any

import reflex as rx

from ...features.prepare_data.state import PrepareDataState
from ...shared.utils.formatting import format_date


def dataset_status_color(status: Any) -> Any:
    return rx.match(
        status,
        ("completed", "green"),
        ("running", "blue"),
        ("failed", "red"),
        "gray",
    )


def dataset_card(dataset: Any) -> rx.Component:
    """Card component for a dataset in list view."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading(dataset.name, size="4"),
                    rx.text(
                        dataset.description,
                        size="2",
                        color=rx.color("gray", 11),
                        overflow="hidden",
                        text_overflow="ellipsis",
                        white_space="nowrap",
                    ),
                    spacing="1",
                    align="start",
                    flex="1",
                ),
                rx.hstack(
                    rx.badge(
                        dataset.status,
                        size="2",
                        color_scheme=dataset_status_color(dataset.status),
                    ),
                    rx.badge(
                        f"v{dataset.version}",
                        size="2",
                        color_scheme="gray",
                    ),
                    align="center",
                    spacing="2",
                ),
                width="100%",
                align="center",
                spacing="4",
            ),
            rx.divider(),
            rx.grid(
                rx.vstack(
                    rx.text("Rows", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.text(dataset.row_count.to_string(), size="3", weight="bold"),
                    spacing="0",
                    align="start",
                ),
                rx.vstack(
                    rx.text("Mode", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.text(dataset.collect_mode, size="3", weight="bold"),
                    spacing="0",
                    align="start",
                ),
                rx.vstack(
                    rx.text("Scope", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.text(dataset.scope, size="3", weight="bold"),
                    spacing="0",
                    align="start",
                ),
                columns="3",
                spacing="2",
                width="100%",
            ),
            rx.divider(),
            rx.hstack(
                rx.text(
                    format_date(dataset.created_at),
                    size="2",
                    color=rx.color("gray", 10),
                ),
                rx.spacer(),
                rx.hstack(
                    rx.link(
                        rx.button(
                            "View",
                            size="2",
                            variant="soft",
                        ),
                        href=f"/prepare-data/detail?dataset_id={dataset.dataset_id}",
                    ),
                    rx.button(
                        "Clone",
                        size="2",
                        variant="soft",
                        color_scheme="blue",
                        on_click=PrepareDataState.clone_dataset(dataset.dataset_id),  # type: ignore[reportCallIssue]
                    ),
                    rx.button(
                        "Delete",
                        size="2",
                        variant="soft",
                        color_scheme="red",
                        on_click=PrepareDataState.delete_dataset(dataset.dataset_id),  # type: ignore[reportCallIssue]
                    ),
                    spacing="2",
                ),
                width="100%",
                align="center",
                spacing="2",
            ),
            spacing="3",
            width="100%",
        ),
        width="100%",
        cursor="default",
    )
