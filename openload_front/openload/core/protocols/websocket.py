"""WebSocket protocol plugin — full route editor with headers, extractors, injections, validators."""

from typing import Any

import reflex as rx

from ...pages.create_test.common import body_payload_editor, import_dialog, key_value_editor, top_field
from ...states import LoadTestState
from .base import ProtocolPlugin

EXTRACTOR_SOURCE_OPTIONS = ["body", "header", "status"]
INJECTION_INTO_OPTIONS = ["path", "query", "header", "body"]
VALIDATOR_TYPE_OPTIONS = ["exact", "regex", "jsonpath"]

# Valid WebSocket close status codes (wire-sendable per RFC 6455 + IANA registry).
WS_CLOSE_CODE_OPTIONS = [
    "1000",
    "1001",
    "1002",
    "1003",
    "1007",
    "1008",
    "1009",
    "1010",
    "1011",
    "1012",
    "1013",
    "1014",
]

_WS_CLOSE_CODE_TOOLTIP = (
    "Supported WebSocket close codes:\n"
    "1000 - Normal Closure\n"
    "1001 - Going Away\n"
    "1002 - Protocol Error\n"
    "1003 - Unsupported Data\n"
    "1007 - Invalid Frame Payload Data\n"
    "1008 - Policy Violation\n"
    "1009 - Message Too Big\n"
    "1010 - Mandatory Extension\n"
    "1011 - Internal Error\n"
    "1012 - Service Restart\n"
    "1013 - Try Again Later\n"
    "1014 - Bad Gateway"
)


def _update_ws_route(index: int, field: str):
    return lambda value: LoadTestState.update_active_ws_route(index, field, value)  # type: ignore[reportCallIssue]


class WebSocketProtocol(ProtocolPlugin):
    """WebSocket protocol plugin with full route/extractor/injection/validator configuration."""

    protocol_name = "websocket"
    label = "WebSocket"
    icon = "wifi"

    def render_config_form(self) -> rx.Component:
        """Config is handled by the main state; no protocol-specific form needed."""
        return rx.fragment()

    def render_routes_editor(self) -> rx.Component:
        return rx.vstack(
            rx.cond(
                LoadTestState.active_scenario_ws_routes.length() > 0,
                rx.vstack(
                    rx.foreach(
                        LoadTestState.active_scenario_ws_routes,
                        lambda route, idx: self._render_route_card(route, idx),
                    ),
                    spacing="4",
                    width="100%",
                ),
                rx.box(
                    rx.text(
                        "No WebSocket routes configured. Click 'Add Route' to get started.",
                        size="2",
                        color=rx.color("gray", 10),
                    ),
                    padding="1rem",
                    border=f"1px dashed {rx.color('gray', 6)}",
                    border_radius="0.75rem",
                    width="100%",
                ),
            ),
            rx.button(
                rx.hstack(
                    rx.icon("plus", size=16),
                    rx.text("Add WebSocket Route"),
                    spacing="2",
                ),
                on_click=LoadTestState.add_active_ws_route,  # type: ignore[reportArgumentType]
                width="100%",
                color_scheme="blue",
                variant="soft",
                size="2",
            ),
            spacing="4",
            width="100%",
        )

    def _render_route_card(self, route: Any, index: int) -> rx.Component:
        return rx.card(
            rx.vstack(
                rx.hstack(
                    rx.badge(f"Route {index + 1}", size="2", color_scheme="blue"),
                    rx.spacer(),
                    rx.button(
                        "Remove",
                        size="2",
                        variant="soft",
                        color_scheme="red",
                        on_click=LoadTestState.remove_active_ws_route(index),  # type: ignore[reportCallIssue]
                    ),
                    width="100%",
                    align="center",
                ),
                top_field(
                    "WebSocket Path",
                    "Relative path below the main WebSocket URL.",
                    rx.input(
                        placeholder="/ws/chat",
                        value=route.path,
                        on_change=_update_ws_route(index, "path"),
                        size="3",
                        width="100%",
                    ),
                ),
                rx.grid(
                    rx.vstack(
                        rx.text("Weight", size="3", weight="bold"),
                        rx.input(
                            placeholder="100",
                            value=route.weight,
                            on_change=_update_ws_route(index, "weight"),
                            type="number",
                            min="1",
                            width="100%",
                        ),
                        rx.text(
                            "Relative execution weight for this route.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("P99 Max RT (ms)", size="3", weight="bold"),
                        rx.input(
                            placeholder="5000",
                            value=route.p99_latency_ms,
                            on_change=_update_ws_route(index, "p99_latency_ms"),
                            type="number",
                            min="1",
                            width="100%",
                        ),
                        rx.text(
                            "Route-level SLA threshold for p99 latency.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("Request Timeout (ms)", size="3", weight="bold"),
                        rx.input(
                            placeholder="0",
                            value=route.timeout_ms,
                            on_change=_update_ws_route(index, "timeout_ms"),
                            type="number",
                            min="0",
                            width="100%",
                        ),
                        rx.text(
                            "0 = backend default timeout.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    columns="3",
                    spacing="4",
                    width="100%",
                ),
                rx.grid(
                    key_value_editor(
                        index,
                        "headers",
                        "Upgrade Headers",
                        "Headers sent with the WebSocket upgrade request.",
                        route.headers,
                    ),
                    key_value_editor(
                        index,
                        "query_params",
                        "Query Params",
                        "Optional query params appended to WebSocket URL.",
                        route.query_params,
                    ),
                    columns="2",
                    spacing="4",
                    width="100%",
                ),
                body_payload_editor(index, route.body_payload),
                rx.grid(
                    rx.vstack(
                        rx.text("Message Interval (ms)", size="3", weight="bold"),
                        rx.input(
                            placeholder="1000",
                            value=route.message_interval_ms,
                            on_change=_update_ws_route(index, "message_interval_ms"),
                            type="number",
                            min="0",
                            width="100%",
                        ),
                        rx.text(
                            "Delay between sends per VU. 0 = as fast as the server responds.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("Read Timeout (ms)", size="3", weight="bold"),
                        rx.input(
                            placeholder="5000",
                            value=route.read_timeout_ms,
                            on_change=_update_ws_route(index, "read_timeout_ms"),
                            type="number",
                            min="100",
                            width="100%",
                        ),
                        rx.text(
                            "How long to wait for each server message before timing out.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    columns="2",
                    spacing="4",
                    width="100%",
                ),
                rx.grid(
                    rx.vstack(
                        rx.hstack(
                            rx.text("Close Code", size="3", weight="bold"),
                            rx.tooltip(
                                rx.icon("info", size=14, color=rx.color("gray", 10)),
                                content=_WS_CLOSE_CODE_TOOLTIP,
                            ),
                            spacing="1",
                            align="center",
                        ),
                        rx.select(
                            WS_CLOSE_CODE_OPTIONS,
                            value=route.close_code,
                            on_change=_update_ws_route(index, "close_code"),
                            width="100%",
                        ),
                        rx.text(
                            "Status code sent in the close frame at test end.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("Close Reason", size="3", weight="bold"),
                        rx.input(
                            placeholder="(empty)",
                            value=route.close_reason,
                            on_change=_update_ws_route(index, "close_reason"),
                            width="100%",
                        ),
                        rx.text(
                            "Optional reason text in the close frame (max 123 bytes).",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="2",
                        align="start",
                        width="100%",
                    ),
                    columns="2",
                    spacing="4",
                    width="100%",
                ),
                rx.hstack(
                    rx.checkbox(
                        checked=route.rotate_on_reconnect,
                        on_change=LoadTestState.update_active_ws_route_bool(index, "rotate_on_reconnect"),  # type: ignore[reportCallIssue]
                    ),
                    rx.vstack(
                        rx.text("Rotate token on reconnect", size="3", weight="bold"),
                        rx.text(
                            "Re-resolve round-robin query params on every reconnect. "
                            "Use with token arrays so each new connection gets the next token.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                        align="start",
                    ),
                    spacing="3",
                    align="start",
                    width="100%",
                ),
                rx.hstack(
                    rx.checkbox(
                        checked=route.hold_connection,
                        on_change=LoadTestState.update_active_ws_route_bool(index, "hold_connection"),  # type: ignore[reportCallIssue]
                    ),
                    rx.vstack(
                        rx.text("Maintain connections (hold to end)", size="3", weight="bold"),
                        rx.text(
                            "Open each connection once and hold it open until the run ends instead of "
                            "reconnecting when idle — for connection-capacity / leak tests. An idle read no "
                            "longer counts as a failure. Leave the message empty to hold passively; set a "
                            "message to send it once (e.g. a subscribe frame) and then hold; or set a message "
                            "plus a message interval to send periodically (heartbeat) while holding.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                        align="start",
                    ),
                    spacing="3",
                    align="start",
                    width="100%",
                ),
                rx.divider(),
                self._render_extractors_section(route, index),
                self._render_injections_section(route, index),
                self._render_dataset_injections_section(route, index),
                self._render_validators_section(route, index),
                import_dialog(index),
                spacing="4",
                width="100%",
            ),
            width="100%",
        )

    # ── Headers ──
    def _render_headers_section(self, route: Any, route_index: int) -> rx.Component:
        def header_row(header: Any, h_idx: int) -> rx.Component:
            return rx.hstack(
                rx.input(
                    value=header.key,
                    placeholder="Authorization",
                    on_change=lambda v: LoadTestState.update_active_ws_header(route_index, h_idx, "key", v),  # type: ignore[reportCallIssue]
                    flex="1",
                ),
                rx.input(
                    value=header.value,
                    placeholder="Bearer token",
                    on_change=lambda v: LoadTestState.update_active_ws_header(route_index, h_idx, "value", v),  # type: ignore[reportCallIssue]
                    flex="2",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_active_ws_header(route_index, h_idx),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
                spacing="2",
            )

        return rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.text("Upgrade Headers", size="3", weight="bold"),
                    rx.text(
                        "Headers sent with the WebSocket upgrade request (e.g. auth).",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.button(
                    rx.icon("plus", size=13),
                    "Add Header",
                    size="2",
                    variant="soft",
                    on_click=LoadTestState.add_active_ws_header(route_index),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
            ),
            rx.cond(
                route.headers.length() > 0,
                rx.vstack(
                    rx.foreach(route.headers, header_row),
                    spacing="2",
                    width="100%",
                ),
                rx.box(
                    rx.text("No headers.", size="2", color=rx.color("gray", 10)),
                    padding="0.5rem",
                ),
            ),
            spacing="2",
            width="100%",
        )

    # ── Extractors ──
    def _render_extractors_section(self, route: Any, route_index: int) -> rx.Component:
        def extractor_row(ext: Any, e_idx: int) -> rx.Component:
            return rx.hstack(
                rx.select(
                    EXTRACTOR_SOURCE_OPTIONS,
                    value=ext.source,
                    on_change=lambda v: LoadTestState.update_active_ws_extractor(route_index, e_idx, "source", v),  # type: ignore[reportCallIssue]
                    width="110px",
                ),
                rx.input(
                    value=ext.rule,
                    placeholder="$.session_id  or  token=([^&]+)",
                    on_change=lambda v: LoadTestState.update_active_ws_extractor(route_index, e_idx, "rule", v),  # type: ignore[reportCallIssue]
                    flex="2",
                ),
                rx.input(
                    value=ext.var_name,
                    placeholder="var name",
                    on_change=lambda v: LoadTestState.update_active_ws_extractor(route_index, e_idx, "var_name", v),  # type: ignore[reportCallIssue]
                    flex="1",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_active_ws_extractor(route_index, e_idx),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
                spacing="2",
            )

        return rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.hstack(
                        rx.icon("arrow-down-from-line", size=14, color=rx.color("orange", 10)),
                        rx.text("Extract from Server Messages", size="3", weight="bold"),
                        align="center",
                        spacing="1",
                    ),
                    rx.text(
                        "Pull values out of incoming WebSocket messages into named variables for later routes.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.button(
                    rx.icon("plus", size=14),
                    "Add Extractor",
                    size="2",
                    variant="soft",
                    color_scheme="orange",
                    on_click=LoadTestState.add_active_ws_extractor(route_index),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
            ),
            rx.cond(
                route.extractors.length() > 0,
                rx.vstack(
                    rx.hstack(
                        rx.text("Source", size="2", color=rx.color("gray", 10), width="110px"),
                        rx.text("Rule (JSONPath or regex)", size="2", color=rx.color("gray", 10), flex="2"),
                        rx.text("Variable name", size="2", color=rx.color("gray", 10), flex="1"),
                        rx.box(width="32px"),
                        width="100%",
                        spacing="2",
                    ),
                    rx.foreach(route.extractors, extractor_row),
                    spacing="2",
                    width="100%",
                ),
                rx.box(
                    rx.text("No extractors.", size="2", color=rx.color("gray", 10)),
                    padding="0.5rem",
                ),
            ),
            spacing="2",
            width="100%",
        )

    # ── Injections ──
    def _render_injections_section(self, route: Any, route_index: int) -> rx.Component:
        def injection_row(inj: Any, i_idx: int) -> rx.Component:
            return rx.hstack(
                rx.select(
                    INJECTION_INTO_OPTIONS,
                    value=inj.into,
                    on_change=lambda v: LoadTestState.update_active_ws_injection(route_index, i_idx, "into", v),  # type: ignore[reportCallIssue]
                    width="90px",
                ),
                rx.input(
                    value=inj.key,
                    placeholder="key / placeholder",
                    on_change=lambda v: LoadTestState.update_active_ws_injection(route_index, i_idx, "key", v),  # type: ignore[reportCallIssue]
                    flex="1",
                ),
                rx.input(
                    value=inj.var_name,
                    placeholder="var name",
                    on_change=lambda v: LoadTestState.update_active_ws_injection(route_index, i_idx, "var_name", v),  # type: ignore[reportCallIssue]
                    flex="1",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_active_ws_injection(route_index, i_idx),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
                spacing="2",
            )

        return rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.hstack(
                        rx.icon("arrow-up-to-line", size=14, color=rx.color("blue", 10)),
                        rx.text("Inject Variables", size="3", weight="bold"),
                        align="center",
                        spacing="1",
                    ),
                    rx.text(
                        "Insert variables captured by earlier routes into this message payload or headers.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.button(
                    rx.icon("plus", size=14),
                    "Add Injection",
                    size="2",
                    variant="soft",
                    color_scheme="blue",
                    on_click=LoadTestState.add_active_ws_injection(route_index),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
            ),
            rx.cond(
                route.injections.length() > 0,
                rx.vstack(
                    rx.hstack(
                        rx.text("Into", size="2", color=rx.color("gray", 10), width="90px"),
                        rx.text("Key / placeholder", size="2", color=rx.color("gray", 10), flex="1"),
                        rx.text("Variable name", size="2", color=rx.color("gray", 10), flex="1"),
                        rx.box(width="32px"),
                        width="100%",
                        spacing="2",
                    ),
                    rx.foreach(route.injections, injection_row),
                    spacing="2",
                    width="100%",
                ),
                rx.box(
                    rx.text("No injections.", size="2", color=rx.color("gray", 10)),
                    padding="0.5rem",
                ),
            ),
            spacing="2",
            width="100%",
        )

    # ── Dataset Injections ──
    def _render_dataset_injections_section(self, route: Any, route_index: int) -> rx.Component:
        def dataset_injection_row(dinj: Any, didx: int) -> rx.Component:
            return rx.hstack(
                rx.select(
                    INJECTION_INTO_OPTIONS,
                    value=dinj.into,
                    on_change=lambda v: LoadTestState.update_active_ws_dataset_injection(route_index, didx, "into", v),  # type: ignore[reportCallIssue]
                    width="90px",
                ),
                rx.input(
                    value=dinj.key,
                    placeholder="key / placeholder",
                    on_change=lambda v: LoadTestState.update_active_ws_dataset_injection(route_index, didx, "key", v),  # type: ignore[reportCallIssue]
                    flex="1",
                ),
                rx.box(
                    rx.select(
                        LoadTestState.selected_dataset_columns,
                        placeholder="column…",
                        value=dinj.var_name,
                        on_change=lambda v: LoadTestState.update_active_ws_dataset_injection(
                            route_index, didx, "var_name", v
                        ),  # type: ignore[reportCallIssue]
                        width="100%",
                    ),
                    flex="1",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_active_ws_dataset_injection(route_index, didx),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
                spacing="2",
            )

        return rx.cond(
            LoadTestState.selected_dataset_id != "",
            rx.vstack(
                rx.hstack(
                    rx.vstack(
                        rx.hstack(
                            rx.icon("database", size=14, color=rx.color("purple", 10)),
                            rx.text("Dataset Inject", size="3", weight="bold"),
                            align="center",
                            spacing="1",
                        ),
                        rx.text(
                            "Map a dataset column into this message or headers. Each VU reads its assigned row value.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.spacer(),
                    rx.button(
                        rx.icon("plus", size=14),
                        "Add Dataset Inject",
                        size="2",
                        variant="soft",
                        color_scheme="purple",
                        on_click=LoadTestState.add_active_ws_dataset_injection(route_index),  # type: ignore[reportCallIssue]
                    ),
                    width="100%",
                    align="center",
                ),
                rx.cond(
                    route.dataset_injections.length() > 0,
                    rx.vstack(
                        rx.hstack(
                            rx.text("Into", size="2", color=rx.color("gray", 10), width="90px"),
                            rx.text("Key / placeholder", size="2", color=rx.color("gray", 10), flex="1"),
                            rx.text("Dataset column", size="2", color=rx.color("gray", 10), flex="1"),
                            rx.box(width="32px"),
                            width="100%",
                            spacing="2",
                        ),
                        rx.foreach(route.dataset_injections, dataset_injection_row),
                        spacing="2",
                        width="100%",
                    ),
                    rx.box(
                        rx.text(
                            "No dataset injections added. Add one to map a column value into this message.",
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        padding="0.5rem",
                    ),
                ),
                spacing="3",
                width="100%",
            ),
        )

    # ── Validators ──
    def _render_validators_section(self, route: Any, route_index: int) -> rx.Component:
        def validator_row(val: Any, v_idx: int) -> rx.Component:
            return rx.hstack(
                rx.select(
                    VALIDATOR_TYPE_OPTIONS,
                    value=val.type,
                    on_change=lambda v: LoadTestState.update_active_ws_validator(route_index, v_idx, "type", v),  # type: ignore[reportCallIssue]
                    width="90px",
                ),
                rx.input(
                    value=val.rule,
                    placeholder="exact match | regex pattern | $.jsonpath",
                    on_change=lambda v: LoadTestState.update_active_ws_validator(route_index, v_idx, "rule", v),  # type: ignore[reportCallIssue]
                    flex="2",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_active_ws_validator(route_index, v_idx),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
                spacing="2",
            )

        return rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.hstack(
                        rx.icon("message_circle_check", size=14, color=rx.color("green", 10)),
                        rx.text("Validate Response", size="3", weight="bold"),
                        align="center",
                        spacing="1",
                    ),
                    rx.text(
                        "Verify server response matches expected criteria.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.button(
                    rx.icon("plus", size=14),
                    "Add Validator",
                    size="2",
                    variant="soft",
                    color_scheme="green",
                    on_click=LoadTestState.add_active_ws_validator(route_index),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
            ),
            rx.cond(
                route.validators.length() > 0,
                rx.vstack(
                    rx.hstack(
                        rx.text("Type", size="2", color=rx.color("gray", 10), width="90px"),
                        rx.text(
                            "Rule (exact string | regex | JSONPath)", size="2", color=rx.color("gray", 10), flex="2"
                        ),
                        rx.box(width="32px"),
                        width="100%",
                        spacing="2",
                    ),
                    rx.foreach(route.validators, validator_row),
                    spacing="2",
                    width="100%",
                ),
                rx.box(
                    rx.text("No validators configured (all responses pass).", size="2", color=rx.color("gray", 10)),
                    padding="0.5rem",
                ),
            ),
            spacing="2",
            width="100%",
        )

    def validate_routes(self, routes: list) -> bool:
        return all(r.get("path") for r in routes)
