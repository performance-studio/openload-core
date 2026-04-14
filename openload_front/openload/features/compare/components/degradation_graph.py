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

        # Recharts line chart for metric progression
        rx.cond(
            CompareState.graph_data,
            rx.recharts.composed_chart(
                rx.recharts.line(
                    data_key="metric",
                    stroke=rx.color("blue", 9),
                    name=CompareState.graph_metric,
                    type_="monotone",
                    dot=True,
                    stroke_width=2,
                ),
                rx.recharts.x_axis(data_key="date_label"),
                rx.recharts.y_axis(),
                rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
                rx.recharts.legend(cursor="pointer"),
                rx.recharts.graphing_tooltip(),
                data=CompareState.graph_data,
                width="100%",
                height=400,
                margin={"top": 5, "right": 30, "left": 0, "bottom": 5},
            ),
            rx.box(
                rx.vstack(
                    rx.text("No data available", color="gray"),
                    spacing="2",
                    padding="2rem",
                    align="center",
                ),
                border="1px solid",
                border_color="gray",
                border_radius="0.5rem",
                min_height="20rem",
                width="100%",
                display="flex",
                align_items="center",
                justify_content="center",
            ),
        ),

        spacing="3",
        width="100%",
    )
