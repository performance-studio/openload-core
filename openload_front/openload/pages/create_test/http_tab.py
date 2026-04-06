import reflex as rx

from ...states import LoadTestState
from .common import top_field, key_value_editor, body_payload_editor, import_dialog


def route_change(index: int, field: str):
    return lambda value: LoadTestState.update_http_route(index, field, value)


def route_row(route: rx.Var[dict], index: int) -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.badge(
                    f"Route {index + 1}",
                    size="2",
                    color_scheme="blue",
                ),
                rx.spacer(),
                rx.button(
                    "Remove",
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_http_route(index),
                ),
                width="100%",
                align="center",
            ),
            top_field(
                "Path",
                "Relative path below the main URL.",
                rx.input(
                    value=route.path,
                    placeholder="/v1/health",
                    size="3",
                    on_change=route_change(index, "path"),
                ),
            ),
            key_value_editor(
                index,
                "path_params",
                "Path Parameters",
                "Test values for path parameters like {petId}.",
                route.path_params,
            ),
            rx.grid(
                top_field(
                    "Method",
                    "HTTP verb for this route.",
                    rx.select(
                        LoadTestState.http_method_options,
                        value=route.method,
                        on_change=route_change(index, "method"),
                    ),
                ),
                top_field(
                    "Protocol",
                    "Override the main URL scheme if needed.",
                    rx.select(
                        LoadTestState.protocol_options,
                        value=route.scheme,
                        on_change=route_change(index, "scheme"),
                    ),
                ),
                top_field(
                    "HTTP Version",
                    "Keep inherit unless the endpoint requires a version.",
                    rx.select(
                        LoadTestState.http_version_options,
                        value=route.http_version,
                        on_change=route_change(index, "http_version"),
                    ),
                ),
                top_field(
                    "Weight",
                    "Relative execution weight for this route.",
                    rx.input(
                        value=route.weight,
                        type="number",
                        min="0",
                        on_change=route_change(index, "weight"),
                    ),
                ),
                columns="4",
                spacing="4",
                width="100%",
            ),
            rx.grid(
                top_field(
                    "Expected Status",
                    "Simple pass criterion for the route, such as 200.",
                    rx.input(
                        value=route.expected_status_code,
                        type="number",
                        min="100",
                        max="599",
                        on_change=route_change(index, "expected_status_code"),
                    ),
                ),
                top_field(
                    "P95 Max RT (ms)",
                    "Test passes this route if p95 stays below the value.",
                    rx.input(
                        value=route.p95_latency_ms,
                        type="number",
                        min="1",
                        on_change=route_change(index, "p95_latency_ms"),
                    ),
                ),
                columns="2",
                spacing="4",
                width="100%",
            ),
            rx.grid(
                key_value_editor(
                    index,
                    "query_params",
                    "Query Params",
                    "Optional query params to append to the route.",
                    route.query_params,
                ),
                key_value_editor(
                    index,
                    "headers",
                    "Headers",
                    "Optional request headers for this route.",
                    route.headers,
                ),
                columns="2",
                spacing="4",
                width="100%",
            ),
            body_payload_editor(index, route.body_payload),
            rx.divider(),
            import_dialog(index),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def http_config_card() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("HTTP Load Test", size="6"),
                    rx.text(
                        "Define a generic HTTP test contract now. "
                        "Execution attaches to POST /api/v1/runs later.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.badge("Phase 1", size="2", color_scheme="blue"),
                width="100%",
                align="center",
            ),
            rx.divider(),
            top_field(
                "Main URL",
                "Base host for the test. It stays full-width for long URLs.",
                rx.input(
                    value=LoadTestState.target_url,
                    placeholder="https://api.example.com",
                    size="3",
                    on_change=LoadTestState.set_target_url,
                    width="100%",
                ),
            ),
            rx.grid(
                top_field(
                    "Test Name",
                    "Human-readable label for the future run entry.",
                    rx.input(
                        value=LoadTestState.test_name,
                        placeholder="Checkout smoke",
                        on_change=LoadTestState.set_test_name,
                    ),
                ),
                columns="1",
                spacing="4",
                width="100%",
            ),
            rx.grid(
                top_field(
                    "Project *",
                    "Select the project for this test (required).",
                    rx.select(
                        LoadTestState.projects_list,
                        value=LoadTestState.selected_project_iid,
                        on_change=lambda iid: LoadTestState.on_select_project(iid),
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
                            on_change=lambda iid: LoadTestState.on_select_service(iid),
                            placeholder="Choose service",
                        ),
                    ),
                    rx.box(),
                ),
                columns="2",
                spacing="4",
                width="100%",
            ),
            rx.grid(
                top_field(
                    "Load Profile",
                    "Generic presets for common load shapes. Changing the shape "
                    "fields below switches this to custom.",
                    rx.select(
                        LoadTestState.load_profile_options,
                        value=LoadTestState.load_profile,
                        on_change=LoadTestState.set_load_profile,
                    ),
                ),
                top_field(
                    "Workers",
                    "Concurrent users or workers for the run.",
                    rx.input(
                        value=LoadTestState.workers,
                        type="number",
                        min="0",
                        on_change=LoadTestState.set_workers,
                    ),
                ),
                top_field(
                    "Ramp-Up Seconds",
                    "Time budget to reach the configured concurrency.",
                    rx.input(
                        value=LoadTestState.ramp_up_seconds,
                        type="number",
                        min="0",
                        on_change=LoadTestState.set_ramp_up_seconds,
                    ),
                ),
                top_field(
                    "Duration Seconds",
                    "Requested run time for this test.",
                    rx.input(
                        value=LoadTestState.duration_seconds,
                        type="number",
                        min="0",
                        on_change=LoadTestState.set_duration_seconds,
                    ),
                ),
                columns="5",
                spacing="4",
                width="100%",
            ),
            spacing="5",
            width="100%",
        ),
        width="100%",
    )


def routes_card() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("Routes", size="5"),
                    rx.text(
                        "Each route captures request shape and a small SLA: "
                        "expected status plus a p95 response-time target.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.badge(
                    LoadTestState.route_count_label,
                    size="2",
                    color_scheme="gray",
                ),
                rx.button(
                    "Add Route",
                    size="2",
                    on_click=LoadTestState.add_http_route,
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            rx.vstack(
                rx.foreach(LoadTestState.http_routes, route_row),
                spacing="4",
                width="100%",
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def contract_and_payload_cards() -> rx.Component:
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
                        LoadTestState.route_count_label,
                        size="2",
                        color_scheme="green",
                    ),
                    spacing="2",
                    wrap="wrap",
                ),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        rx.card(
            rx.vstack(
                rx.heading("Planned Payload", size="5"),
                rx.text(
                    "This is the payload the frontend will send to the future "
                    "create-run endpoint.",
                    size="3",
                    color=rx.color("gray", 11),
                ),
                rx.box(
                    rx.text(
                        LoadTestState.http_payload_preview,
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


def run_type_card() -> rx.Component:
    """Card for selecting run type (single or scheduled)."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("Run Type", size="5"),
                    rx.text(
                        "Choose between a single run now or a scheduled recurring run.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                width="100%",
                align="center",
            ),
            rx.divider(),
            rx.grid(
                top_field(
                    "Execution Type",
                    "Single: Run once immediately. Scheduled: Run on a cron schedule.",
                    rx.select(
                        ["single", "scheduled"],
                        value=LoadTestState.run_type,
                        on_change=LoadTestState.set_run_type,
                    ),
                ),
                rx.cond(
                    LoadTestState.run_type == "scheduled",
                    top_field(
                        "Cron Expression",
                        "Standard cron syntax (5 fields: minute hour day month weekday). See https://docs.gitlab.com/topics/cron/",
                        rx.input(
                            value=LoadTestState.cron_expression,
                            placeholder="0 0 * * * (daily at midnight)",
                            on_change=LoadTestState.set_cron_expression,
                            border_color=rx.cond(
                                LoadTestState.cron_valid,
                                rx.color("gray", 7),
                                rx.color("red", 7),
                            ),
                        ),
                    ),
                ),
                columns="2",
                spacing="4",
                width="100%",
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def submission_card() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.button(
                    "Reset",
                    variant="soft",
                    on_click=LoadTestState.reset_http_form,
                ),
                rx.button(
                    "Create Run Draft",
                    on_click=LoadTestState.submit_http_test,
                    disabled=~LoadTestState.can_submit_http,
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


def http_tab() -> rx.Component:
    return rx.vstack(
        http_config_card(),
        routes_card(),
        contract_and_payload_cards(),
        run_type_card(),
        submission_card(),
        spacing="4",
        width="100%",
        align="start",
    )
