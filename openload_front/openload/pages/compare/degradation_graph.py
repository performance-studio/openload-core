"""Degradation graph showing metric trends across runs."""

import reflex as rx

from ...states import CompareState

# ---------------------------------------------------------------------------
# Stub — charts disabled due to recharts 3.x / es-toolkit CJS interop bug
# with Vite 8 + React Router 7 + Rolldown.  See recharts-github-issue.md.
# To re-enable: replace rx.box(...) stub with _degradation_graph_impl().
# ---------------------------------------------------------------------------


def degradation_graph() -> rx.Component:
    """Metric trend chart across selected runs."""
    return rx.vstack(
        # Controls kept active so state bindings remain wired
        rx.hstack(
            rx.vstack(
                rx.text("Metric", size="2", weight="bold"),
                rx.select(
                    ["time metrics", "percentiles", "req/s", "total reqs & % err"],
                    value=CompareState.graph_metric,
                    on_change=CompareState.set_graph_metric,
                    placeholder="Select metric",
                ),
                width="14rem",
            ),
            rx.vstack(
                rx.text("Route", size="2", weight="bold"),
                rx.select(
                    CompareState.route_options,
                    value=CompareState.graph_route,
                    on_change=CompareState.set_graph_route,
                    placeholder="All routes",
                ),
                width="12rem",
            ),
            spacing="3",
            align="end",
        ),
        rx.box(
            rx.text(
                "Metric trend charts temporarily unavailable",
                size="2",
                color=rx.color("gray", 10),
            ),
            display="flex",
            align_items="center",
            justify_content="center",
            width="100%",
            height="200px",
            border="1px dashed",
            border_color=rx.color("gray", 6),
            border_radius="var(--radius-2)",
        ),
        spacing="3",
        width="100%",
    )


# ---------------------------------------------------------------------------
# Full implementation — kept for when the upstream bug is fixed
# ---------------------------------------------------------------------------


def _degradation_graph_impl() -> rx.Component:
    """Metric trend chart across selected runs."""
    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.text("Metric", size="2", weight="bold"),
                rx.select(
                    ["time metrics", "percentiles", "req/s", "total reqs & % err"],
                    value=CompareState.graph_metric,
                    on_change=CompareState.set_graph_metric,
                    placeholder="Select metric",
                ),
                width="14rem",
            ),
            rx.vstack(
                rx.text("Route", size="2", weight="bold"),
                rx.select(
                    CompareState.route_options,
                    value=CompareState.graph_route,
                    on_change=CompareState.set_graph_route,
                    placeholder="All routes",
                ),
                width="12rem",
            ),
            spacing="3",
            align="end",
        ),
        rx.cond(
            CompareState.graph_data,
            rx.match(
                CompareState.graph_metric,
                (
                    "time metrics",
                    rx.recharts.line_chart(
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
                        margin={"top": 5, "right": 30, "left": 0, "bottom": 50},
                    ),
                ),
                (
                    "percentiles",
                    rx.recharts.line_chart(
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
                        margin={"top": 5, "right": 30, "left": 0, "bottom": 50},
                    ),
                ),
                (
                    "total reqs & % err",
                    rx.recharts.line_chart(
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
                        rx.recharts.x_axis(data_key="date_label"),
                        rx.recharts.y_axis(),
                        rx.recharts.y_axis(y_axis_id="right", orientation="right"),
                        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
                        rx.recharts.legend(),
                        rx.recharts.graphing_tooltip(),
                        rx.recharts.brush(data_key="date_label"),
                        data=CompareState.graph_data,
                        width="100%",
                        height=450,
                        margin={"top": 5, "right": 40, "left": 0, "bottom": 50},
                    ),
                ),
                rx.recharts.line_chart(
                    rx.recharts.line(
                        data_key="req_per_sec_val",
                        stroke=rx.color("blue", 9),
                        name="Req/s",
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
                    margin={"top": 5, "right": 30, "left": 0, "bottom": 50},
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
