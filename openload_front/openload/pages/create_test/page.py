import reflex as rx

from ...components import Sidebar
from ...states import SidebarState, LoadTestState
from ...components.tabs import TabButton
from .http_tab import http_tab
from .grpc_tab import grpc_tab


@rx.page(route="/create-test", title="Create Test")
def create_test() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                rx.box(
                    rx.vstack(
                        rx.hstack(
                            rx.vstack(
                                rx.heading(
                                    "Create a Load Test",
                                    size="7",
                                    weight="bold",
                                    align="left",
                                ),
                                rx.text(
                                    "Phase 1 now captures a generic run definition "
                                    "instead of legacy perf_locust scenario presets.",
                                    size="4",
                                    color=rx.color("gray", 11),
                                ),
                                spacing="2",
                                align="start",
                            ),
                            rx.spacer(),
                            rx.cond(
                                LoadTestState.active_tab == "http",
                                rx.badge(
                                    "HTTP ready",
                                    size="2",
                                    color_scheme="green",
                                ),
                                rx.badge(
                                    "gRPC ready",
                                    size="2",
                                    color_scheme="blue",
                                ),
                            ),
                            width="100%",
                            align="center",
                        ),
                        rx.divider(),
                        TabButton(
                            tabs=[
                                {
                                    "label": "HTTP Load",
                                    "value": "http",
                                    "content": http_tab(),
                                },
                                {
                                    "label": "gRPC",
                                    "value": "grpc",
                                    "content": grpc_tab(),
                                },
                            ],
                            default_value="http",
                            value=LoadTestState.active_tab,
                            on_change=LoadTestState.set_active_tab,
                        ),
                        spacing="5",
                        width="100%",
                    ),
                    width="100%",
                    max_width="1380px",
                ),
                spacing="5",
                align="start",
                width="100%",
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            transition="margin-left 0.3s ease",
            width="100%",
            min_height="100vh",
            padding="2rem",
        ),
        width="100%",
        min_height="100vh",
    )
