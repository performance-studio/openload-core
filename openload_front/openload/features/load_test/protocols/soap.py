"""SOAP protocol plugin (stub)."""

import reflex as rx

from .base import ProtocolPlugin


class SOAPProtocol(ProtocolPlugin):
    """SOAP protocol plugin."""

    protocol_name = "soap"
    label = "SOAP"
    icon = "network"

    def render_config_form(self) -> rx.Component:
        """Render SOAP-specific configuration."""
        return rx.vstack(
            rx.hstack(
                rx.heading("SOAP", size="5"),
                rx.badge("Coming soon", color_scheme="yellow"),
                spacing="3",
                align="center",
            ),
            rx.text(
                "WSDL-aware request building and envelope generation.",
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
        """Render SOAP methods editor."""
        return rx.vstack(
            rx.text("SOAP endpoint and method editor coming in Phase 2", size="3"),
            spacing="2",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate SOAP routes."""
        return True  # Stub: always pass
