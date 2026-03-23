import reflex as rx

from ...components import Sidebar
from ...states import SidebarState, AnalyticsState
from .common import run_card


@rx.page(route="/analytics", title="Analytics")
def analytics() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                rx.box(
                    rx.heading("Analytics", size="7", weight="bold"),
                    rx.text("View and analyze load test results", size="4", color=rx.color("gray", 11)),
                    rx.divider(),
                    rx.input(
                        placeholder="Search tests...",
                        value=AnalyticsState.search_query,
                        on_change=AnalyticsState.set_search_query,
                        width="100%",
                        size="3",
                    ),
                    rx.spacer(),
                    rx.vstack(
                        rx.foreach(
                            AnalyticsState.filtered_runs_var,
                            run_card,
                        ),
                        width="100%",
                    ),
                    spacing="6",
                    width="100%",
                ),
                rx.color_mode.button(position="top-right"),
                width="100%",
                min_height="100vh",
                spacing="0",
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            transition="margin-left 0.3s ease",
            width="100%",
            min_height="100vh",
        ),
        width="100%",
        min_height="100vh",
        on_mount=AnalyticsState.on_mount,
    )
