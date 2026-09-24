from typing import Any

import reflex as rx

from ...states import LoadTestState
from .common import body_payload_editor, global_hook_editor, import_dialog, key_value_editor, top_field
from .scenarios_tab_bar import scenarios_tab_bar

# Scenario roles
SCENARIO_ROLE_PRE = "pre"
SCENARIO_ROLE_POST = "post"
SCENARIO_ROLE_MAIN = "main"

# Extractor sources
EXTRACTOR_SOURCE_BODY = "body"
EXTRACTOR_SOURCE_HEADER = "header"
EXTRACTOR_SOURCE_STATUS = "status"
EXTRACTOR_SOURCE_OPTIONS = [EXTRACTOR_SOURCE_BODY, EXTRACTOR_SOURCE_HEADER, EXTRACTOR_SOURCE_STATUS]

# Injection targets
INJECTION_INTO_PATH = "path"
INJECTION_INTO_QUERY = "query"
INJECTION_INTO_HEADER = "header"
INJECTION_INTO_BODY = "body"
INJECTION_INTO_OPTIONS = [INJECTION_INTO_PATH, INJECTION_INTO_QUERY, INJECTION_INTO_HEADER, INJECTION_INTO_BODY]

# Validator types
VALIDATOR_TYPE_OPTIONS = ["exact", "regex", "jsonpath"]


def route_change(index: int, field: str):
    return lambda value: LoadTestState.update_active_http_route(index, field, value)  # type: ignore[reportCallIssue]


def extract_inject_editor(route_index: int, route: Any, hook_context: dict | None = None) -> rx.Component:
    """Extractor and Injection editor for a route — enables cross-scenario variable passing.
    When hook_context is provided, dispatches to hook state methods."""
    is_hook = hook_context is not None
    is_pre = hook_context["is_pre"] if is_hook else False

    def extractor_row(ext: Any, idx: int) -> rx.Component:
        return rx.hstack(
            rx.select(
                EXTRACTOR_SOURCE_OPTIONS,
                value=ext.source,
                on_change=lambda v: (
                    LoadTestState.update_hook_extractor(is_pre, route_index, idx, "source", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_extractor(route_index, idx, "source", v)
                ),  # type: ignore[reportCallIssue]
                width="110px",
            ),
            rx.input(
                value=ext.rule,
                placeholder="$.id  or  token=([^&]+)",
                on_change=lambda v: (
                    LoadTestState.update_hook_extractor(is_pre, route_index, idx, "rule", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_extractor(route_index, idx, "rule", v)
                ),  # type: ignore[reportCallIssue]
                flex="2",
            ),
            rx.input(
                value=ext.var_name,
                placeholder="var name  e.g. pet_id",
                on_change=lambda v: (
                    LoadTestState.update_hook_extractor(is_pre, route_index, idx, "var_name", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_extractor(route_index, idx, "var_name", v)
                ),  # type: ignore[reportCallIssue]
                flex="1",
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=LoadTestState.remove_hook_extractor(is_pre, route_index, idx)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.remove_active_extractor(route_index, idx),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
            spacing="2",
        )

    def injection_row(inj: Any, idx: int) -> rx.Component:
        return rx.hstack(
            rx.select(
                INJECTION_INTO_OPTIONS,
                value=inj.into,
                on_change=lambda v: (
                    LoadTestState.update_hook_injection(is_pre, route_index, idx, "into", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_injection(route_index, idx, "into", v)
                ),  # type: ignore[reportCallIssue]
                width="90px",
            ),
            rx.input(
                value=inj.key,
                placeholder="key / placeholder",
                on_change=lambda v: (
                    LoadTestState.update_hook_injection(is_pre, route_index, idx, "key", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_injection(route_index, idx, "key", v)
                ),  # type: ignore[reportCallIssue]
                flex="1",
            ),
            rx.input(
                value=inj.var_name,
                placeholder="var name  e.g. pet_id",
                on_change=lambda v: (
                    LoadTestState.update_hook_injection(is_pre, route_index, idx, "var_name", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_injection(route_index, idx, "var_name", v)
                ),  # type: ignore[reportCallIssue]
                flex="1",
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=LoadTestState.remove_hook_injection(is_pre, route_index, idx)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.remove_active_injection(route_index, idx),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
            spacing="2",
        )

    def validator_row(v: Any, idx: int) -> rx.Component:
        return rx.hstack(
            rx.select(
                VALIDATOR_TYPE_OPTIONS,
                value=v.type,
                on_change=lambda val: (
                    LoadTestState.update_hook_validator(is_pre, route_index, idx, "type", val)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_http_validator(route_index, idx, "type", val)
                ),  # type: ignore[reportCallIssue]
                width="110px",
            ),
            rx.input(
                value=v.rule,
                placeholder="exact string, /regex/, or $.field",
                on_change=lambda val: (
                    LoadTestState.update_hook_validator(is_pre, route_index, idx, "rule", val)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_http_validator(route_index, idx, "rule", val)
                ),  # type: ignore[reportCallIssue]
                flex="1",
            ),
            rx.icon_button(
                rx.icon("trash-2", size=14),
                size="2",
                variant="ghost",
                color_scheme="red",
                on_click=LoadTestState.remove_hook_validator(is_pre, route_index, idx)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.remove_active_http_validator(route_index, idx),  # type: ignore[reportCallIssue]
            ),
            spacing="2",
            width="100%",
            align="center",
        )

    def dataset_injection_row(dinj: Any, didx: int) -> rx.Component:
        return rx.hstack(
            rx.select(
                INJECTION_INTO_OPTIONS,
                value=dinj.into,
                on_change=lambda v: (
                    LoadTestState.update_hook_dataset_injection(is_pre, route_index, didx, "into", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_dataset_injection(route_index, didx, "into", v)
                ),  # type: ignore[reportCallIssue]
                width="90px",
            ),
            rx.input(
                value=dinj.key,
                placeholder="key / placeholder",
                on_change=lambda v: (
                    LoadTestState.update_hook_dataset_injection(is_pre, route_index, didx, "key", v)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_dataset_injection(route_index, didx, "key", v)
                ),  # type: ignore[reportCallIssue]
                flex="1",
            ),
            rx.box(
                rx.select(
                    LoadTestState.selected_dataset_columns,
                    placeholder="column…",
                    value=dinj.var_name,
                    on_change=lambda v: (
                        LoadTestState.update_hook_dataset_injection(is_pre, route_index, didx, "var_name", v)  # type: ignore[reportCallIssue]
                        if is_hook
                        else LoadTestState.update_active_dataset_injection(route_index, didx, "var_name", v)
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
                on_click=LoadTestState.remove_hook_dataset_injection(is_pre, route_index, didx)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.remove_active_dataset_injection(route_index, didx),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
            spacing="2",
        )

    def _extractor_help() -> rx.Component:
        return rx.hover_card.root(
            rx.hover_card.trigger(
                rx.badge(
                    "?",
                    variant="soft",
                    color_scheme="gray",
                    radius="full",
                    cursor="default",
                    font_weight="600",
                ),
            ),
            rx.hover_card.content(
                rx.vstack(
                    rx.text("Extract from Response", size="2", weight="bold"),
                    rx.divider(),
                    rx.text(
                        "Capture a value from this response and store it as a variable for later routes.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    rx.vstack(
                        rx.text("Source", size="2", weight="bold"),
                        rx.text("body — JSONPath or regex on the JSON response body", size="2"),
                        rx.text("header — regex on a specific response header value", size="2"),
                        rx.text("status — stores the HTTP status code as a string", size="2"),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Rule examples", size="2", weight="bold"),
                        rx.code("$.id", size="2"),
                        rx.text("JSONPath: extracts top-level field id", size="2", color=rx.color("gray", 11)),
                        rx.code("$.data.token", size="2"),
                        rx.text("JSONPath: nested field", size="2", color=rx.color("gray", 11)),
                        rx.code("token=([^&]+)", size="2"),
                        rx.text("Regex: capture group 1 from header or body", size="2", color=rx.color("gray", 11)),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Variable name", size="2", weight="bold"),
                        rx.text("Use letters, digits, underscores — no spaces.", size="2"),
                        rx.code("pet_id", size="2"),
                        rx.text("Good — descriptive and unique per run", size="2", color=rx.color("gray", 11)),
                        rx.code("id", size="2"),
                        rx.text("Risky — easy to collide across routes", size="2", color=rx.color("gray", 11)),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Avoid", size="2", weight="bold", color=rx.color("red", 10)),
                        rx.text(
                            "Two extractors with the same var name on the same route — last one wins and the first is lost.",
                            size="2",
                        ),
                        rx.text("Spaces in var names — they will silently fail injection.", size="2"),
                        spacing="1",
                    ),
                    spacing="3",
                    max_width="360px",
                ),
            ),
        )

    def _injection_help() -> rx.Component:
        return rx.hover_card.root(
            rx.hover_card.trigger(
                rx.badge(
                    "?",
                    variant="soft",
                    color_scheme="gray",
                    radius="full",
                    cursor="default",
                    font_weight="600",
                ),
            ),
            rx.hover_card.content(
                rx.vstack(
                    rx.text("Inject Variables", size="2", weight="bold"),
                    rx.divider(),
                    rx.text(
                        "Insert a variable (extracted by an earlier route or pre-scenario) into this request.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    rx.vstack(
                        rx.text("Into — where to place the value", size="2", weight="bold"),
                        rx.text("path — replaces a {placeholder} in the route URL", size="2"),
                        rx.text("query — appends ?key=value to the URL", size="2"),
                        rx.text("header — sets a request header", size="2"),
                        rx.text("body — sets a JSON field in the request body", size="2"),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Key field", size="2", weight="bold"),
                        rx.text("path injection:", size="2", weight="medium"),
                        rx.code("id", size="2"),
                        rx.text(
                            "matches {id} in the route path — write without braces",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        rx.text("query / header / body injection:", size="2", weight="medium"),
                        rx.code("Authorization", size="2"),
                        rx.text("the exact key or field name to set", size="2", color=rx.color("gray", 11)),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Variable name", size="2", weight="bold"),
                        rx.text("Must match exactly what an earlier extractor stored.", size="2"),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Avoid", size="2", weight="bold", color=rx.color("red", 10)),
                        rx.text(
                            "Injecting before the extractor runs — routes execute pre → main → post in order.", size="2"
                        ),
                        rx.text(
                            "Writing {id} in the Key field for path injections — the braces are added automatically.",
                            size="2",
                        ),
                        spacing="1",
                    ),
                    spacing="3",
                    max_width="360px",
                ),
            ),
        )

    return rx.vstack(
        rx.divider(),
        # ── Extractors ────────────────────────────────────────────────────────
        rx.hstack(
            rx.vstack(
                rx.hstack(
                    rx.icon("arrow-down-from-line", size=14, color=rx.color("orange", 10)),
                    rx.text("Extract from Response", size="3", weight="bold"),
                    _extractor_help(),
                    align="center",
                    spacing="1",
                ),
                rx.text(
                    "Pull values out of the response and store them as named variables "
                    "available to later routes and scenarios.",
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
                on_click=LoadTestState.add_hook_extractor(is_pre, route_index)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.add_active_extractor(route_index),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
        ),
        rx.cond(
            route.extractors.length() > 0,
            rx.vstack(
                rx.hstack(
                    rx.text("Source", size="2", color=rx.color("gray", 10), width="110px"),
                    rx.text("Rule  (JSONPath or regex)", size="2", color=rx.color("gray", 10), flex="2"),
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
                rx.text(
                    "No extractors. Add one to capture values from this response.", size="2", color=rx.color("gray", 10)
                ),
                padding="0.5rem",
            ),
        ),
        # ── Injections ────────────────────────────────────────────────────────
        rx.hstack(
            rx.vstack(
                rx.hstack(
                    rx.icon("arrow-up-to-line", size=14, color=rx.color("blue", 10)),
                    rx.text("Inject Variables", size="3", weight="bold"),
                    _injection_help(),
                    align="center",
                    spacing="1",
                ),
                rx.text(
                    "Insert variables extracted by earlier routes (pre-requests) "
                    "into this request's path, headers, or body.",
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
                on_click=LoadTestState.add_hook_injection(is_pre, route_index)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.add_active_injection(route_index),  # type: ignore[reportCallIssue]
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
                rx.text(
                    "No injections. Add one to use a captured variable in this request.",
                    size="2",
                    color=rx.color("gray", 10),
                ),
                padding="0.5rem",
            ),
        ),
        # ── Dataset Inject ────────────────────────────────────────────────────
        rx.cond(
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
                            "Map a dataset column into this request. Each VU will read its assigned row value.",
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
                        on_click=LoadTestState.add_hook_dataset_injection(is_pre, route_index)  # type: ignore[reportCallIssue]
                        if is_hook
                        else LoadTestState.add_active_dataset_injection(route_index),  # type: ignore[reportCallIssue]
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
                            "No dataset injections added. Add one to map a column value into this request.",
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        padding="0.5rem",
                    ),
                ),
                spacing="3",
                width="100%",
            ),
        ),
        # ── Validate Response ──────────────────────────────────────────────────
        rx.hstack(
            rx.vstack(
                rx.hstack(
                    rx.icon("shield-check", size=14, color=rx.color("green", 10)),
                    rx.text("Validate Response", size="3", weight="bold"),
                    align="center",
                    spacing="1",
                ),
                rx.text(
                    "Assert that the response body matches a rule. Requests failing "
                    "validation are counted as failures regardless of status code.",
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
                on_click=LoadTestState.add_hook_validator(is_pre, route_index)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.add_active_http_validator(route_index),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
        ),
        rx.cond(
            route.validators.length() > 0,
            rx.vstack(
                rx.hstack(
                    rx.text("Type", size="2", color=rx.color("gray", 10), width="110px"),
                    rx.text("Rule", size="2", color=rx.color("gray", 10), flex="1"),
                    rx.box(width="32px"),
                    width="100%",
                    spacing="2",
                ),
                rx.foreach(route.validators, validator_row),
                spacing="2",
                width="100%",
            ),
            rx.box(
                rx.text(
                    "No validators. Add one to assert response body content.",
                    size="2",
                    color=rx.color("gray", 10),
                ),
                padding="0.5rem",
            ),
        ),
        spacing="3",
        width="100%",
        padding_top="0.5rem",
    )


def route_row(route: Any, index: int) -> rx.Component:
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
                    on_click=LoadTestState.remove_active_http_route(index),  # type: ignore[reportCallIssue]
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
                    "P99 Max RT (ms)",
                    "Test passes this route if p99 stays below the value.",
                    rx.input(
                        value=route.p99_latency_ms,
                        type="number",
                        min="1",
                        on_change=route_change(index, "p99_latency_ms"),
                    ),
                ),
                top_field(
                    "Request Timeout (ms)",
                    "Max time to wait for response. 0 = 10s default.",
                    rx.input(
                        value=route.timeout_ms,
                        type="number",
                        min="0",
                        on_change=route_change(index, "timeout_ms"),
                    ),
                ),
                columns="3",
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
            body_payload_editor(index, route.body_payload, route.body_params),
            extract_inject_editor(index, route),
            import_dialog(index),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def scenario_config_card() -> rx.Component:
    """Per-scenario: URL + Test Name."""
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("HTTP Load Test", size="6"),
                    rx.text(
                        "Configure the target URL and request routes for this scenario.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.cond(
                    LoadTestState.active_is_main,
                    rx.badge("Main", size="2", color_scheme="green"),
                    rx.badge("Scenario", size="2", color_scheme="gray"),
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            top_field(
                "Main URL",
                "Base host for this scenario.",
                rx.input(
                    value=LoadTestState.active_scenario_target_url,
                    placeholder="https://api.example.com",
                    size="3",
                    on_change=LoadTestState.set_active_scenario_url,  # type: ignore[reportArgumentType]
                    width="100%",
                ),
            ),
            rx.grid(
                rx.vstack(
                    rx.text("Test Name", size="3", weight="bold"),
                    rx.input(
                        value=LoadTestState.active_scenario_test_name,
                        placeholder="Checkout smoke",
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


def global_load_config_card() -> rx.Component:
    """Global load settings — shared across all scenarios."""
    return rx.card(
        rx.vstack(
            rx.heading("Load Configuration", size="5"),
            rx.divider(),
            rx.grid(
                top_field(
                    "Load Profile",
                    "Generic presets for common load shapes.",
                    rx.select(
                        LoadTestState.load_profile_options,
                        value=LoadTestState.load_profile,
                        on_change=LoadTestState.set_load_profile,  # type: ignore[reportArgumentType]
                    ),
                ),
                top_field(
                    "Load Mode",
                    "Workers (concurrent) or RPS (rate-based).",
                    rx.select(
                        ["workers", "rps"],
                        value=LoadTestState.load_mode,
                        on_change=LoadTestState.set_load_mode,  # type: ignore[reportArgumentType]
                    ),
                ),
                top_field(
                    rx.match(
                        LoadTestState.load_mode,
                        ("rps", "Target RPS"),
                        "Workers",
                    ),
                    rx.match(
                        LoadTestState.load_mode,
                        ("rps", "Target requests per second."),
                        "Concurrent workers for the run.",
                    ),
                    rx.input(
                        value=LoadTestState.load_value,
                        type="number",
                        min="0",
                        on_change=LoadTestState.set_load_value,  # type: ignore[reportArgumentType]
                    ),
                ),
                rx.cond(
                    LoadTestState.load_mode == "rps",
                    top_field(
                        "Max Concurrency",
                        "In-flight request ceiling. Target RPS is only reachable "
                        "while latency stays under this/RPS seconds. Blank = one "
                        "worker per unit of target RPS (a 1s latency budget). "
                        "Adaptive: backs off under generator memory/CPU pressure and "
                        "probes back up when it clears.",
                        rx.input(
                            value=LoadTestState.max_concurrency,
                            type="number",
                            min="0",
                            placeholder="auto",
                            on_change=LoadTestState.set_max_concurrency,  # type: ignore[reportArgumentType]
                        ),
                    ),
                ),
                top_field(
                    "Ramp-Up Seconds",
                    "Time budget to reach the configured load.",
                    rx.input(
                        value=LoadTestState.ramp_up_seconds,
                        type="number",
                        min="0",
                        on_change=LoadTestState.set_ramp_up_seconds,  # type: ignore[reportArgumentType]
                    ),
                ),
                top_field(
                    "Duration Seconds",
                    "Requested run time for this test.",
                    rx.input(
                        value=LoadTestState.duration_seconds,
                        type="number",
                        min="0",
                        on_change=LoadTestState.set_duration_seconds,  # type: ignore[reportArgumentType]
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
                        "expected status plus a p99 response-time target.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.badge(
                    LoadTestState.active_scenario_route_count_label,
                    size="2",
                    color_scheme="gray",
                ),
                rx.button(
                    "Add Route",
                    size="2",
                    on_click=LoadTestState.add_active_http_route,  # type: ignore[reportArgumentType]
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            rx.vstack(
                rx.foreach(LoadTestState.active_scenario_http_routes, route_row),
                spacing="4",
                width="100%",
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def paste_payload_dialog() -> rx.Component:
    return rx.dialog.root(
        rx.dialog.trigger(
            rx.tooltip(
                rx.icon_button(
                    rx.icon("clipboard-paste", size=28),
                    size="2",
                    variant="ghost",
                    color_scheme="gray",
                    on_click=LoadTestState.open_paste_dialog,
                ),
                content="Import payload from clipboard",
            ),
        ),
        rx.dialog.content(
            rx.vstack(
                rx.dialog.title("Import Payload"),
                rx.dialog.description(
                    "Paste a Planned Payload JSON (copied from any run's detail page) to pre-fill this form.",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                rx.text_area(
                    value=LoadTestState.paste_payload_text,
                    on_change=LoadTestState.set_paste_payload_text,
                    placeholder='{"name": "My Test", "target_url": "https://...", ...}',
                    font_family="monospace",
                    font_size="12px",
                    min_height="260px",
                    width="100%",
                    resize="both",
                ),
                rx.cond(
                    LoadTestState.paste_payload_error != "",
                    rx.text(
                        LoadTestState.paste_payload_error,
                        size="2",
                        color=rx.color("red", 9),
                    ),
                ),
                rx.hstack(
                    rx.dialog.close(
                        rx.button(
                            "Cancel", variant="soft", color_scheme="gray", on_click=LoadTestState.close_paste_dialog
                        ),
                    ),
                    rx.button("Import", on_click=LoadTestState.import_from_paste),
                    spacing="3",
                    justify="end",
                    width="100%",
                ),
                spacing="4",
                width="100%",
            ),
            max_width="560px",
        ),
        open=LoadTestState.paste_dialog_open,
        on_open_change=LoadTestState.set_paste_dialog_open,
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
                rx.hstack(
                    rx.heading("Planned Payload", size="5"),
                    rx.spacer(),
                    paste_payload_dialog(),
                    width="100%",
                    align="center",
                ),
                rx.text(
                    "Full payload that will be sent to the create-run endpoint, including all scenarios.",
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


def warmup_settings_card() -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("Warmup Settings", size="5"),
                    rx.text(
                        "Execute requests at a low rate to establish connections before tracking metrics.",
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
                    "Enable Warmup",
                    "Establish connection pool before measuring test metrics.",
                    rx.checkbox(
                        checked=LoadTestState.enable_warmup,
                        on_change=LoadTestState.set_enable_warmup,  # type: ignore[reportArgumentType]
                    ),
                ),
                rx.cond(
                    LoadTestState.enable_warmup,
                    top_field(
                        "Warmup Duration (seconds)",
                        "How long to warm up before starting measurements.",
                        rx.input(
                            value=LoadTestState.warmup_duration_seconds,
                            placeholder="5",
                            type="number",
                            size="3",
                            on_change=LoadTestState.set_warmup_duration_seconds,  # type: ignore[reportArgumentType]
                        ),
                    ),
                    rx.box(),
                ),
                columns="2",
                spacing="2",
                width="100%",
            ),
            rx.cond(
                LoadTestState.enable_warmup,
                rx.grid(
                    rx.cond(
                        LoadTestState.warmup_mode == "rps",
                        top_field(
                            "Warmup RPS (optional)",
                            "Requests per second during warmup. Leave blank for auto.",
                            rx.input(
                                value=LoadTestState.warmup_rps,
                                placeholder="auto",
                                type="number",
                                size="3",
                                on_change=LoadTestState.set_warmup_rps,  # type: ignore[reportArgumentType]
                            ),
                        ),
                        top_field(
                            "Warmup Workers (optional)",
                            "Number of concurrent workers during warmup. Leave blank for auto.",
                            rx.input(
                                value=LoadTestState.warmup_workers,
                                placeholder="auto",
                                type="number",
                                min="1",
                                max="100000",
                                size="3",
                                on_change=LoadTestState.set_warmup_workers,  # type: ignore[reportArgumentType]
                            ),
                        ),
                    ),
                    columns="1",
                    spacing="2",
                    width="100%",
                ),
                rx.box(),
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def run_type_card() -> rx.Component:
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
                        on_change=LoadTestState.set_run_type,  # type: ignore[reportArgumentType]
                    ),
                ),
                rx.cond(
                    LoadTestState.run_type == "scheduled",
                    top_field(
                        "Cron Expression",
                        "Standard cron syntax (5 fields). See https://docs.gitlab.com/topics/cron/",
                        rx.input(
                            value=LoadTestState.cron_expression,
                            placeholder="0 0 * * * (daily at midnight)",
                            on_change=LoadTestState.set_cron_expression,  # type: ignore[reportArgumentType]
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


def submission_card(can_submit: rx.Var[bool] = LoadTestState.can_submit) -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.button(
                    "Reset",
                    variant="soft",
                    on_click=LoadTestState.reset_http_form,  # type: ignore[reportArgumentType]
                ),
                rx.cond(
                    LoadTestState.is_editing_scheduled_run,
                    rx.button(
                        "Save Changes",
                        on_click=LoadTestState.submit_scheduled_run_edit,  # type: ignore[reportArgumentType]
                        disabled=~can_submit,
                    ),
                    rx.button(
                        "Create Run Draft",
                        on_click=LoadTestState.submit_http_test,  # type: ignore[reportArgumentType]
                        disabled=~can_submit,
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


def dataset_source_card() -> rx.Component:
    """Card for attaching a pre-collected dataset as VU variable source."""

    def column_badge(col: str) -> rx.Component:
        return rx.badge(
            rx.code("{{" + col + "}}", font_size="11px"),
            color_scheme="purple",
            variant="soft",
            size="1",
        )

    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.icon("database", size=16, color=rx.color("purple", 10)),
                rx.vstack(
                    rx.text("Dataset Source", size="3", weight="bold"),
                    rx.text(
                        "Attach a completed dataset so each VU starts with a unique data row. "
                        "Use column names as variables in any route — e.g. {{user_id}}.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="0",
                    align="start",
                ),
                spacing="3",
                align="start",
                width="100%",
            ),
            rx.hstack(
                rx.select.root(
                    rx.select.trigger(placeholder="— no dataset —", width="280px"),
                    rx.select.content(
                        rx.foreach(
                            LoadTestState.datasets_list,
                            lambda d: rx.select.item(d["name"], value=d["id"]),
                        ),
                    ),
                    value=LoadTestState.selected_dataset_id,
                    on_change=LoadTestState.on_select_dataset,  # type: ignore[reportCallIssue]
                ),
                rx.cond(
                    LoadTestState.selected_dataset_id != "",
                    rx.icon_button(
                        rx.icon("x", size=14),
                        size="2",
                        variant="ghost",
                        color_scheme="gray",
                        on_click=LoadTestState.on_select_dataset(""),  # type: ignore[reportCallIssue]
                    ),
                ),
                spacing="2",
                align="center",
            ),
            rx.cond(
                (LoadTestState.selected_dataset_id != "") & (LoadTestState.selected_dataset_columns.length() > 0),
                rx.vstack(
                    rx.text(
                        "Available columns — use these names in your routes:", size="2", color=rx.color("gray", 10)
                    ),
                    rx.hstack(
                        rx.foreach(LoadTestState.selected_dataset_columns, column_badge),
                        wrap="wrap",
                        spacing="1",
                    ),
                    spacing="1",
                    align="start",
                ),
            ),
            spacing="3",
            width="100%",
        ),
        width="100%",
    )


def http_tab() -> rx.Component:
    return rx.vstack(
        # ── Scenario tab bar ──────────────────────────────────────────────────
        scenarios_tab_bar(),
        # ── Global hooks (rendered when toggled on) ───────────────────────────
        global_hook_editor(is_pre=True),
        global_hook_editor(is_pre=False),
        # ── Per-scenario config (URL + Routes) ────────────────────────────────
        scenario_config_card(),
        dataset_source_card(),
        routes_card(),
        # ── Global settings ───────────────────────────────────────────────────
        global_load_config_card(),
        contract_and_payload_cards(),
        warmup_settings_card(),
        run_type_card(),
        submission_card(),
        spacing="4",
        width="100%",
        align="start",
    )
