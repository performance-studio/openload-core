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
        return rx.fragment()  # Config lives in main state (target URL, load profile, etc.)

    def render_routes_editor(self) -> rx.Component:
        """Render WebSocket route editor with message config, extractors, and injections."""
        return rx.vstack(
            # Routes list
            rx.foreach(
                LoadTestState.ws_routes,
                lambda route, idx=rx.cond(
                    LoadTestState.ws_routes,
                    rx.foreach(LoadTestState.ws_routes, lambda r: r).index(route),
                    0,
                ): self._render_ws_route(idx),
            ),
            # Add route button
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

    def _render_ws_route(self, route_idx: int) -> rx.Component:
        """Render a single WebSocket route configuration card."""
        return rx.card(
            rx.vstack(
                # Header with path and remove button
                rx.hstack(
                    rx.vstack(
                        rx.label("WebSocket Path", size="2", weight="bold"),
                        rx.input(
                            placeholder="/ws/chat",
                            value=LoadTestState.ws_routes[route_idx].path,
                            on_change=lambda v: LoadTestState.update_ws_route(route_idx, "path", v),
                            width="100%",
                        ),
                        width="100%",
                    ),
                    rx.button(
                        rx.icon("trash-2", size=18),
                        on_click=lambda: LoadTestState.remove_ws_route(route_idx),
                        color_scheme="red",
                        variant="ghost",
                        size="2",
                    ),
                    width="100%",
                    spacing="2",
                    align="end",
                ),
                # Headers section
                rx.box(
                    rx.vstack(
                        rx.hstack(
                            rx.text("Upgrade Headers", size="2", weight="bold"),
                            rx.button(
                                rx.icon("plus", size=16),
                                on_click=lambda: LoadTestState.add_ws_header(route_idx),
                                size="1",
                                variant="ghost",
                            ),
                            width="100%",
                            justify="between",
                        ),
                        rx.foreach(
                            LoadTestState.ws_routes[route_idx].headers,
                            lambda hdr, hi=rx.cond(
                                LoadTestState.ws_routes[route_idx].headers,
                                rx.foreach(LoadTestState.ws_routes[route_idx].headers, lambda h: h).index(hdr),
                                0,
                            ): self._render_kv_item(route_idx, "headers", hi),
                        ),
                        spacing="2",
                        width="100%",
                    ),
                    width="100%",
                    padding="2",
                    border=f"1px solid {rx.color('gray', 6)}",
                    border_radius="0.5rem",
                ),
                # Message payload
                rx.vstack(
                    rx.label("Message Payload (JSON or text)", size="2", weight="bold"),
                    rx.text_area(
                        placeholder='{"type":"hello","message":"world"}',
                        value=LoadTestState.ws_routes[route_idx].message_payload,
                        on_change=lambda v: LoadTestState.update_ws_route(route_idx, "message_payload", v),
                        width="100%",
                        height="150px",
                    ),
                    width="100%",
                    spacing="1",
                ),
                # Timing config
                rx.hstack(
                    rx.vstack(
                        rx.label("Message Interval (ms)", size="2", weight="bold"),
                        rx.input(
                            type="number",
                            placeholder="0",
                            value=LoadTestState.ws_routes[route_idx].message_interval_ms,
                            on_change=lambda v: LoadTestState.update_ws_route(route_idx, "message_interval_ms", v),
                            width="100%",
                        ),
                        width="100%",
                    ),
                    rx.vstack(
                        rx.label("Read Timeout (ms)", size="2", weight="bold"),
                        rx.input(
                            type="number",
                            placeholder="5000",
                            value=LoadTestState.ws_routes[route_idx].read_timeout_ms,
                            on_change=lambda v: LoadTestState.update_ws_route(route_idx, "read_timeout_ms", v),
                            width="100%",
                        ),
                        width="100%",
                    ),
                    width="100%",
                    spacing="2",
                ),
                # Extractors section
                rx.box(
                    rx.vstack(
                        rx.hstack(
                            rx.text("Response Extractors", size="2", weight="bold"),
                            rx.button(
                                rx.icon("plus", size=16),
                                on_click=lambda: LoadTestState.add_ws_extractor(route_idx),
                                size="1",
                                variant="ghost",
                            ),
                            width="100%",
                            justify="between",
                        ),
                        rx.foreach(
                            LoadTestState.ws_routes[route_idx].extractors,
                            lambda ext, ei=rx.cond(
                                LoadTestState.ws_routes[route_idx].extractors,
                                rx.foreach(LoadTestState.ws_routes[route_idx].extractors, lambda e: e).index(ext),
                                0,
                            ): self._render_extractor(route_idx, ei),
                        ),
                        spacing="2",
                        width="100%",
                    ),
                    width="100%",
                    padding="2",
                    border=f"1px solid {rx.color('gray', 6)}",
                    border_radius="0.5rem",
                ),
                # Injections section
                rx.box(
                    rx.vstack(
                        rx.hstack(
                            rx.text("Variable Injections", size="2", weight="bold"),
                            rx.button(
                                rx.icon("plus", size=16),
                                on_click=lambda: LoadTestState.add_ws_injection(route_idx),
                                size="1",
                                variant="ghost",
                            ),
                            width="100%",
                            justify="between",
                        ),
                        rx.foreach(
                            LoadTestState.ws_routes[route_idx].injections,
                            lambda inj, ii=rx.cond(
                                LoadTestState.ws_routes[route_idx].injections,
                                rx.foreach(LoadTestState.ws_routes[route_idx].injections, lambda i: i).index(inj),
                                0,
                            ): self._render_injection(route_idx, ii),
                        ),
                        spacing="2",
                        width="100%",
                    ),
                    width="100%",
                    padding="2",
                    border=f"1px solid {rx.color('gray', 6)}",
                    border_radius="0.5rem",
                ),
                spacing="3",
                width="100%",
            ),
            width="100%",
        )

    def _render_kv_item(self, route_idx: int, collection: str, item_idx: int) -> rx.Component:
        """Render a key-value item (header)."""
        item = LoadTestState.ws_routes[route_idx].headers[item_idx]
        return rx.hstack(
            rx.input(
                placeholder="Header name",
                value=item.key,
                on_change=lambda v: LoadTestState.update_ws_header(route_idx, item_idx, "key", v),
                flex="1",
            ),
            rx.input(
                placeholder="Header value",
                value=item.value,
                on_change=lambda v: LoadTestState.update_ws_header(route_idx, item_idx, "value", v),
                flex="2",
            ),
            rx.button(
                rx.icon("trash-2", size=16),
                on_click=lambda: LoadTestState.remove_ws_header(route_idx, item_idx),
                size="1",
                variant="ghost",
                color_scheme="red",
            ),
            width="100%",
            spacing="1",
        )

    def _render_extractor(self, route_idx: int, ext_idx: int) -> rx.Component:
        """Render an extractor configuration."""
        ext = LoadTestState.ws_routes[route_idx].extractors[ext_idx]
        return rx.hstack(
            rx.select(
                ["body", "header", "status"],
                value=ext.source,
                on_change=lambda v: LoadTestState.update_ws_extractor(route_idx, ext_idx, "source", v),
                width="25%",
            ),
            rx.input(
                placeholder="JSONPath or regex",
                value=ext.rule,
                on_change=lambda v: LoadTestState.update_ws_extractor(route_idx, ext_idx, "rule", v),
                width="35%",
            ),
            rx.input(
                placeholder="Variable name",
                value=ext.var_name,
                on_change=lambda v: LoadTestState.update_ws_extractor(route_idx, ext_idx, "var_name", v),
                width="30%",
            ),
            rx.button(
                rx.icon("trash-2", size=16),
                on_click=lambda: LoadTestState.remove_ws_extractor(route_idx, ext_idx),
                size="1",
                variant="ghost",
                color_scheme="red",
            ),
            width="100%",
            spacing="1",
        )

    def _render_injection(self, route_idx: int, inj_idx: int) -> rx.Component:
        """Render an injection configuration."""
        inj = LoadTestState.ws_routes[route_idx].injections[inj_idx]
        return rx.hstack(
            rx.select(
                ["path", "header", "body"],
                value=inj.into,
                on_change=lambda v: LoadTestState.update_ws_injection(route_idx, inj_idx, "into", v),
                width="25%",
            ),
            rx.input(
                placeholder="Key/field name",
                value=inj.key,
                on_change=lambda v: LoadTestState.update_ws_injection(route_idx, inj_idx, "key", v),
                width="35%",
            ),
            rx.input(
                placeholder="Variable to inject",
                value=inj.var_name,
                on_change=lambda v: LoadTestState.update_ws_injection(route_idx, inj_idx, "var_name", v),
                width="30%",
            ),
            rx.button(
                rx.icon("trash-2", size=16),
                on_click=lambda: LoadTestState.remove_ws_injection(route_idx, inj_idx),
                size="1",
                variant="ghost",
                color_scheme="red",
            ),
            width="100%",
            spacing="1",
        )

    def validate_routes(self, routes: list[dict]) -> bool:
        """Validate WebSocket routes."""
        return all(r.get("path") for r in routes)
