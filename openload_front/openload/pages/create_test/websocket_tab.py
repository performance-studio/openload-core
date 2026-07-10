"""WebSocket tab — full HTTP-parity create-test experience.

Structure mirrors http_tab.py:
  • scenarios tab bar (shared; pre/post scenarios can be HTTP or WebSocket)
  • per-scenario config card (URL + test name + kind toggle for non-main)
  • routes card (WebSocket routes from protocol plugin, or HTTP routes for pre/post with kind=http)
  • shared load / warmup / run-type / submission cards
"""

import reflex as rx

from ...core.protocols import get_protocol
from ...states import LoadTestState
from .common import global_hook_editor, top_field
from .http_tab import (
    dataset_source_card,
    global_load_config_card,
    paste_payload_dialog,
    run_type_card,
    warmup_settings_card,
)
from .http_tab import (
    route_row as http_route_row,
)
from .scenarios_tab_bar import scenarios_tab_bar


def ws_scenario_config_card() -> rx.Component:
    """Per-scenario: URL + test name + (for pre/post) kind selector."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("WebSocket Load Test", size="6"),
                    rx.text(
                        "Configure target URL and scenario shape. Pre/post scenarios can be HTTP or WebSocket.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.cond(
                    LoadTestState.active_is_main,
                    rx.badge("Main (WS)", size="2", color_scheme="green"),
                    rx.cond(
                        LoadTestState.active_scenario_is_ws,
                        rx.badge("Scenario (WS)", size="2", color_scheme="blue"),
                        rx.badge("Scenario (HTTP)", size="2", color_scheme="orange"),
                    ),
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            top_field(
                "Main URL",
                rx.cond(
                    LoadTestState.active_scenario_is_ws,
                    rx.text("Use ws:// or wss:// for WebSocket scenarios.", size="2", color=rx.color("gray", 11)),
                    rx.text("Base HTTP host for this scenario.", size="2", color=rx.color("gray", 11)),
                ),
                rx.input(
                    value=LoadTestState.active_scenario_target_url,
                    placeholder="ws://api.example.com/socket",
                    size="3",
                    on_change=LoadTestState.set_active_scenario_url,  # type: ignore[reportArgumentType]
                    width="100%",
                ),
            ),
            # Non-main scenarios get a kind selector
            rx.cond(
                LoadTestState.active_is_main,
                rx.box(),
                top_field(
                    "Scenario Protocol",
                    "Pre/post scenarios can use HTTP (e.g. login/cleanup) or WebSocket.",
                    rx.select(
                        LoadTestState.scenario_kind_options,
                        value=LoadTestState.active_scenario_kind,
                        on_change=LoadTestState.set_active_scenario_kind,  # type: ignore[reportArgumentType]
                    ),
                ),
            ),
            rx.grid(
                rx.vstack(
                    rx.text("Test Name", size="3", weight="bold"),
                    rx.input(
                        value=LoadTestState.active_scenario_test_name,
                        placeholder="WebSocket chat smoke",
                        on_change=LoadTestState.set_active_scenario_test_name,  # type: ignore[reportArgumentType]
                        is_disabled=~LoadTestState.active_is_main,
                        color=rx.cond(
                            LoadTestState.active_is_main,
                            rx.color("gray", 12),
                            rx.color("gray", 8),
                        ),
                    ),
                    rx.text(
                        rx.cond(
                            LoadTestState.active_is_main,
                            "Human-readable label for the run entry.",
                            "(Only applies to main scenario)",
                        ),
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="2",
                    align="start",
                    width="100%",
                ),
                columns="1",
                spacing="4",
                width="100%",
            ),
            # Project / service shown only on Main scenario
            rx.cond(
                LoadTestState.active_is_main,
                rx.grid(
                    top_field(
                        "Project *",
                        "Select the project for this test (required).",
                        rx.select(
                            LoadTestState.projects_list,
                            value=LoadTestState.selected_project_iid,
                            on_change=LoadTestState.on_select_project,  # type: ignore[reportArgumentType]
                            placeholder="Choose project",
                        ),
                    ),
                    rx.cond(
                        LoadTestState.selected_project_iid != "",
                        top_field(
                            "Service *",
                            "Select the service for this test (required).",
                            rx.select(
                                LoadTestState.services_list,
                                value=LoadTestState.selected_service_iid,
                                on_change=LoadTestState.on_select_service,  # type: ignore[reportArgumentType]
                                placeholder="Choose service",
                            ),
                        ),
                        rx.box(),
                    ),
                    columns="2",
                    spacing="4",
                    width="100%",
                ),
                rx.box(),
            ),
            spacing="5",
            width="100%",
        ),
        width="100%",
    )


def ws_routes_card() -> rx.Component:
    """Routes card — delegates to protocol plugin for WS, or renders HTTP routes for http pre/post."""
    ws_protocol = get_protocol("websocket")
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("Routes & Messages", size="5"),
                    rx.cond(
                        LoadTestState.active_scenario_is_ws,
                        rx.text(
                            "Each WebSocket route configures a path, message payload, send interval, "
                            "read timeout, and variable extraction/injection.",
                            size="3",
                            color=rx.color("gray", 11),
                        ),
                        rx.text(
                            "HTTP routes run before/after the main load phase (e.g. login then cleanup).",
                            size="3",
                            color=rx.color("gray", 11),
                        ),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.cond(
                    LoadTestState.active_scenario_is_ws,
                    rx.badge(LoadTestState.active_scenario_ws_route_count_label, size="2", color_scheme="blue"),
                    rx.badge(LoadTestState.active_scenario_route_count_label, size="2", color_scheme="orange"),
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            rx.cond(
                LoadTestState.active_scenario_is_ws,
                ws_protocol.render_routes_editor(),
                rx.vstack(
                    rx.hstack(
                        rx.spacer(),
                        rx.button(
                            "Add HTTP Route",
                            size="2",
                            on_click=LoadTestState.add_active_http_route,  # type: ignore[reportArgumentType]
                        ),
                        width="100%",
                    ),
                    rx.foreach(LoadTestState.active_scenario_http_routes, http_route_row),
                    spacing="4",
                    width="100%",
                ),
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def ws_contract_and_payload_cards() -> rx.Component:
    return rx.grid(
        rx.card(
            rx.vstack(
                rx.heading("Execution Contract", size="5"),
                rx.hstack(
                    rx.badge(
                        f"Profile: {LoadTestState.load_profile}",
                        size="2",
                        color_scheme="blue",
                    ),
                    rx.badge(
                        LoadTestState.ws_route_count_label,
                        size="2",
                        color_scheme="green",
                    ),
                    rx.badge("kind: websocket", size="2", color_scheme="violet"),
                    spacing="2",
                    wrap="wrap",
                ),
                rx.text(
                    "Load mode forces workers for WebSocket (persistent connections per VU). "
                    "Latency metrics track message round-trip time.",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        rx.card(
            rx.vstack(
                rx.hstack(
                    rx.heading("Planned Payload", size="5"),
                    rx.spacer(),
                    paste_payload_dialog(),
                    width="100%",
                    align="center",
                ),
                rx.text(
                    "Full payload sent to the create-run endpoint, including all pre/post scenarios.",
                    size="3",
                    color=rx.color("gray", 11),
                ),
                rx.box(
                    rx.text(
                        LoadTestState.ws_payload_preview,
                        white_space="pre-wrap",
                        font_family="monospace",
                        size="2",
                    ),
                    width="100%",
                    max_height="360px",
                    overflow_y="auto",
                    padding="1rem",
                    border=f"1px solid {rx.color('gray', 5)}",
                    border_radius="0.75rem",
                    bg=rx.color("gray", 2),
                ),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        columns="2",
        spacing="4",
        width="100%",
    )


def ws_submission_card() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.button(
                    "Reset",
                    variant="soft",
                    on_click=LoadTestState.reset_ws_form,  # type: ignore[reportArgumentType]
                ),
                rx.cond(
                    LoadTestState.is_editing_scheduled_run,
                    rx.button(
                        "Save Changes",
                        on_click=LoadTestState.submit_scheduled_run_edit,  # type: ignore[reportArgumentType]
                        disabled=~LoadTestState.can_submit_ws,
                    ),
                    rx.button(
                        "Create WebSocket Run",
                        on_click=LoadTestState.submit_http_test,  # type: ignore[reportArgumentType]
                        disabled=~LoadTestState.can_submit_ws,
                    ),
                ),
                spacing="3",
            ),
            rx.cond(
                LoadTestState.submission_message,
                rx.box(
                    rx.text(
                        LoadTestState.submission_message,
                        color=rx.cond(
                            LoadTestState.submission_error,
                            rx.color("red", 11),
                            rx.color("green", 11),
                        ),
                    ),
                    width="100%",
                ),
            ),
            rx.cond(
                LoadTestState.last_response,
                rx.box(
                    rx.text(
                        LoadTestState.last_response,
                        white_space="pre-wrap",
                        font_family="monospace",
                        size="2",
                    ),
                    width="100%",
                    max_height="220px",
                    overflow_y="auto",
                    padding="1rem",
                    border=f"1px solid {rx.color('gray', 5)}",
                    border_radius="0.75rem",
                    bg=rx.color("gray", 2),
                ),
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def ws_load_mode_warning_card() -> rx.Component:
    """Warning about using workers mode instead of RPS for WebSocket."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.icon("triangle-alert", color=rx.color("orange", 10), size=20),
                rx.vstack(
                    rx.text("Use Workers Mode for WebSocket", size="3", weight="bold"),
                    rx.text(
                        "WebSocket requires persistent connections (workers mode). "
                        "RPS mode is not supported because each request maintains an open connection. "
                        "Connections are pooled per unique target URL.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                ),
                width="100%",
                spacing="3",
            ),
            width="100%",
        ),
        width="100%",
        border=f"1px solid {rx.color('orange', 6)}",
        bg=rx.color("orange", 2),
    )


def ws_failure_percentage_card() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.heading("WebSocket Failure Tolerance", size="5"),
            rx.text(
                "WebSocket is unstable. Define acceptable failure percentage. Test completes if failures ≤ threshold.",
                size="3",
                color=rx.color("gray", 11),
            ),
            rx.input(
                value=LoadTestState.ws_failure_percentage,
                on_change=LoadTestState.set_ws_failure_percentage,  # type: ignore[reportArgumentType]
                type="number",
                min="0",
                max="100",
                width="200px",
                placeholder="5",
            ),
            rx.text(
                "Default: 5%. Enter percentage (0-100).",
                size="2",
                color=rx.color("gray", 10),
            ),
            spacing="3",
            width="100%",
        ),
        width="100%",
    )


def websocket_tab() -> rx.Component:
    return rx.vstack(
        scenarios_tab_bar(),
        global_hook_editor(is_pre=True),
        global_hook_editor(is_pre=False),
        ws_scenario_config_card(),
        dataset_source_card(),
        ws_routes_card(),
        ws_load_mode_warning_card(),
        global_load_config_card(),
        ws_failure_percentage_card(),
        ws_contract_and_payload_cards(),
        warmup_settings_card(),
        run_type_card(),
        ws_submission_card(),
        spacing="4",
        width="100%",
        align="start",
    )
