import reflex as rx

from ...components import Sidebar
from ...states import RunAnalyticsState, SidebarState
from .common import run_analytics_loaded_view, run_analytics_empty_view


@rx.page(route="/analytics/run", title="Run Analytics")
def run_analytics() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.cond(
                RunAnalyticsState.loaded_run_data,
                run_analytics_loaded_view(),
                run_analytics_empty_view(),
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            padding_right="4.5em",
            transition="margin-left 0.3s ease",
            width="100%",
            min_height="100vh",
        ),
        width="100%",
        min_height="100vh",
        on_mount=RunAnalyticsState.on_mount,
    )
