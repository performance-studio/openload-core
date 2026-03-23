import reflex as rx

from ...states import LoadTestState
from .common import top_field


def grpc_tab() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.heading("gRPC Load Test", size="6"),
                rx.badge("Stub", size="2", color_scheme="amber"),
                spacing="3",
                align="center",
            ),
            rx.text(
                "This tab is intentionally non-executable in Phase 1. It is here to "
                "reserve the user flow and surface the configuration fields that "
                "Phase 2 will need.",
                size="3",
                color=rx.color("gray", 11),
            ),
            rx.grid(
                top_field(
                    "Service",
                    "The gRPC service name to target.",
                    rx.input(
                        value=LoadTestState.grpc_service,
                        placeholder="useractivity.v1.ActivityService",
                        on_change=LoadTestState.set_grpc_service,
                    ),
                ),
                top_field(
                    "Method",
                    "The unary or streaming RPC to exercise.",
                    rx.input(
                        value=LoadTestState.grpc_method,
                        placeholder="ListFeed",
                        on_change=LoadTestState.set_grpc_method,
                    ),
                ),
                columns="2",
                spacing="4",
                width="100%",
            ),
            top_field(
                "Planning Notes",
                "Use this to capture executor assumptions until the gRPC runner exists.",
                rx.text_area(
                    value=LoadTestState.grpc_notes,
                    min_height="160px",
                    on_change=LoadTestState.set_grpc_notes,
                ),
            ),
            rx.box(
                rx.text(
                    "Planned Phase 2 work: protobuf-aware request templates, metadata, "
                    "streaming strategy, and result ingestion into the existing runs model.",
                    size="3",
                    color=rx.color("gray", 11),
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
