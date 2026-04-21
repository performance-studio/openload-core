"""WebSocket tab with protocol configuration."""

import reflex as rx

from ...features.load_test.state import LoadTestState


def websocket_tab() -> rx.Component:
    """Render WebSocket configuration tab."""
    return rx.card(
        rx.vstack(
            rx.vstack(
                rx.text("Target WebSocket URL", size="2", weight="bold"),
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
            rx.divider(),
            rx.vstack(
                rx.text("WebSocket Routes", size="2", weight="bold"),
                rx.text(
                    "Configure message payload, timing, extraction, and injection in the WebSocket routes section below.",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                spacing="2",
                width="100%",
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )
