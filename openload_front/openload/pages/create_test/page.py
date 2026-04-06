import reflex as rx

from ...shared.components import base_page
from ...states import LoadTestState
from ...shared.components.tabs import TabButton
from .http_tab import http_tab
from .grpc_tab import grpc_tab
from .graphql_tab import graphql_tab
from .soap_tab import soap_tab
from .websocket_tab import websocket_tab


@rx.page(route="/create-test", title="Create Test")
def create_test() -> rx.Component:
    return base_page(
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
                            spacing="2",
                            align="start",
                        ),
                        rx.spacer(),
                        rx.cond(
                            LoadTestState.active_tab == "http",
                            rx.badge("HTTP ready", size="2", color_scheme="green"),
                            rx.cond(
                                LoadTestState.active_tab == "grpc",
                                rx.badge("gRPC (Phase 2)", size="2", color_scheme="yellow"),
                                rx.cond(
                                    LoadTestState.active_tab == "graphql",
                                    rx.badge("GraphQL (Phase 2)", size="2", color_scheme="yellow"),
                                    rx.cond(
                                        LoadTestState.active_tab == "soap",
                                        rx.badge("SOAP (Phase 2)", size="2", color_scheme="yellow"),
                                        rx.badge("WebSocket (Phase 2)", size="2", color_scheme="yellow"),
                                    ),
                                ),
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
                            {
                                "label": "GraphQL",
                                "value": "graphql",
                                "content": graphql_tab(),
                            },
                            {
                                "label": "SOAP",
                                "value": "soap",
                                "content": soap_tab(),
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
                max_width="1380px",
            ),
            spacing="5",
            align="start",
            width="100%",
            padding="2rem",
            on_mount=LoadTestState.on_mount_combined,
        )
    )
