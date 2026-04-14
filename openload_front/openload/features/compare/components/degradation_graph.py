"""Degradation graph showing metric trends across runs."""

import reflex as rx


def degradation_graph() -> rx.Component:
    """Metric trend chart across selected runs."""
    from ..state import CompareState

    return rx.vstack(
        # Controls
        rx.hstack(
            rx.vstack(
                rx.text("Metric", size="2", weight="bold"),
                rx.select(
                    [
                        "avg_time",
                        "median_time",
                        "p95",
                        "p99",
                        "error_pct",
                        "req_per_sec",
                        "total_requests",
                    ],
                    value=CompareState.graph_metric,
                    on_change=CompareState.set_graph_metric,
                    placeholder="Select metric",
                ),
                width="12rem",
            ),
            rx.vstack(
                rx.text("Route", size="2", weight="bold"),
                rx.select(
                    ["all"],  # Use static list, available_routes will be dynamic in v2
                    value=CompareState.graph_route,
                    on_change=CompareState.set_graph_route,
                    placeholder="All routes",
                ),
                width="12rem",
            ),
            spacing="3",
            align="end",
        ),

        # Chart (placeholder for now)
        rx.box(
            rx.vstack(
                rx.text("Degradation Graph", size="3", weight="bold"),
                rx.text(
                    "Shows metric progression across runs",
                    size="2",
                    color="gray",
                ),
                rx.cond(
                    CompareState.graph_data,
                    rx.foreach(
                        CompareState.graph_data,
                        lambda point: rx.hstack(
                            rx.text(point["run_name"]),
                            rx.text(f": {point['metric']}", weight="bold"),
                            spacing="2",
                        ),
                    ),
                    rx.text("No data available", color="gray"),
                ),
                spacing="2",
                padding="1.5rem",
            ),
            border="1px solid",
            border_color="gray",
            border_radius="0.5rem",
            padding="1.5rem",
            min_height="20rem",
            width="100%",
        ),

        spacing="3",
        width="100%",
    )
