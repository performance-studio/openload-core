import reflex as rx

from ..states.run_analytics_state import RunAnalyticsState
from ..entity import RequestStat


def chart_with_legend_click() -> rx.Component:
    """Analytics chart with all areas and consistent colors."""
    return rx.recharts.composed_chart(
        rx.cond(
            RunAnalyticsState.visible_series["requests"],
            rx.recharts.area(
                data_key="requests",
                stroke=rx.color("orange", 9),
                fill=rx.color("orange", 4),
                name="Requests/s",
                type_=RunAnalyticsState.chart_type,
            ),
            rx.recharts.area(
                data_key="requests",
                stroke="none",
                fill="none",
                name="Requests/s",
                type_=RunAnalyticsState.chart_type,
            ),
        ),
        rx.cond(
            RunAnalyticsState.visible_series["failures"],
            rx.recharts.area(
                data_key="failures",
                stroke=rx.color("red", 9),
                fill=rx.color("red", 4),
                name="Failures/s",
                type_=RunAnalyticsState.chart_type,
            ),
            rx.recharts.area(
                data_key="failures",
                stroke="none",
                fill="none",
                name="Failures/s",
                type_=RunAnalyticsState.chart_type,
            ),
        ),
        rx.cond(
            RunAnalyticsState.visible_series["median"],
            rx.recharts.area(
                data_key="median",
                stroke=rx.color("green", 9),
                fill=rx.color("green", 4),
                name="Median (s)",
                type_=RunAnalyticsState.chart_type,
            ),
            rx.recharts.area(
                data_key="median",
                stroke="none",
                fill="none",
                name="Median (s)",
                type_=RunAnalyticsState.chart_type,
            ),
        ),
        rx.cond(
            RunAnalyticsState.visible_series["avg"],
            rx.recharts.area(
                data_key="avg",
                stroke=rx.color("purple", 9),
                fill=rx.color("purple", 4),
                name="Avg (s)",
                type_=RunAnalyticsState.chart_type,
            ),
            rx.recharts.area(
                data_key="avg",
                stroke="none",
                fill="none",
                name="Avg (s)",
                type_=RunAnalyticsState.chart_type,
            ),
        ),
        rx.recharts.x_axis(data_key="name"),
        rx.recharts.y_axis(),
        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
        rx.recharts.legend(cursor="pointer"),
        rx.recharts.graphing_tooltip(),
        rx.recharts.brush(
            data_key="name",
            height=30,
            stroke=rx.color("accent", 6),
        ),
        data=RunAnalyticsState.chart_display_data,
        width="100%",
        height=430,
    )


def analytics_chart() -> rx.Component:
    return chart_with_legend_click()


def route_metrics_chart(stat: rx.Var[RequestStat]) -> rx.Component:
    """Bar chart showing metrics for a single route."""
    return rx.recharts.bar_chart(
        rx.recharts.bar(
            data_key="value",
            fill=rx.color("accent", 9),
        ),
        rx.recharts.x_axis(data_key="name"),
        rx.recharts.y_axis(),
        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
        rx.recharts.tooltip(),
        data=[
            {"name": "Requests", "value": stat.requests},
            {"name": "Failures", "value": stat.failures},
            {"name": "Median (s)", "value": stat.median / 1000},
            {"name": "Avg (s)", "value": stat.avg / 1000},
            {"name": "Min (s)", "value": stat.min / 1000},
            {"name": "Max (s)", "value": stat.max / 1000},
        ],
        width="100%",
        height=300,
    )
