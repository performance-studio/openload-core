"""gRPC tab for load testing."""

import reflex as rx

from ...core.protocols import get_protocol
from ...states import LoadTestState
from .common import global_hook_editor, top_field
from .http_tab import (
    global_load_config_card,
    run_type_card,
    submission_card,
    warmup_settings_card,
)
from .http_tab import (
    route_row as http_route_row,
)
from .scenarios_tab_bar import scenarios_tab_bar


def grpc_scenario_config_card() -> rx.Component:
    """Per-scenario: URL + test name + (for pre/post) kind selector."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("gRPC Load Test", size="6"),
                    rx.text(
                        "Configure target server and test metadata. Pre/post scenarios can be HTTP or gRPC.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.cond(
                    LoadTestState.active_is_main,
                    rx.badge("Main (gRPC)", size="2", color_scheme="green"),
                    rx.cond(
                        LoadTestState.active_scenario_is_grpc,
                        rx.badge("Scenario (gRPC)", size="2", color_scheme="purple"),
                        rx.badge("Scenario (HTTP)", size="2", color_scheme="orange"),
                    ),
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            top_field(
                "gRPC Server Address",
                "Server address in format host:port (e.g., localhost:50051).",
                rx.input(
                    placeholder="localhost:50051 or grpc.example.com:443",
                    value=LoadTestState.active_scenario_target_url,
                    on_change=LoadTestState.set_active_scenario_url,
                    size="3",
                    width="100%",
                ),
            ),
            # Non-main scenarios get a kind selector
            rx.cond(
                LoadTestState.active_is_main,
                rx.box(),
                top_field(
                    "Scenario Protocol",
                    "Pre/post scenarios can use HTTP (e.g. login/cleanup) or gRPC.",
                    rx.select(
                        LoadTestState.scenario_kind_options,
                        value=LoadTestState.active_scenario_kind,
                        on_change=LoadTestState.set_active_scenario_kind,
                    ),
                ),
            ),
            rx.grid(
                rx.vstack(
                    rx.text("Test Name", size="3", weight="bold"),
                    rx.input(
                        value=LoadTestState.active_scenario_test_name,
                        placeholder="My gRPC Load Test",
                        on_change=LoadTestState.set_active_scenario_test_name,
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
                        "Link this test to a project for organization.",
                        rx.select(
                            LoadTestState.projects_list,
                            value=LoadTestState.selected_project_iid,
                            on_change=LoadTestState.on_select_project,
                        ),
                    ),
                    rx.cond(
                        LoadTestState.selected_project_iid != "",
                        top_field(
                            "Service (Optional)",
                            "Link to a specific service within the project.",
                            rx.select(
                                LoadTestState.services_list,
                                value=LoadTestState.selected_service_iid,
                                on_change=LoadTestState.on_select_service,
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


def grpc_routes_card() -> rx.Component:
    """gRPC routes card — delegates to protocol plugin for gRPC, or renders HTTP routes for http pre/post."""
    grpc_protocol = get_protocol("grpc")
    if not grpc_protocol:
        return rx.text("gRPC protocol plugin not found")

    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("Routes & Methods", size="5"),
                    rx.cond(
                        LoadTestState.active_scenario_is_grpc,
                        rx.text(
                            "Define gRPC methods to call during the load test.",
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
                    LoadTestState.active_scenario_is_grpc,
                    rx.badge(LoadTestState.active_scenario_grpc_route_count_label, size="2", color_scheme="purple"),
                    rx.badge(LoadTestState.active_scenario_route_count_label, size="2", color_scheme="orange"),
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            rx.cond(
                LoadTestState.active_scenario_is_grpc,
                rx.vstack(
                    rx.hstack(
                        rx.spacer(),
                        rx.button(
                            "+ Add Method",
                            size="2",
                            on_click=LoadTestState.add_active_grpc_route,
                        ),
                        width="100%",
                    ),
                    grpc_protocol.render_routes_editor(),
                    spacing="4",
                    width="100%",
                ),
                rx.vstack(
                    rx.hstack(
                        rx.spacer(),
                        rx.button(
                            "Add HTTP Route",
                            size="2",
                            on_click=LoadTestState.add_active_http_route,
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


def grpc_info_card() -> rx.Component:
    """Information about gRPC JSON codec requirements."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.icon("info", color=rx.color("blue", 10), size=20),
                rx.vstack(
                    rx.text("gRPC JSON Codec Mode", size="3", weight="bold"),
                    rx.text(
                        "This runner uses JSON codec mode for gRPC requests. "
                        "Requires a gRPC server with JSON transcoding enabled (grpc-gateway, Envoy proxy, or custom JSON codec).",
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
        border=f"1px solid {rx.color('blue', 6)}",
        bg=rx.color("blue", 2),
    )


def grpc_payload_card() -> rx.Component:
    """Show the payload that will be sent."""
    return rx.card(
        rx.vstack(
            rx.heading("Planned Payload", size="5"),
            rx.code_block(
                LoadTestState.grpc_payload_preview,
                language="json",
                font_size="0.75rem",
                width="100%",
                overflow_x="auto",
            ),
            spacing="2",
            width="100%",
        ),
        width="100%",
    )


def grpc_tab() -> rx.Component:
    """gRPC load test tab."""
    return rx.vstack(
        scenarios_tab_bar(),
        global_hook_editor(is_pre=True),
        global_hook_editor(is_pre=False),
        grpc_scenario_config_card(),
        grpc_info_card(),
        grpc_routes_card(),
        global_load_config_card(),
        warmup_settings_card(),
        run_type_card(),
        grpc_payload_card(),
        submission_card(can_submit=LoadTestState.can_submit_grpc),
        spacing="4",
        width="100%",
        align="start",
    )
