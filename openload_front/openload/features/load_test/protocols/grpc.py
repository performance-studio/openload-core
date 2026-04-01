"""gRPC protocol plugin."""

import reflex as rx

from .base import ProtocolPlugin


class GRPCProtocol(ProtocolPlugin):
    """gRPC protocol plugin."""

    protocol_name = "grpc"
    label = "gRPC"
    icon = "network"

    def render_config_form(self) -> rx.Component:
        """Render gRPC-specific configuration."""
        return rx.vstack(
            rx.text("gRPC Configuration", size="4", weight="bold"),
            rx.text("Configure your gRPC service endpoint for load testing.", size="2"),
            spacing="2",
        )

    def render_routes_editor(self) -> rx.Component:
        """Render gRPC methods editor."""
        return rx.vstack(
            rx.text("gRPC Methods", size="4", weight="bold"),
            rx.text("Define gRPC methods to test.", size="2"),
            spacing="2",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate gRPC methods have name."""
        return all(r.get("name") for r in routes)
