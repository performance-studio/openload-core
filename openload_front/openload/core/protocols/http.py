"""HTTP protocol plugin."""

import reflex as rx

from .base import ProtocolPlugin


class HTTPProtocol(ProtocolPlugin):
    """HTTP/REST protocol plugin."""

    protocol_name = "http"
    label = "HTTP/REST"
    icon = "globe"

    def render_config_form(self) -> rx.Component:
        """Render HTTP-specific configuration."""
        return rx.vstack(
            rx.text("HTTP Configuration", size="4", weight="bold"),
            rx.text("Configure your HTTP endpoint for load testing.", size="2"),
            spacing="2",
        )

    def render_routes_editor(self) -> rx.Component:
        """Render HTTP routes editor."""
        return rx.vstack(
            rx.text("HTTP Routes", size="4", weight="bold"),
            rx.text("Define HTTP endpoints to test (GET, POST, etc.).", size="2"),
            spacing="2",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate HTTP routes have method and path."""
        return all(r.get("method") and r.get("path") for r in routes)
