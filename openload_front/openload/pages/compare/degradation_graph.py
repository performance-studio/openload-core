"""Degradation graph showing metric trends across runs."""

import reflex as rx

from ...states import CompareState


def degradation_graph() -> rx.Component:
    """Metric trend chart across selected runs."""

    return rx.vstack(
        # Controls (kept so state bindings remain active)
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
