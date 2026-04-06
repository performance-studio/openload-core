"""WebSocket protocol plugin (stub)."""

import reflex as rx

from .base import ProtocolPlugin


class WebSocketProtocol(ProtocolPlugin):
    """WebSocket protocol plugin."""

    protocol_name = "websocket"
    label = "WebSocket"
    icon = "wifi"

    def render_config_form(self) -> rx.Component:
        """Render WebSocket-specific configuration."""
        return rx.vstack(
            rx.hstack(
                rx.heading("WebSocket", size="5"),
                rx.badge("Coming soon", color_scheme="yellow"),
                spacing="3",
                align="center",
            ),
            rx.text(
                "Persistent connection load testing with message sequencing.",
                size="3",
                color=rx.color("gray", 11),
            ),
            rx.box(
                rx.text(
                    "🔌 Plugin system ready — Phase 2 implementation planned",
                    size="2",
                    color=rx.color("gray", 10),
                ),
                width="100%",
                padding="1rem",
                border=f"1px dashed {rx.color('gray', 6)}",
                border_radius="0.75rem",
                bg=rx.color("gray", 2),
            ),
            spacing="4",
            width="100%",
        )

    def render_routes_editor(self) -> rx.Component:
        """Render WebSocket message sequence editor."""
        return rx.vstack(
            rx.text("WebSocket connection and message sequence editor coming in Phase 2", size="3"),
            spacing="2",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate WebSocket routes."""
        return True  # Stub: always pass
