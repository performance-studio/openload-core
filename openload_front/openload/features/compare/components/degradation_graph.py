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
                    ["time metrics", "percentiles", "req/s",
                     "total reqs & % err"],
                    value=CompareState.graph_metric,
                    on_change=CompareState.set_graph_metric,
                    placeholder="Select metric",
                ),
                width="14rem",
            ),
            rx.vstack(
                rx.text("Route", size="2", weight="bold"),
                rx.select(
                    ["all"],
                    value=CompareState.graph_route,
                    on_change=CompareState.set_graph_route,
                    placeholder="All routes",
                ),
                width="12rem",
            ),
            spacing="3",
            align="end",
        ),

        # Chart
        rx.cond(
            CompareState.graph_data,
            rx.cond(
                CompareState.graph_metric == "time metrics",
                # Multi-line: avg, mean, max, min
                rx.recharts.composed_chart(
                    rx.recharts.line(
                        data_key="avg_val",
                        stroke=rx.color("blue", 9),
                        name="Avg",
                        type_="monotone",
                        dot=True,
                        stroke_width=2,
                    ),
                    rx.recharts.line(
                        data_key="mean_val",
                        stroke=rx.color("cyan", 9),
                        name="Mean",
                        type_="monotone",
                        dot=True,
                        stroke_width=2,
                    ),
                    rx.recharts.line(
                        data_key="max_val",
                        stroke=rx.color("red", 9),
                        name="Max",
                        type_="monotone",
                        dot=True,
                        stroke_width=2,
                    ),
                    rx.recharts.line(
                        data_key="min_val",
                        stroke=rx.color("green", 9),
                        name="Min",
                        type_="monotone",
                        dot=True,
                        stroke_width=2,
                    ),
                    rx.recharts.x_axis(data_key="date_label"),
                    rx.recharts.y_axis(),
                    rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
                    rx.recharts.legend(),
                    rx.recharts.graphing_tooltip(),
                    rx.recharts.brush(data_key="date_label"),
                    data=CompareState.graph_data,
                    width="100%",
                    height=450,
                    margin={
                        "top": 5, "right": 30, "left": 0, "bottom": 50
                    },
                ),
                rx.cond(
                    CompareState.graph_metric == "percentiles",
                    # Multi-line: p50, p75, p95, p99
                    rx.recharts.composed_chart(
                        rx.recharts.line(
                            data_key="p50_val",
                            stroke=rx.color("blue", 9),
                            name="P50",
                            type_="monotone",
                            dot=True,
                            stroke_width=2,
                        ),
                        rx.recharts.line(
                            data_key="p75_val",
                            stroke=rx.color("cyan", 9),
                            name="P75",
                            type_="monotone",
                            dot=True,
                            stroke_width=2,
                        ),
                        rx.recharts.line(
                            data_key="p95_val",
                            stroke=rx.color("orange", 9),
                            name="P95",
                            type_="monotone",
                            dot=True,
                            stroke_width=2,
                        ),
                        rx.recharts.line(
                            data_key="p99_val",
                            stroke=rx.color("red", 9),
                            name="P99",
                            type_="monotone",
                            dot=True,
                            stroke_width=2,
                        ),
                        rx.recharts.x_axis(data_key="date_label"),
                        rx.recharts.y_axis(),
                        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
                        rx.recharts.legend(),
                        rx.recharts.graphing_tooltip(),
                        rx.recharts.brush(data_key="date_label"),
                        data=CompareState.graph_data,
                        width="100%",
                        height=450,
                        margin={
                            "top": 5, "right": 30, "left": 0, "bottom": 50
                        },
                    ),
                    rx.cond(
                        CompareState.graph_metric == "total reqs & % err",
                        # Dual chart: total requests + error %
                        rx.recharts.composed_chart(
                            rx.recharts.line(
                                data_key="total_requests",
                                stroke=rx.color("blue", 9),
                                name="Total Requests",
                                type_="monotone",
                                dot=True,
                                stroke_width=2,
                            ),
                            rx.recharts.line(
                                data_key="error_pct_val",
                                stroke=rx.color("red", 9),
                                name="Error %",
                                type_="monotone",
                                dot=True,
                                stroke_width=2,
                                y_axis_id="right",
                            ),
                            rx.recharts.x_axis(
                                data_key="date_label"
                            ),
                            rx.recharts.y_axis(),
                            rx.recharts.y_axis(
                                y_axis_id="right",
                                orientation="right"
                            ),
                            rx.recharts.cartesian_grid(
                                stroke_dasharray="3 3"
                            ),
                            rx.recharts.legend(),
                            rx.recharts.graphing_tooltip(),
                            rx.recharts.brush(data_key="date_label"),
                            data=CompareState.graph_data,
                            width="100%",
                            height=450,
                            margin={
                                "top": 5, "right": 40, "left": 0,
                                "bottom": 50
                            },
                        ),
                        # req/s: single line
                        rx.recharts.composed_chart(
                            rx.recharts.line(
                                data_key="req_per_sec_val",
                                stroke=rx.color("blue", 9),
                                name="Req/s",
                                type_="monotone",
                                dot=True,
                                stroke_width=2,
                            ),
                            rx.recharts.x_axis(
                                data_key="date_label"
                            ),
                            rx.recharts.y_axis(),
                            rx.recharts.cartesian_grid(
                                stroke_dasharray="3 3"
                            ),
                            rx.recharts.legend(),
                            rx.recharts.graphing_tooltip(),
                            rx.recharts.brush(data_key="date_label"),
                            data=CompareState.graph_data,
                            width="100%",
                            height=450,
                            margin={
                                "top": 5, "right": 30, "left": 0,
                                "bottom": 50
                            },
                        ),
                    ),
                ),
            ),
            rx.box(
                rx.text("No data available", color="gray"),
                border="1px solid",
                border_color="gray",
                border_radius="0.5rem",
                min_height="20rem",
                width="100%",
                display="flex",
                align_items="center",
                justify_content="center",
                padding="2rem",
            ),
        ),

        spacing="3",
        width="100%",
    )
