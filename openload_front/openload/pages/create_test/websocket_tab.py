"""WebSocket tab with full protocol support."""

import reflex as rx

from ...features.load_test.state import LoadTestState
from ...features.load_test.protocols import get_protocol


def websocket_tab() -> rx.Component:
    """Render WebSocket protocol tab with full route configuration."""
    protocol = get_protocol("websocket")
    if not protocol:
        return rx.callout(
            rx.text("WebSocket protocol plugin not found"),
            icon="alert_circle",
            color_scheme="red",
            role="status",
        )

    return rx.vstack(
        # Target URL section
        rx.card(
            rx.vstack(
                rx.label("Target WebSocket URL", size="2", weight="bold"),
                rx.input(
                    placeholder="ws://localhost:8080/chat",
                    value=LoadTestState.target_url,
                    on_change=LoadTestState.set_target_url,
                    width="100%",
                ),
                rx.text(
                    "Example: ws://api.example.com/ws or wss://secure.example.com/socket",
                    size="1",
                    color=rx.color("gray", 11),
                ),
                spacing="2",
                width="100%",
            ),
            width="100%",
        ),
        # Routes editor
        rx.card(
            rx.vstack(
                rx.heading("Routes & Messages", size="5"),
                protocol.render_routes_editor(),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        spacing="4",
        width="100%",
    )
