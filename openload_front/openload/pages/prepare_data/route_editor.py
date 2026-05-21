"""Route editor components for prepare-data feature (copied and simplified from create_test)."""

from typing import Any

import reflex as rx

from ...shared.models.prepare_data import BODY_CONTENT_TYPE_OPTIONS
from ...states import PrepareDataState


def top_field(
    label: Any,
    helper: Any,
    field: rx.Component,
) -> rx.Component:
    return rx.vstack(
        rx.text(label, size="3", weight="bold"),
        field,
        rx.text(helper, size="2", color=rx.color("gray", 11)),
        spacing="2",
        align="start",
        width="100%",
    )


def route_item_change(
    route_index: int,
    collection: str,
    item_index: int,
    field: str,
):
    return lambda value: PrepareDataState.update_route_item(  # type: ignore[reportCallIssue]
        route_index,
        collection,
        item_index,
        field,
        value,
    )


def key_value_editor(
    route_index: int,
    collection: str,
    title: str,
    helper: str,
    items: Any,
) -> rx.Component:
    def item_row(item: Any, item_index: int) -> rx.Component:
        return rx.vstack(
            rx.hstack(
                rx.input(
                    value=item["key"],
                    placeholder="key",
                    on_change=route_item_change(route_index, collection, item_index, "key"),
                    flex="1",
                ),
                rx.input(
                    value=item["value"],
                    placeholder="value",
                    on_change=route_item_change(route_index, collection, item_index, "value"),
                    flex="2",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=PrepareDataState.remove_route_item(  # type: ignore[reportCallIssue]
                        route_index, collection, item_index
                    ),
                ),
                width="100%",
                align="center",
                spacing="2",
            ),
            width="100%",
            spacing="2",
        )

    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.text(title, size="3", weight="bold"),
                rx.text(helper, size="2", color=rx.color("gray", 11)),
                spacing="1",
                align="start",
            ),
            rx.spacer(),
            rx.button(
                "Import",
                size="2",
                variant="soft",
                color_scheme="blue",
                on_click=PrepareDataState.open_import_dialog(route_index, collection),  # type: ignore[reportCallIssue]
            ),
            rx.button(
                "Add",
                size="2",
                variant="soft",
                on_click=PrepareDataState.add_route_item(route_index, collection),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
            spacing="2",
        ),
        rx.cond(
            items.length() > 0,
            rx.vstack(
                rx.foreach(items, lambda item, item_index: item_row(item, item_index)),
                spacing="2",
                width="100%",
            ),
            rx.box(
                rx.text("No items yet.", size="2", color=rx.color("gray", 10)),
                width="100%",
                padding="0.75rem",
                border=f"1px dashed {rx.color('gray', 6)}",
                border_radius="0.75rem",
            ),
        ),
        spacing="3",
        align="start",
        width="100%",
    )


def body_payload_editor(route_index: int, body_payload: Any, body_params: Any) -> rx.Component:
    def body_param_chip(param: Any, idx: int) -> rx.Component:
        return rx.hstack(
            rx.badge(
                "$" + param.name + " = [" + param.values_str + "]",
                color_scheme="violet",
                size="1",
            ),
            rx.icon_button(
                rx.icon("x", size=10),
                size="1",
                variant="ghost",
                color_scheme="red",
                on_click=PrepareDataState.remove_body_param(route_index, idx),  # type: ignore[reportCallIssue]
            ),
            spacing="1",
            align="center",
        )

    return rx.vstack(
        rx.cond(
            (body_payload["content_type"] == "json")
            | (body_payload["content_type"] == "text")
            | (body_payload["content_type"] == "raw"),
            top_field(
                rx.match(
                    body_payload["content_type"],
                    ("json", "JSON Body"),
                    ("text", "Text Body"),
                    "Raw Body",
                ),
                "Paste your content here. Use $varname as placeholder — numbers/booleans are auto-detected, strings are auto-quoted.",
                rx.text_area(
                    value=body_payload["text_body"],
                    min_height="300px",
                    width="100%",
                    resize="both",
                    on_change=lambda val: PrepareDataState.set_route_body_text(route_index, val),  # type: ignore[reportCallIssue]
                    placeholder='{"id": $id, "name": "test"}',
                ),
            ),
        ),
        rx.cond(
            body_params.length() > 0,
            rx.vstack(
                rx.hstack(
                    rx.text("Body Params", size="2", weight="bold", color=rx.color("violet", 11)),
                    rx.spacer(),
                    rx.button(
                        rx.icon("plus", size=13),
                        "Add / Edit",
                        size="1",
                        variant="soft",
                        color_scheme="violet",
                        on_click=PrepareDataState.open_import_dialog(route_index, "body_params"),  # type: ignore[reportCallIssue]
                    ),
                    width="100%",
                    align="center",
                ),
                rx.hstack(
                    rx.foreach(body_params, body_param_chip),
                    wrap="wrap",
                    spacing="2",
                ),
                spacing="2",
                width="100%",
            ),
            rx.hstack(
                rx.text("No body params.", size="2", color=rx.color("gray", 10)),
                rx.button(
                    rx.icon("plus", size=13),
                    "Add Body Params",
                    size="1",
                    variant="soft",
                    color_scheme="violet",
                    on_click=PrepareDataState.open_import_dialog(route_index, "body_params"),  # type: ignore[reportCallIssue]
                ),
                spacing="3",
                align="center",
            ),
        ),
        spacing="3",
        width="100%",
    )


def import_dialog(route_index: int) -> rx.Component:
    return rx.dialog(
        rx.vstack(
            rx.heading("Import from Text", size="4"),
            rx.grid(
                rx.vstack(
                    rx.text("Target Field", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.hstack(
                        rx.button(
                            "Path Params",
                            size="2",
                            variant=rx.cond(PrepareDataState.import_collection == "path_params", "solid", "soft"),
                            on_click=PrepareDataState.set_import_collection("path_params"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Query Params",
                            size="2",
                            variant=rx.cond(PrepareDataState.import_collection == "query_params", "solid", "soft"),
                            on_click=PrepareDataState.set_import_collection("query_params"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Headers",
                            size="2",
                            variant=rx.cond(PrepareDataState.import_collection == "headers", "solid", "soft"),
                            on_click=PrepareDataState.set_import_collection("headers"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Body Params",
                            size="2",
                            variant=rx.cond(PrepareDataState.import_collection == "body_params", "solid", "soft"),
                            color_scheme=rx.cond(PrepareDataState.import_collection == "body_params", "violet", "gray"),
                            on_click=PrepareDataState.set_import_collection("body_params"),  # type: ignore[reportCallIssue]
                        ),
                        spacing="2",
                        wrap="wrap",
                    ),
                    spacing="2",
                    width="100%",
                ),
                rx.vstack(
                    rx.text("Mode", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.select(
                        ["single", "multi"],
                        value=PrepareDataState.import_mode,
                        on_change=PrepareDataState.set_import_mode,  # type: ignore[reportArgumentType]
                    ),
                    spacing="2",
                    width="100%",
                ),
                columns="2",
                spacing="4",
                width="100%",
            ),
            rx.divider(),
            rx.cond(
                PrepareDataState.import_mode == "single",
                rx.grid(
                    rx.vstack(
                        rx.text("Key Name", size="3", weight="bold"),
                        rx.input(
                            value=PrepareDataState.import_key,
                            placeholder=rx.cond(
                                PrepareDataState.import_collection == "body_params",
                                "param_name",
                                "{id}",
                            ),
                            on_change=PrepareDataState.set_import_key,  # type: ignore[reportArgumentType]
                        ),
                        spacing="2",
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("Strategy", size="3", weight="bold"),
                        rx.select(
                            ["single", "round-robin", "random"],
                            value=PrepareDataState.import_strategy,
                            on_change=PrepareDataState.set_import_strategy,  # type: ignore[reportArgumentType]
                        ),
                        spacing="2",
                        width="100%",
                    ),
                    columns="2",
                    spacing="4",
                    width="100%",
                ),
                rx.box(),
            ),
            rx.vstack(
                rx.text("Values", size="3", weight="bold"),
                rx.text(
                    rx.cond(
                        PrepareDataState.import_collection == "body_params",
                        rx.cond(
                            PrepareDataState.import_mode == "multi",
                            "One param per line: varname=val1,val2,val3  (numbers/booleans auto-detected, strings auto-quoted)",
                            "One value per line — cycled round-robin per iteration. Use $varname in the body template.",
                        ),
                        rx.cond(
                            PrepareDataState.import_mode == "multi",
                            "One param per line: key=value  (type auto-detected)",
                            "One value per line — rotated per request. Type is auto-detected.",
                        ),
                    ),
                    size="2",
                    color=rx.color("gray", 11),
                ),
                rx.text_area(
                    value=PrepareDataState.import_text,
                    min_height="180px",
                    resize="both",
                    placeholder=rx.cond(
                        PrepareDataState.import_collection == "body_params",
                        rx.cond(
                            PrepareDataState.import_mode == "multi",
                            "id=1,2,3,4,5\nstatus=old,new",
                            "1\n2\n3\n4\n5",
                        ),
                        rx.cond(
                            PrepareDataState.import_mode == "multi",
                            "{id}=1\n{item}=book",
                            "1\n2\n3",
                        ),
                    ),
                    on_change=PrepareDataState.set_import_text,  # type: ignore[reportArgumentType]
                ),
                spacing="2",
                width="100%",
            ),
            rx.hstack(
                rx.button(
                    "Cancel",
                    variant="soft",
                    on_click=PrepareDataState.close_import_dialog,  # type: ignore[reportArgumentType]
                ),
                rx.button(
                    "Import",
                    on_click=PrepareDataState.submit_import_items,  # type: ignore[reportArgumentType]
                ),
                spacing="3",
            ),
            spacing="4",
            width="100%",
            padding="2rem",
        ),
        is_open=(PrepareDataState.import_dialog_for_route == route_index),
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
                    on_click=PrepareDataState.remove_route(index),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
            ),
            rx.grid(
                top_field(
                    "Target URL *",
                    "Base URL for this route (e.g., https://api.example.com).",
                    rx.input(
                        value=route.target_url,
                        placeholder="https://api.example.com",
                        size="3",
                        on_change=lambda v: PrepareDataState.update_route_field(index, "target_url", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                top_field(
                    "Path",
                    "Relative path below the target URL.",
                    rx.input(
                        value=route.path,
                        placeholder="/api/users/{id}",
                        size="3",
                        on_change=lambda v: PrepareDataState.update_route_field(index, "path", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                top_field(
                    "Method",
                    "HTTP verb for this route.",
                    rx.select(
                        ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"],
                        value=route.method,
                        on_change=lambda v: PrepareDataState.update_route_field(index, "method", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                top_field(
                    "Body Content-Type",
                    "Select the format for the request body.",
                    rx.select(
                        BODY_CONTENT_TYPE_OPTIONS,
                        value=route.body_payload["content_type"],
                        on_change=lambda val: PrepareDataState.set_route_body_content_type(index, val),  # type: ignore[reportCallIssue]
                    ),
                ),
                columns="4",
                spacing="4",
                width="100%",
            ),
            rx.grid(
                top_field(
                    "Protocol",
                    "Override the main URL scheme if needed.",
                    rx.select(
                        ["inherit", "http", "https"],
                        value=route.scheme,
                        on_change=lambda v: PrepareDataState.update_route_field(index, "scheme", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                top_field(
                    "HTTP Version",
                    "Keep inherit unless the endpoint requires a version.",
                    rx.select(
                        ["inherit", "1.1", "2"],
                        value=route.http_version,
                        on_change=lambda v: PrepareDataState.update_route_field(index, "http_version", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                top_field(
                    "Expected Status",
                    "HTTP status code to expect.",
                    rx.input(
                        value=route.expected_status_code,
                        type="number",
                        min="100",
                        max="599",
                        on_change=lambda v: PrepareDataState.update_route_field(index, "expected_status_code", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                top_field(
                    "Timeout (ms)",
                    "Per-request timeout override (0 = global 30s timeout).",
                    rx.input(
                        value=route.timeout_ms,
                        type="number",
                        min="0",
                        placeholder="0",
                        on_change=lambda v: PrepareDataState.update_route_field(index, "timeout_ms", v),  # type: ignore[reportCallIssue]
                    ),
                ),
                columns="4",
                spacing="4",
                width="100%",
            ),
            key_value_editor(
                index,
                "path_params",
                "Path Parameters",
                "Test values for path parameters like {id}.",
                route.path_params,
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
            import_dialog(index),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )


def routes_card(routes: Any) -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                rx.vstack(
                    rx.heading("Routes", size="5"),
                    rx.text(
                        "Configure HTTP requests to generate test data. "
                        "Each request execution produces one row of data.",
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.spacer(),
                rx.badge(
                    routes.length().to_string() + " route" + rx.cond(routes.length() != 1, "s", ""),
                    size="2",
                    color_scheme="gray",
                ),
                rx.button(
                    "Add Route",
                    size="2",
                    on_click=PrepareDataState.add_route,  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            rx.vstack(
                rx.foreach(routes, route_row),
                spacing="4",
                width="100%",
            ),
            spacing="4",
            width="100%",
        ),
        width="100%",
    )
