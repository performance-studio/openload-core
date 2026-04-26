import reflex as rx

from ...features.scheduled.state import ScheduledRunsState
from ...shared.components import base_page
from ...shared.components.tabs import TabButton
from ...states import LoadTestState
from ..create_test.grpc_tab import grpc_tab
from ..create_test.http_tab import http_tab
from ..create_test.websocket_tab import websocket_tab


def _edit_form() -> rx.Component:
    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.heading(
                    "Edit Scheduled Job",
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
                {"label": "HTTP", "value": "http", "content": http_tab()},
                {"label": "gRPC", "value": "grpc", "content": grpc_tab()},
                {"label": "WebSocket", "value": "websocket", "content": websocket_tab()},
            ],
            default_value="http",
            value=LoadTestState.active_tab,
            on_change=LoadTestState.set_active_tab,
        ),
        spacing="5",
        width="100%",
    )


@rx.page(route="/edit-scheduled-run", title="Edit Scheduled Run")
def edit_scheduled_run() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.cond(
                ScheduledRunsState.is_loading,
                rx.center(rx.spinner(), width="100%", min_height="50vh"),
                rx.cond(
                    ScheduledRunsState.error_message != "",
                    rx.callout(
                        text=ScheduledRunsState.error_message,
                        color_scheme="red",
                        icon="circle_alert",
                    ),
                    _edit_form(),
                ),
            ),
            spacing="0",
            width="100%",
            min_height="100vh",
            padding="2rem",
            on_mount=ScheduledRunsState.on_mount_edit,  # type: ignore[reportArgumentType]
        )
    )
