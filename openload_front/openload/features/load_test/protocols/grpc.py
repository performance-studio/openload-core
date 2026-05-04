"""gRPC protocol plugin."""

import reflex as rx

from ....states.load_test_state import LoadTestState
from .base import ProtocolPlugin


def _encoding_banner(encoding: rx.Var) -> rx.Component:
    return rx.cond(
        encoding == "protobuf",
        rx.callout(
            rx.text(
                "Protobuf Reflection mode — the runner will query the server's reflection service "
                "to discover message types, then encode requests as native protobuf binary. "
                "The gRPC server must have the reflection service enabled.",
                size="2",
            ),
            icon="cpu",
            color_scheme="purple",
            width="100%",
        ),
        rx.callout(
            rx.text(
                "JSON Codec mode — requests are sent as JSON over gRPC. "
                "The server must have JSON transcoding enabled (grpc-gateway, Envoy, or custom JSON codec).",
                size="2",
            ),
            icon="braces",
            color_scheme="blue",
            width="100%",
        ),
    )


class GRPCProtocol(ProtocolPlugin):
    """gRPC protocol plugin — supports JSON codec and protobuf reflection modes."""

    protocol_name = "grpc"
    label = "gRPC"
    icon = "network"

    def render_config_form(self) -> rx.Component:
        return rx.text("See route-level encoding selector below.", size="2")

    def render_routes_editor(self) -> rx.Component:
        def grpc_route_card(route: dict, index: int) -> rx.Component:
            encoding = route.get("encoding", "json")
            return rx.card(
                rx.vstack(
                    # Header row
                    rx.hstack(
                        rx.badge(f"Method {index + 1}", size="2"),
                        rx.spacer(),
                        rx.button(
                            "Remove",
                            size="1",
                            color_scheme="red",
                            variant="soft",
                            on_click=LoadTestState.remove_active_grpc_route(index),
                        ),
                        width="100%",
                        align="center",
                    ),
                    # Encoding selector
                    rx.vstack(
                        rx.text("Encoding", size="2", weight="medium"),
                        rx.segmented_control.root(
                            rx.segmented_control.item("JSON Codec", value="json"),
                            rx.segmented_control.item("Protobuf Reflection", value="protobuf"),
                            value=encoding,
                            on_change=lambda v: LoadTestState.update_active_grpc_route(index, "encoding", v),
                            size="2",
                        ),
                        _encoding_banner(encoding),
                        spacing="2",
                        width="100%",
                    ),
                    rx.divider(),
                    # Method path
                    rx.vstack(
                        rx.text("Method Path", size="2", weight="medium"),
                        rx.input(
                            placeholder="/package.Service/Method",
                            value=route.get("path", ""),
                            on_change=lambda v: LoadTestState.update_active_grpc_route(index, "path", v),
                            width="100%",
                        ),
                        spacing="1",
                        width="100%",
                    ),
                    # Request body
                    rx.vstack(
                        rx.text("Request Body (JSON)", size="2", weight="medium"),
                        rx.text_area(
                            placeholder='{"field": "value"}',
                            value=route.get("body_payload", "{}"),
                            on_change=lambda v: LoadTestState.update_active_grpc_route(index, "body_payload", v),
                            width="100%",
                            min_height="5rem",
                            font_family="monospace",
                            font_size="0.85rem",
                        ),
                        spacing="1",
                        width="100%",
                    ),
                    # P99 SLA
                    rx.hstack(
                        rx.vstack(
                            rx.text("P99 Latency SLA (ms)", size="2", weight="medium"),
                            rx.input(
                                placeholder="500",
                                value=route.get("p99_latency_ms", "500"),
                                on_change=lambda v: LoadTestState.update_active_grpc_route(index, "p99_latency_ms", v),
                                width="100%",
                                type="number",
                            ),
                            spacing="1",
                            width="100%",
                        ),
                        rx.vstack(
                            rx.text("Weight", size="2", weight="medium"),
                            rx.input(
                                placeholder="100",
                                value=route.get("weight", "100"),
                                on_change=lambda v: LoadTestState.update_active_grpc_route(index, "weight", v),
                                width="100%",
                                type="number",
                            ),
                            spacing="1",
                            width="100%",
                        ),
                        spacing="4",
                        width="100%",
                    ),
                    spacing="3",
                    width="100%",
                ),
                width="100%",
            )

        return rx.vstack(
            rx.foreach(LoadTestState.active_scenario_grpc_routes, lambda route, idx: grpc_route_card(route, idx)),
            rx.button(
                "+ Add gRPC Method",
                width="100%",
                variant="soft",
                on_click=LoadTestState.add_active_grpc_route,
            ),
            spacing="3",
            width="100%",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        return all(r.get("path", "").strip().startswith("/") for r in routes if r)
