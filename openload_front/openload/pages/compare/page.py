"""Compare page - multi-run analysis."""

import reflex as rx


def compare() -> rx.Component:
    """Comparison page with table and degradation graph."""
    from ...features.compare.state import CompareState
    from ...features.compare.components.compare_table import compare_table
    from ...features.compare.components.degradation_graph import degradation_graph
    from ...features.compare.components.add_runs_modal import add_runs_modal
    from ...shared.components.base_page import base_page

    return rx.box(
        base_page(
        rx.vstack(
            # Header
            rx.heading("Run Comparison", size="6"),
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
                    # Add runs button
                    rx.button(
                        "+ Add run",
                        on_click=CompareState.open_add_modal,
                    ),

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

            width="100%",
            spacing="6",
            on_mount=CompareState.on_mount,
        ),
        ),
        # Add runs modal
        add_runs_modal(),
    )
