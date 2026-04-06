"""WebSocket tab (stub)."""

import reflex as rx


def websocket_tab() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.heading("WebSocket Load Test", size="6"),
                rx.badge("Coming soon", size="2", color_scheme="yellow"),
                spacing="3",
                align="center",
            ),
            rx.text(
                "NOT YET IMPLEMENTED: WebSocket protocol support is planned for Phase 2.",
                size="3",
                color=rx.color("gray", 11),
            ),
            rx.box(
                rx.text(
                    "🔌 Plugin system ready — Phase 2 will include connection management, "
                    "message sequencing, and real-time metrics.",
                    size="2",
                    color=rx.color("gray", 10),
                ),
                width="100%",
                padding="1rem",
                border=f"1px dashed {rx.color('gray', 6)}",
                border_radius="0.75rem",
                bg=rx.color("gray", 2),
            ),
            spacing="5",
            width="100%",
            align="start",
        ),
        width="100%",
    )
