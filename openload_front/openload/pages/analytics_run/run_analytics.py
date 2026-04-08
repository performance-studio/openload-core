import reflex as rx

from ...shared.components import base_page
from ...states import RunAnalyticsState
from .common import run_analytics_loaded_view, run_analytics_empty_view


@rx.page(route="/analytics/run", title="Run Analytics")
def run_analytics() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.cond(
                RunAnalyticsState.loaded_run_data,
                run_analytics_loaded_view(),
                run_analytics_empty_view(),
            ),
            width="100%",
            min_height="100vh",
            spacing="0",
            padding="2rem",
            on_mount=RunAnalyticsState.on_mount,
        )
    )
