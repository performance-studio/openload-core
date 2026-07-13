import reflex as rx

from ...shared.components import base_page
from ...shared.components.tabs import TabButton
from ...states import LoadTestState
from .grpc_tab import grpc_tab
from .http_tab import http_tab
from .websocket_tab import websocket_tab


@rx.page(route="/create-test", title="Create Test", on_load=LoadTestState.on_mount_combined)
def create_test() -> rx.Component:
    return base_page(
        rx.vstack(
            # Composite passthrough warning banner
            rx.cond(
                LoadTestState.is_composite,
                rx.callout(
                    text=(
                        "Composite payload loaded in read-only mode. The form shows the first "
                        "sub-run for preview only — the full composite config will be submitted "
                        "as-is when you click Run."
                    ),
                    icon="triangle-alert",
                    color_scheme="amber",
                ),
            ),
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
                            spacing="2",
                            align="start",
                        ),
                        rx.spacer(),
                        rx.match(
                            LoadTestState.active_tab,
                            ("http", rx.badge("HTTP", size="2", color_scheme="green")),
                            ("grpc", rx.badge("gRPC", size="2", color_scheme="purple")),
                            ("websocket", rx.badge("WebSocket", size="2", color_scheme="green")),
                        ),
                        width="100%",
                        align="center",
                    ),
                    rx.divider(),
                    TabButton(
                        tabs=[
                            {
                                "label": "HTTP",
                                "value": "http",
                                "content": http_tab(),
                            },
                            {
                                "label": "gRPC",
                                "value": "grpc",
                                "content": grpc_tab(),
                            },
                            {
                                "label": "WebSocket",
                                "value": "websocket",
                                "content": websocket_tab(),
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
            ),
            spacing="0",
            width="100%",
            min_height="100vh",
            padding="2rem",
        )
    )
