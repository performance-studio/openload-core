"""GraphQL protocol plugin (stub)."""

import reflex as rx

from .base import ProtocolPlugin


class GraphQLProtocol(ProtocolPlugin):
    """GraphQL protocol plugin."""

    protocol_name = "graphql"
    label = "GraphQL"
    icon = "zap"

    def render_config_form(self) -> rx.Component:
        """Render GraphQL-specific configuration."""
        return rx.vstack(
            rx.hstack(
                rx.heading("GraphQL", size="5"),
                rx.badge("Coming soon", color_scheme="yellow"),
                spacing="3",
                align="center",
            ),
            rx.text(
                "Query execution via HTTP POST with GraphQL request bodies.",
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
        """Render GraphQL queries editor."""
        return rx.vstack(
            rx.text("GraphQL queries and mutations editor coming in Phase 2", size="3"),
            spacing="2",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate GraphQL routes."""
        return True  # Stub: always pass
