"""Reusable badge components."""

import reflex as rx


def protocol_badge(kind: rx.Var[str] | str) -> rx.Component:
    """Protocol badge component showing HTTP, WebSocket, gRPC, GraphQL, or SOAP.

    Works with both Reflex Vars and string literals.

    Args:
        kind: Protocol type ("http", "websocket", "grpc", "graphql", "soap")

    Returns:
        Badge component with appropriate icon and color
    """
    return rx.cond(
        kind == "websocket",
        rx.badge("WebSocket", size="2", color_scheme="cyan", icon="wifi"),
        rx.cond(
            kind == "grpc",
            rx.badge("gRPC", size="2", color_scheme="purple", icon="network"),
            rx.cond(
                kind == "graphql",
                rx.badge("GraphQL", size="2", color_scheme="pink", icon="zap"),
                rx.cond(
                    kind == "soap",
                    rx.badge("SOAP", size="2", color_scheme="orange", icon="network"),
                    rx.badge("HTTP", size="2", color_scheme="blue", icon="globe"),
                ),
            ),
        ),
    )


def protocol_badge_small(kind: rx.Var[str] | str) -> rx.Component:
    """Compact protocol badge (size 1) for use in crowded spaces like list items."""
    return rx.cond(
        kind == "websocket",
        rx.badge("WebSocket", size="1", color_scheme="cyan", icon="wifi"),
        rx.cond(
            kind == "grpc",
            rx.badge("gRPC", size="1", color_scheme="purple", icon="network"),
            rx.cond(
                kind == "graphql",
                rx.badge("GraphQL", size="1", color_scheme="pink", icon="zap"),
                rx.cond(
                    kind == "soap",
                    rx.badge("SOAP", size="1", color_scheme="orange", icon="network"),
                    rx.badge("HTTP", size="1", color_scheme="blue", icon="globe"),
                ),
            ),
        ),
    )
