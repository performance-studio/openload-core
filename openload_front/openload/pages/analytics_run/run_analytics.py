import reflex as rx

from ...shared.components import base_page
from ...states import RunAnalyticsState
from .common import run_analytics_loaded_view, run_analytics_empty_view


@rx.page(route="/analytics/run", title="Run Analytics")
def run_analytics() -> rx.Component:
    return rx.hstack(
        base_page(
            rx.cond(
                RunAnalyticsState.loaded_run_data,
                run_analytics_loaded_view(),
                run_analytics_empty_view(),
            )
        ),
        padding_right="4.5em",
        on_mount=RunAnalyticsState.on_mount,
    )
