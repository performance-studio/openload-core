import reflex as rx

from ...states.run_analytics_state import RunAnalyticsState


def performance_chart() -> rx.Component:
    return rx.recharts.area_chart(
        rx.recharts.area(
            data_key="requests",
            stroke=rx.color("green", 9),
            fill=rx.color("green", 4),
            name="Requests/s",
            type_=RunAnalyticsState.chart_type,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.performance_series["requests"], False, True),
        ),
        rx.recharts.area(
            data_key="failures",
            stroke=rx.color("red", 9),
            fill=rx.color("red", 4),
            name="Failures/s",
            type_=RunAnalyticsState.chart_type,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.performance_series["failures"], False, True),
        ),
        rx.recharts.x_axis(data_key="name"),
        rx.recharts.y_axis(),
        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
        rx.recharts.legend(),
        rx.recharts.graphing_tooltip(),
        data=RunAnalyticsState.chart_display_data,
        sync_id="run_analytics",
        sync_method="value",
        width="100%",
        height=430,
    )


def analytics_chart() -> rx.Component:
    return performance_chart()


def response_time_chart() -> rx.Component:
    return rx.recharts.line_chart(
        rx.recharts.line(
            data_key="p50",
            stroke=rx.color("blue", 9),
            name="p50 (ms)",
            type_=RunAnalyticsState.response_time_chart_type,
            dot=False,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.response_time_series["p50"], False, True),
        ),
        rx.recharts.line(
            data_key="p75",
            stroke=rx.color("cyan", 9),
            name="p75 (ms)",
            type_=RunAnalyticsState.response_time_chart_type,
            dot=False,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.response_time_series["p75"], False, True),
        ),
        rx.recharts.line(
            data_key="p95",
            stroke=rx.color("green", 9),
            name="p95 (ms)",
            type_=RunAnalyticsState.response_time_chart_type,
            dot=False,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.response_time_series["p95"], False, True),
        ),
        rx.recharts.line(
            data_key="p99",
            stroke=rx.color("red", 9),
            name="p99 (ms)",
            type_=RunAnalyticsState.response_time_chart_type,
            dot=False,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.response_time_series["p99"], False, True),
        ),
        rx.recharts.line(
            data_key="sla_p99",
            stroke=rx.color("orange", 9),
            stroke_dasharray="6 3",
            dot=False,
            name=RunAnalyticsState.p99_label,
            is_animation_active=False,
            hide=rx.cond(RunAnalyticsState.p99_threshold > 0, False, True),
        ),
        rx.recharts.x_axis(data_key="name"),
        rx.recharts.y_axis(),
        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
        rx.recharts.legend(),
        rx.recharts.graphing_tooltip(),
        data=RunAnalyticsState.chart_display_data,
        sync_id="run_analytics",
        sync_method="value",
        width="100%",
        height=430,
    )


def charts_brush() -> rx.Component:
    """Standalone brush row rendered between the two analytics charts.

    Uses a thin area_chart so recharts can host the Brush component.
    The invisible area series is required — without at least one series, recharts
    renders a blank brush track with no data outline in the handle region.
    A hidden YAxis ensures the brush aligns horizontally with the chart plot areas above/below.
    """
    return rx.recharts.area_chart(
        rx.recharts.area(
            data_key="req_per_sec",
            stroke="transparent",
            fill="transparent",
            dot=False,
            is_animation_active=False,
        ),
        rx.recharts.y_axis(hide=True),
        rx.recharts.brush(
            data_key="name",
            height=40,
            stroke=rx.color("accent", 6),
        ),
        data=RunAnalyticsState.chart_display_data,
        sync_id="run_analytics",
        sync_method="value",
        width="100%",
        height=40,
        margin={"top": 0, "right": 5, "left": 5, "bottom": 0},
    )
