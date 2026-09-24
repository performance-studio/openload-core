"""Reusable badge components."""

import reflex as rx


def protocol_badge(kind: rx.Var[str] | str) -> rx.Component:
    """Protocol badge component showing HTTP, WebSocket, gRPC, or Composite.

    Works with both Reflex Vars and string literals.

    Args:
        kind: Protocol type ("http", "websocket", "grpc", "composite")

    Returns:
        Badge component with appropriate icon and color
    """
    return rx.match(
        kind,
        ("composite", rx.badge("Composite", size="2", color_scheme="amber", icon="layers")),
        ("websocket", rx.badge("WebSocket", size="2", color_scheme="cyan", icon="wifi")),
        ("ws", rx.badge("WebSocket", size="2", color_scheme="cyan", icon="wifi")),
        ("grpc", rx.badge("gRPC", size="2", color_scheme="purple", icon="network")),
        rx.badge("HTTP", size="2", color_scheme="blue", icon="globe"),
    )


def protocol_badge_small(kind: rx.Var[str] | str) -> rx.Component:
    """Compact protocol badge (size 1) for use in crowded spaces like list items."""
    return rx.match(
        kind,
        ("composite", rx.badge("Composite", size="1", color_scheme="amber", icon="layers")),
        ("websocket", rx.badge("WebSocket", size="1", color_scheme="cyan", icon="wifi")),
        ("ws", rx.badge("WebSocket", size="1", color_scheme="cyan", icon="wifi")),
        ("grpc", rx.badge("gRPC", size="1", color_scheme="purple", icon="network")),
        rx.badge("HTTP", size="1", color_scheme="blue", icon="globe"),
    )
