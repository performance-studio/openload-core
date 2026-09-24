import reflex as rx

from ...shared.components import base_page
from ...states import ScheduledRunsState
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
                ScheduledRunsState.current_scheduled_run.kind,
                ("http", rx.badge("HTTP", size="2", color_scheme="green")),
                ("grpc", rx.badge("gRPC", size="2", color_scheme="purple")),
                ("websocket", rx.badge("WebSocket", size="2", color_scheme="green")),
            ),
            width="100%",
            align="center",
        ),
        rx.divider(),
        rx.match(
            ScheduledRunsState.current_scheduled_run.kind,
            ("http", http_tab()),
            ("grpc", grpc_tab()),
            ("websocket", websocket_tab()),
        ),
        spacing="5",
        width="100%",
    )


@rx.page(route="/edit-scheduled-run", title="Edit Scheduled Run", on_load=ScheduledRunsState.on_mount_edit)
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
        )
    )
