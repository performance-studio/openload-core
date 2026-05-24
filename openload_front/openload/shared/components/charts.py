import reflex as rx

from reflex_base.constants import EventTriggers
from reflex_base.vars.base import Var
from reflex_base.vars.object import ObjectVar
from reflex_components_recharts.cartesian import Brush as _BaseBrush

from ...states.run_analytics_state import RunAnalyticsState


def _brush_change_event_spec(data: ObjectVar) -> tuple[Var[int], Var[int]]:
    return (data.startIndex, data.endIndex)


class Brush(_BaseBrush):
    """Brush subclass that forwards startIndex/endIndex to the on_change handler."""

    @classmethod
    def get_event_triggers(cls) -> dict:
        return {EventTriggers.ON_CHANGE: _brush_change_event_spec}


_synced_brush = Brush.create


def performance_chart() -> rx.Component:
    """Performance chart showing requests and failures over time."""
    return rx.recharts.composed_chart(
        rx.cond(
            RunAnalyticsState.performance_series["requests"],
            rx.recharts.area(
                data_key="requests",
                stroke=rx.color("green", 9),
                fill=rx.color("green", 4),
                name="Requests/s",
                type_=RunAnalyticsState.chart_type,
                is_animation_active=False,
            ),
            rx.recharts.area(
                data_key="requests",
                stroke="none",
                fill="none",
                name="Requests/s",
                type_=RunAnalyticsState.chart_type,
                is_animation_active=False,
            ),
        ),
        rx.cond(
            RunAnalyticsState.performance_series["failures"],
            rx.recharts.area(
                data_key="failures",
                stroke=rx.color("red", 9),
                fill=rx.color("red", 4),
                name="Failures/s",
                type_=RunAnalyticsState.chart_type,
                is_animation_active=False,
            ),
            rx.recharts.area(
                data_key="failures",
                stroke="none",
                fill="none",
                name="Failures/s",
                type_=RunAnalyticsState.chart_type,
                is_animation_active=False,
            ),
        ),
        rx.recharts.x_axis(data_key="name"),
        rx.recharts.y_axis(),
        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
        rx.recharts.legend(cursor="pointer"),
        rx.recharts.graphing_tooltip(),
        rx.cond(
            RunAnalyticsState.is_run_live,
            rx.recharts.reference_line(stroke="none"),
            _synced_brush(
                data_key="name",
                height=30,
                stroke=rx.color("accent", 6),
                start_index=RunAnalyticsState.brush_start_index,
                end_index=RunAnalyticsState.brush_end_idx,
                on_change=RunAnalyticsState.set_brush_range,
            ),
        ),
        data=RunAnalyticsState.chart_display_data,
        sync_id="run_analytics",
        width="100%",
        height=430,
    )


def analytics_chart() -> rx.Component:
    return performance_chart()


def response_time_chart() -> rx.Component:
    """Response time chart showing p50, p75, p95, p99 percentiles in ms."""
    return rx.recharts.composed_chart(
        rx.cond(
            RunAnalyticsState.response_time_series["p50"],
            rx.recharts.line(
                data_key="p50",
                stroke=rx.color("blue", 9),
                name="p50 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
            rx.recharts.line(
                data_key="p50",
                stroke="none",
                name="p50 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
        ),
        rx.cond(
            RunAnalyticsState.response_time_series["p75"],
            rx.recharts.line(
                data_key="p75",
                stroke=rx.color("cyan", 9),
                name="p75 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
            rx.recharts.line(
                data_key="p75",
                stroke="none",
                name="p75 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
        ),
        rx.cond(
            RunAnalyticsState.response_time_series["p95"],
            rx.recharts.line(
                data_key="p95",
                stroke=rx.color("green", 9),
                name="p95 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
            rx.recharts.line(
                data_key="p95",
                stroke="none",
                name="p95 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
        ),
        rx.cond(
            RunAnalyticsState.response_time_series["p99"],
            rx.recharts.line(
                data_key="p99",
                stroke=rx.color("red", 9),
                name="p99 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
            rx.recharts.line(
                data_key="p99",
                stroke="none",
                name="p99 (ms)",
                type_=RunAnalyticsState.response_time_chart_type,
                dot=False,
                is_animation_active=False,
            ),
        ),
        rx.cond(
            RunAnalyticsState.p99_threshold > 0,
            rx.recharts.line(
                data_key="sla_p99",
                stroke=rx.color("orange", 9),
                stroke_dasharray="6 3",
                dot=False,
                name=RunAnalyticsState.p99_label,
                is_animation_active=False,
            ),
            rx.recharts.line(
                data_key="sla_p99",
                stroke="none",
                dot=False,
                name="SLA p99",
                is_animation_active=False,
            ),
        ),
        rx.recharts.x_axis(data_key="name"),
        rx.recharts.y_axis(),
        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
        rx.recharts.legend(cursor="pointer"),
        rx.recharts.graphing_tooltip(
            formatter=rx.Var.create("(v) => v != null ? v.toFixed(2) + ' ms' : '—'"),
        ),
        rx.cond(
            RunAnalyticsState.is_run_live,
            rx.recharts.reference_line(stroke="none"),
            _synced_brush(
                data_key="name",
                height=30,
                stroke=rx.color("accent", 6),
                start_index=RunAnalyticsState.brush_start_index,
                end_index=RunAnalyticsState.brush_end_idx,
                on_change=RunAnalyticsState.set_brush_range,
            ),
        ),
        data=RunAnalyticsState.chart_display_data,
        sync_id="run_analytics",
        width="100%",
        height=430,
    )
