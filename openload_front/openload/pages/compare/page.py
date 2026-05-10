"""Compare page - multi-run analysis."""

import reflex as rx

from ...shared.components.base_page import base_page
from ...states import CompareState
from .compare_table import compare_table
from .degradation_graph import degradation_graph


@rx.page(route="/compare", title="Compare")
def compare() -> rx.Component:
    """Comparison page with table and degradation graph."""
    return rx.box(
        base_page(
            rx.vstack(
                # Header
                rx.vstack(
                    rx.heading("Run Comparison", size="6"),
                    rx.cond(
                        CompareState.compare_run_count > 0,
                        rx.hstack(
                            rx.text(
                                f"{CompareState.compare_run_count} runs",
                                size="2",
                                color=rx.color("gray", 11),
                                weight="bold",
                            ),
                            rx.cond(
                                CompareState.compare_project != "",
                                rx.hstack(
                                    rx.text("·", size="2", color=rx.color("gray", 8)),
                                    rx.text(
                                        CompareState.compare_project,
                                        size="2",
                                        color=rx.color("blue", 11),
                                    ),
                                    spacing="1",
                                ),
                                rx.box(),
                            ),
                            rx.cond(
                                CompareState.compare_service != "",
                                rx.hstack(
                                    rx.text("·", size="2", color=rx.color("gray", 8)),
                                    rx.text(
                                        CompareState.compare_service,
                                        size="2",
                                        color=rx.color("blue", 11),
                                    ),
                                    spacing="1",
                                ),
                                rx.box(),
                            ),
                            spacing="2",
                            align="center",
                        ),
                        rx.box(),
                    ),
                    spacing="1",
                    align="start",
                    width="100%",
                ),
                rx.divider(),
                # Loading state
                rx.cond(
                    CompareState.is_loading,
                    rx.hstack(
                        rx.spinner(),
                        rx.text("Loading run data..."),
                    ),
                ),
                # Empty state
                rx.cond(
                    CompareState.run_order,
                    rx.vstack(
                        # Table section
                        rx.vstack(
                            rx.heading("Statistics", size="5"),
                            compare_table(),
                            spacing="3",
                            width="100%",
                        ),
                        # Degradation graph section
                        rx.vstack(
                            rx.heading("Metric Trends", size="5"),
                            degradation_graph(),
                            spacing="3",
                            width="100%",
                        ),
                        spacing="6",
                        width="100%",
                    ),
                    rx.center(
                        rx.vstack(
                            rx.text("No runs selected for comparison", size="5"),
                            rx.link(
                                rx.button("Go to Analytics"),
                                href="/analytics",
                            ),
                            spacing="4",
                            align="center",
                        ),
                        width="100%",
                        height="60vh",
                    ),
                ),
                # Fixed-position Clear All button (only shown when runs are loaded)
                rx.cond(
                    CompareState.run_order,
                    rx.button(
                        rx.hstack(
                            rx.icon("x", size=16),
                            rx.text("Clear All"),
                            spacing="2",
                        ),
                        on_click=CompareState.clear_all,
                        size="2",
                        variant="soft",
                        color_scheme="red",
                        style={
                            "position": "fixed",
                            "bottom": "1.5rem",
                            "right": "1.5rem",
                            "zIndex": "50",
                        },
                    ),
                ),
                width="100%",
                spacing="6",
                on_mount=CompareState.on_mount,
            ),
        ),
    )
