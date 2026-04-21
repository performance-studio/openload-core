"""WebSocket protocol plugin."""

import reflex as rx

from .base import ProtocolPlugin
from ..state import LoadTestState


class WebSocketProtocol(ProtocolPlugin):
    """WebSocket protocol plugin with full route and message configuration."""

    protocol_name = "websocket"
    label = "WebSocket"
    icon = "wifi"

    def render_config_form(self) -> rx.Component:
        """Render WebSocket-specific configuration (using main state config)."""
        return rx.fragment()

    def render_routes_editor(self) -> rx.Component:
        """Render WebSocket route editor."""
        return rx.vstack(
            rx.cond(
                LoadTestState.ws_routes.length() > 0,
                rx.vstack(
                    rx.foreach(
                        LoadTestState.ws_routes,
                        lambda route: self._render_route_card(route),
                    ),
                    spacing="4",
                    width="100%",
                ),
                rx.text("No routes configured. Click 'Add Route' to get started.", color=rx.color("gray", 11)),
            ),
            rx.button(
                rx.hstack(
                    rx.icon("plus", size=18),
                    rx.text("Add WebSocket Route"),
                    spacing="2",
                ),
                on_click=LoadTestState.add_ws_route,
                width="100%",
                color_scheme="blue",
                variant="outline",
                size="2",
            ),
            spacing="4",
            width="100%",
        )

    def _render_route_card(self, route) -> rx.Component:
        """Render a single route card."""
        return rx.card(
            rx.vstack(
                # Path header
                rx.hstack(
                    rx.vstack(
                        rx.text("WebSocket Path", size="2", weight="bold"),
                        rx.input(
                            placeholder="/ws/chat",
                            value=route.path,
                            width="100%",
                        ),
                        width="100%",
                        flex="1",
                    ),
                    width="100%",
                    spacing="2",
                ),
                rx.divider(),
                # Message payload
                rx.vstack(
                    rx.text("Message Payload", size="2", weight="bold"),
                    rx.text_area(
                        placeholder="Enter message (JSON or text)",
                        value=route.message_payload,
                        height="100px",
                        width="100%",
                    ),
                    spacing="2",
                    width="100%",
                ),
                # Timing settings
                rx.hstack(
                    rx.vstack(
                        rx.text("Message Interval (ms)", size="1", weight="bold"),
                        rx.input(
                            placeholder="1000",
                            value=route.message_interval_ms,
                            type="number",
                            width="100%",
                        ),
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("Read Timeout (ms)", size="1", weight="bold"),
                        rx.input(
                            placeholder="5000",
                            value=route.read_timeout_ms,
                            type="number",
                            width="100%",
                        ),
                        width="100%",
                    ),
                    width="100%",
                    spacing="2",
                ),
                rx.divider(),
                # Info text
                rx.text(
                    "Full route configuration available via API. Set extractors and injections in the advanced settings.",
                    size="1",
                    color=rx.color("gray", 11),
                ),
                spacing="3",
                width="100%",
            ),
            width="100%",
        )

    def validate_routes(self, routes: list) -> bool:
        """Validate routes have required fields."""
        return all(r.get("path") for r in routes)
