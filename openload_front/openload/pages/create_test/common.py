from typing import Any

import reflex as rx

from ...shared.models.load_test_config import BODY_CONTENT_TYPE_OPTIONS
from ...states import LoadTestState


def template_vars_help() -> rx.Component:
    """Hover card explaining {{template}} variable syntax available in request fields."""
    return rx.hover_card.root(
        rx.hover_card.trigger(
            rx.badge(
                "{{}} ?",
                variant="soft",
                color_scheme="gray",
                cursor="default",
                font_weight="600",
                font_size="11px",
            ),
        ),
        rx.hover_card.content(
            rx.vstack(
                rx.text("Template Variables", size="2", weight="bold"),
                rx.divider(),
                rx.text(
                    "Use {{...}} anywhere in paths, headers, query params, or body. Each request gets a fresh value.",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                rx.vstack(
                    rx.text("Generators", size="2", weight="bold"),
                    rx.hstack(
                        rx.code("{{uuid}}", size="1"),
                        rx.text("random UUID", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{random_int:1:100}}", size="1"),
                        rx.text("random integer in range", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{random_string:8}}", size="1"),
                        rx.text("random alphanumeric string of length n", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{random_email}}", size="1"),
                        rx.text("random email address", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{timestamp}}", size="1"),
                        rx.text("current Unix timestamp", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{iso_date}}", size="1"),
                        rx.text("current date as YYYY-MM-DD", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    spacing="1",
                ),
                rx.vstack(
                    rx.text("Time templates", size="2", weight="bold"),
                    rx.hstack(
                        rx.code("{{time:now:unix}}", size="1"),
                        rx.text("current Unix timestamp", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{time:now:human}}", size="1"),
                        rx.text("current UTC time in RFC3339", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{time:12-12-2026:unix}}", size="1"),
                        rx.text("specific date as Unix timestamp", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{time:12-12-2026:human}}", size="1"),
                        rx.text("specific date in RFC3339", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    rx.hstack(
                        rx.code("{{time:2026-01-01:2026-12-31:unix}}", size="1"),
                        rx.text("random Unix timestamp in date range", size="2", color=rx.color("gray", 11)),
                        spacing="2",
                        align="center",
                    ),
                    spacing="1",
                ),
                rx.vstack(
                    rx.text("Avoid", size="2", weight="bold", color=rx.color("red", 10)),
                    rx.text("Nesting templates — {{uuid:{{random_int:1:5}}}} is not supported.", size="2"),
                    rx.text("Spaces inside braces — {{random string}} won't match; use random_string.", size="2"),
                    spacing="1",
                ),
                spacing="3",
                max_width="420px",
            ),
        ),
    )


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
    hook_context: dict | None = None,
):
    """Return a lambda that updates a key-value item, dispatching to hook or active-scenario state."""
    if hook_context is not None:
        is_pre = hook_context["is_pre"]
        return lambda value: LoadTestState.update_hook_route_item(  # type: ignore[reportCallIssue]
            is_pre, route_index, collection, item_index, field, value
        )
    return lambda value: LoadTestState.update_active_route_item(  # type: ignore[reportCallIssue]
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
    hook_context: dict | None = None,
) -> rx.Component:
    """Key-value editor for headers, query params, path params, and body fields.
    When hook_context is provided (e.g. {"is_pre": True}), dispatches to hook
    state methods instead of active-scenario methods.
    """
    is_hook = hook_context is not None
    is_pre = hook_context["is_pre"] if is_hook else False

    def item_row(item: Any, item_index: int) -> rx.Component:
        return rx.vstack(
            rx.hstack(
                rx.input(
                    value=item.key,
                    placeholder="key",
                    on_change=route_item_change(route_index, collection, item_index, "key", hook_context),
                    flex="1",
                ),
                rx.cond(
                    item.strategy != "single",
                    rx.hstack(
                        rx.badge(
                            rx.vstack(
                                rx.text(item["values"].length().to_string() + " values", size="1"),
                                rx.text(item.strategy, size="1", color=rx.color("gray", 11)),
                                spacing="0",
                            ),
                            color_scheme="blue",
                            variant="soft",
                        ),
                        align="center",
                        flex="2",
                    ),
                    rx.input(
                        value=item.value,
                        placeholder="value",
                        on_change=route_item_change(route_index, collection, item_index, "value", hook_context),
                        flex="2",
                    ),
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=LoadTestState.remove_hook_route_item(is_pre, route_index, collection, item_index)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.remove_active_route_item(route_index, collection, item_index),  # type: ignore[reportCallIssue]
                ),
                width="100%",
                align="center",
                spacing="2",
            ),
            rx.cond(
                item.strategy != "single",
                rx.box(
                    rx.vstack(
                        rx.foreach(
                            item["values"],
                            lambda val: rx.text(
                                val,
                                size="2",
                                color=rx.color("gray", 10),
                                padding="0.25rem 0.5rem",
                                font_family="monospace",
                            ),
                        ),
                        width="100%",
                        spacing="0",
                        max_height="200px",
                        overflow_y="auto",
                        padding="0.5rem",
                        border=f"1px solid {rx.color('gray', 4)}",
                        border_radius="0.375rem",
                        bg=rx.color("gray", 2),
                    ),
                    width="100%",
                ),
            ),
            width="100%",
            spacing="2",
        )

    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.hstack(
                    rx.text(title, size="3", weight="bold"),
                    template_vars_help(),
                    align="center",
                    spacing="2",
                ),
                rx.text(helper, size="2", color=rx.color("gray", 11)),
                spacing="1",
                align="start",
            ),
            rx.spacer(),
            rx.hstack(
                rx.button(
                    "Import",
                    size="2",
                    variant="soft",
                    color_scheme="blue",
                    on_click=LoadTestState.open_import_dialog(route_index, collection),  # type: ignore[reportCallIssue]
                ),
                rx.button(
                    "Add",
                    size="2",
                    variant="soft",
                    on_click=LoadTestState.add_hook_route_item(is_pre, route_index, collection)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.add_active_route_item(route_index, collection),  # type: ignore[reportCallIssue]
                ),
                spacing="2",
            ),
            width="100%",
            align="center",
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


def body_payload_editor(
    route_index: int, body_payload: Any, body_params: Any = None, hook_context: dict | None = None
) -> rx.Component:
    is_hook = hook_context is not None
    is_pre = hook_context["is_pre"] if is_hook else False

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
                on_click=LoadTestState.remove_hook_body_param(is_pre, route_index, idx)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.remove_active_body_param(route_index, idx),  # type: ignore[reportCallIssue]
            ),
            spacing="1",
            align="center",
        )

    def body_field_item_row(item: Any, item_index: int) -> rx.Component:
        return rx.hstack(
            rx.input(
                value=item.key,
                placeholder="key",
                on_change=lambda val: (
                    LoadTestState.update_hook_body_field(is_pre, route_index, item_index, "key", val)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_body_field(route_index, item_index, "key", val)
                ),  # type: ignore[reportCallIssue]
            ),
            rx.input(
                value=item.value,
                placeholder="value",
                on_change=lambda val: (
                    LoadTestState.update_hook_body_field(is_pre, route_index, item_index, "value", val)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.update_active_body_field(route_index, item_index, "value", val)
                ),  # type: ignore[reportCallIssue]
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=LoadTestState.remove_hook_body_field(is_pre, route_index, item_index)  # type: ignore[reportCallIssue]
                if is_hook
                else LoadTestState.remove_active_body_field(route_index, item_index),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
        )

    body_params_section = rx.fragment()
    if body_params is not None:
        body_params_section = rx.cond(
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
                        on_click=LoadTestState.open_import_dialog(route_index, "body_params"),  # type: ignore[reportCallIssue]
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
                    on_click=LoadTestState.open_import_dialog(route_index, "body_params"),  # type: ignore[reportCallIssue]
                ),
                spacing="3",
                align="center",
            ),
        )

    return rx.vstack(
        top_field(
            "Body Content-Type",
            "Select the format for the request body.",
            rx.select(
                BODY_CONTENT_TYPE_OPTIONS,
                value=body_payload.content_type,
                on_change=lambda val: (
                    LoadTestState.set_hook_body_content_type(is_pre, route_index, val)  # type: ignore[reportCallIssue]
                    if is_hook
                    else LoadTestState.set_active_body_content_type(route_index, val)
                ),  # type: ignore[reportCallIssue]
                width="100%",
            ),
        ),
        rx.cond(
            (body_payload.content_type == "json")
            | (body_payload.content_type == "text")
            | (body_payload.content_type == "raw")
            | (body_payload.content_type == "binary"),
            rx.vstack(
                rx.vstack(
                    rx.hstack(
                        rx.text(
                            f"{body_payload.content_type.to_string().upper()} Body",
                            size="3",
                            weight="bold",
                        ),
                        template_vars_help(),
                        align="center",
                        spacing="2",
                    ),
                    rx.text_area(
                        value=body_payload.text_body,
                        min_height="180px",
                        width="100%",
                        resize="both",
                        on_change=lambda val: (
                            LoadTestState.set_hook_body_text(is_pre, route_index, val)  # type: ignore[reportCallIssue]
                            if is_hook
                            else LoadTestState.set_active_body_text(route_index, val)
                        ),  # type: ignore[reportCallIssue]
                        placeholder='{"id": $id, "status": $status}',
                    ),
                    rx.text(
                        "Paste your content here. Use $varname as placeholder — numbers/booleans are auto-detected, strings are auto-quoted. Use {{...}} for generated values.",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="2",
                    align="start",
                    width="100%",
                ),
                body_params_section,
                spacing="3",
                width="100%",
            ),
        ),
        rx.cond(
            (body_payload.content_type == "form-data") | (body_payload.content_type == "urlencoded"),
            rx.vstack(
                rx.hstack(
                    rx.vstack(
                        rx.text("Fields", size="3", weight="bold"),
                        rx.text(
                            f"Key-value pairs for {body_payload.content_type.to_string()}.",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.spacer(),
                    rx.hstack(
                        rx.button(
                            "Import",
                            size="2",
                            variant="soft",
                            color_scheme="blue",
                            on_click=LoadTestState.open_import_dialog(route_index, "body_fields"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Add Field",
                            size="2",
                            variant="soft",
                            on_click=LoadTestState.add_hook_body_field(is_pre, route_index)  # type: ignore[reportCallIssue]
                            if is_hook
                            else LoadTestState.add_active_body_field(route_index),  # type: ignore[reportCallIssue]
                        ),
                        spacing="2",
                    ),
                    width="100%",
                    align="center",
                ),
                rx.cond(
                    body_payload.fields.length() > 0,
                    rx.vstack(
                        rx.foreach(body_payload.fields, body_field_item_row),
                        spacing="2",
                        width="100%",
                    ),
                    rx.box(
                        rx.text("No fields yet.", size="2", color=rx.color("gray", 10)),
                        width="100%",
                        padding="0.75rem",
                        border=f"1px dashed {rx.color('gray', 6)}",
                        border_radius="0.75rem",
                    ),
                ),
                spacing="3",
                width="100%",
            ),
        ),
        spacing="4",
        width="100%",
    )


def import_dialog(route_index: int) -> rx.Component:
    """Per-route import dialog (opened by Import buttons in each key_value_editor)."""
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
                            variant=rx.cond(LoadTestState.import_collection == "path_params", "solid", "soft"),
                            on_click=LoadTestState.set_import_collection("path_params"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Query Params",
                            size="2",
                            variant=rx.cond(LoadTestState.import_collection == "query_params", "solid", "soft"),
                            on_click=LoadTestState.set_import_collection("query_params"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Headers",
                            size="2",
                            variant=rx.cond(LoadTestState.import_collection == "headers", "solid", "soft"),
                            on_click=LoadTestState.set_import_collection("headers"),  # type: ignore[reportCallIssue]
                        ),
                        rx.button(
                            "Body Params",
                            size="2",
                            variant=rx.cond(LoadTestState.import_collection == "body_params", "solid", "soft"),
                            color_scheme=rx.cond(LoadTestState.import_collection == "body_params", "violet", "gray"),
                            on_click=LoadTestState.set_import_collection("body_params"),  # type: ignore[reportCallIssue]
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
                        value=LoadTestState.import_mode,
                        on_change=LoadTestState.set_import_mode,  # type: ignore[reportArgumentType]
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
                LoadTestState.import_mode == "single",
                rx.grid(
                    rx.vstack(
                        rx.text("Key Name", size="3", weight="bold"),
                        rx.input(
                            value=LoadTestState.import_key,
                            placeholder="{id}",
                            on_change=LoadTestState.set_import_key,  # type: ignore[reportArgumentType]
                            size="3",
                            width="100%",
                        ),
                        spacing="2",
                        width="100%",
                    ),
                    rx.vstack(
                        rx.text("Strategy", size="3", weight="bold"),
                        rx.select(
                            ["single", "round-robin", "random"],
                            value=LoadTestState.import_strategy,
                            on_change=LoadTestState.set_import_strategy,  # type: ignore[reportArgumentType]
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
                        LoadTestState.import_collection == "body_params",
                        rx.cond(
                            LoadTestState.import_mode == "multi",
                            "One param per line: varname=val1,val2,val3  (numbers/booleans auto-detected, strings auto-quoted)",
                            "One value per line — cycled round-robin per VU iteration. Use $varname in the JSON body template.",
                        ),
                        rx.cond(
                            LoadTestState.import_mode == "multi",
                            "One param per line: {key}=value  (type auto-detected)",
                            "One value per line — rotated per request. Type is auto-detected.",
                        ),
                    ),
                    size="2",
                    color=rx.color("gray", 11),
                ),
                rx.text_area(
                    value=LoadTestState.import_text,
                    min_height="180px",
                    width="100%",
                    resize="both",
                    placeholder=rx.cond(
                        LoadTestState.import_collection == "body_params",
                        rx.cond(
                            LoadTestState.import_mode == "multi",
                            "id=1,2,3,4,5\nstatus=old,new",
                            "1\n2\n3\n4\n5",
                        ),
                        rx.cond(
                            LoadTestState.import_mode == "multi",
                            "{id}=1\n{item}=book",
                            "1\n2\n3",
                        ),
                    ),
                    on_change=LoadTestState.set_import_text,  # type: ignore[reportArgumentType]
                ),
                spacing="2",
                width="100%",
            ),
            rx.hstack(
                rx.button(
                    "Cancel",
                    variant="soft",
                    on_click=LoadTestState.close_import_dialog,  # type: ignore[reportArgumentType]
                ),
                rx.button(
                    "Import",
                    on_click=LoadTestState.submit_import_items,  # type: ignore[reportArgumentType]
                ),
                spacing="3",
            ),
            spacing="4",
            width="100%",
            padding="2rem",
        ),
        is_open=(LoadTestState.import_dialog_for_route == route_index),
    )


# ── Global Hook Editor ────────────────────────────────────────────────────────


def global_hook_editor(is_pre: bool) -> rx.Component:
    """Editor card for a global pre-hook or post-hook.
    Only visible when Main scenario is active AND the hook toggle is on.
    Global hooks execute exactly once per entire test run (not per-VU).
    Wrapped in an accordion so the editor can be collapsed/folded.
    """
    label = "Global Pre-Hook (setup)" if is_pre else "Global Post-Hook (cleanup)"
    color = "orange" if is_pre else "blue"
    description = (
        "Runs ONCE before any virtual users start. Use this to seed data, "
        "publish to Kafka, or prepare topology. If it fails, the whole test is aborted."
        if is_pre
        else "Runs ONCE after all virtual users finish. Use this to clean up seeded data. "
        "Failure is non-fatal — a warning is logged but the test result is unaffected."
    )

    # Visible only when Main is active AND the toggle is enabled.
    is_visible = rx.cond(
        is_pre,
        LoadTestState.global_pre_hook_enabled & LoadTestState.active_is_main,
        LoadTestState.global_post_hook_enabled & LoadTestState.active_is_main,
    )

    # Build the editor content (shared between accordion modes)
    editor_content = rx.vstack(
        # Target URL
        rx.vstack(
            rx.text("Target URL", size="2", weight="bold"),
            rx.text(
                "The HTTP service to call (may differ from the main test target).",
                size="1",
                color=rx.color("gray", 10),
            ),
            rx.input(
                value=rx.cond(
                    is_pre,
                    LoadTestState.global_pre_hook.target_url,
                    LoadTestState.global_post_hook.target_url,
                ),
                placeholder="http://example.com/seed",
                on_change=LoadTestState.set_pre_hook_target_url if is_pre else LoadTestState.set_post_hook_target_url,
                width="100%",
            ),
            spacing="1",
            width="100%",
        ),
        # Timeout + retry_count + abort
        rx.hstack(
            rx.vstack(
                rx.text("Timeout (seconds)", size="2", weight="bold"),
                rx.text("Max wait per route; 0 = default 30s.", size="1", color=rx.color("gray", 10)),
                rx.input(
                    value=rx.cond(
                        is_pre,
                        LoadTestState.global_pre_hook.timeout_seconds.to_string(),
                        LoadTestState.global_post_hook.timeout_seconds.to_string(),
                    ),
                    placeholder="30",
                    type="number",
                    on_change=LoadTestState.set_pre_hook_timeout if is_pre else LoadTestState.set_post_hook_timeout,
                    width="100px",
                ),
                spacing="1",
            ),
            rx.vstack(
                rx.text("Retry Count", size="2", weight="bold"),
                rx.text("Retries per route on failure; 0 = no retry.", size="1", color=rx.color("gray", 10)),
                rx.input(
                    value=rx.cond(
                        is_pre,
                        LoadTestState.global_pre_hook.retry_count.to_string(),
                        LoadTestState.global_post_hook.retry_count.to_string(),
                    ),
                    placeholder="0",
                    type="number",
                    on_change=lambda v: LoadTestState.set_hook_retry_count(is_pre, v),  # type: ignore[reportCallIssue]
                    width="100px",
                ),
                spacing="1",
            ),
            rx.cond(
                is_pre,
                rx.vstack(
                    rx.text("Abort on failure", size="2", weight="bold"),
                    rx.text("If ON: pre-hook failure stops the test.", size="1", color=rx.color("gray", 10)),
                    rx.switch(
                        checked=LoadTestState.global_pre_hook.abort_on_failure,
                        on_change=LoadTestState.set_pre_hook_abort,
                    ),
                    spacing="1",
                    align="center",
                ),
            ),
            rx.spacer(),
            spacing="4",
            align="end",
        ),
        rx.divider(),
        # Routes
        rx.hstack(
            rx.text("Routes", size="3", weight="bold"),
            rx.spacer(),
            rx.button(
                rx.icon("plus", size=14),
                "+ Route",
                size="2",
                variant="soft",
                color_scheme="green",
                on_click=lambda: LoadTestState.add_hook_route(is_pre),  # type: ignore[reportCallIssue]
            ),
            align="center",
            width="100%",
        ),
        rx.text(
            "HTTP routes executed in order. Extractors capture variables for use in main routes via {{var}} or from:pre_hook.",
            size="1",
            color=rx.color("gray", 10),
        ),
        rx.cond(
            is_pre,
            rx.foreach(
                LoadTestState.global_pre_hook.http_routes,
                lambda route, idx: hook_route_editor(is_pre=True, route=route, idx=idx),
            ),
            rx.foreach(
                LoadTestState.global_post_hook.http_routes,
                lambda route, idx: hook_route_editor(is_pre=False, route=route, idx=idx),
            ),
        ),
        spacing="3",
        width="100%",
    )

    return rx.cond(
        is_visible,
        rx.accordion.root(
            rx.accordion.item(
                header=rx.hstack(
                    rx.icon("zap", size=16, color=rx.color(color, 10)),
                    rx.text(label, size="3", weight="bold", color=rx.color(color, 10)),
                    rx.spacer(),
                    rx.badge("one-shot", variant="soft", color_scheme=color),
                    spacing="2",
                    align="center",
                    width="100%",
                ),
                content=rx.vstack(
                    rx.text(description, size="2", color=rx.color("gray", 10)),
                    rx.divider(),
                    editor_content,
                    spacing="3",
                    width="100%",
                ),
                value=f"hook_{'pre' if is_pre else 'post'}",
            ),
            collapsible=True,
            variant="ghost",
            width="100%",
            default_value=f"hook_{'pre' if is_pre else 'post'}",
        ),
    )


def hook_route_editor(is_pre: bool, route: Any, idx: Any) -> rx.Component:
    """Single route row inside a global hook editor — full editor matching main route capabilities."""
    from .http_tab import extract_inject_editor  # lazy import to avoid circular dependency

    hc = {"is_pre": is_pre}

    return rx.card(
        rx.vstack(
            # Header row: badge, method, path, remove
            rx.hstack(
                rx.badge(f"#{idx.to_string()}", variant="soft", color_scheme="gray"),
                rx.select(
                    ["GET", "POST", "PUT", "PATCH", "DELETE"],
                    value=route.method,
                    on_change=_hook_update(is_pre, idx, "method"),
                    width="100px",
                ),
                rx.input(
                    value=route.path,
                    placeholder="/api/seed",
                    on_change=_hook_update(is_pre, idx, "path"),
                    flex="2",
                ),
                rx.icon_button(
                    rx.icon("trash-2"),
                    size="2",
                    variant="soft",
                    color_scheme="red",
                    on_click=_hook_remove(is_pre, idx),
                ),
                spacing="2",
                align="center",
                width="100%",
            ),
            # Expected status
            rx.hstack(
                top_field(
                    "Expected Status",
                    "HTTP status code that means success.",
                    rx.input(
                        value=route.expected_status_code,
                        placeholder="200",
                        type="number",
                        min="100",
                        max="599",
                        on_change=_hook_update(is_pre, idx, "expected_status_code"),
                        width="90px",
                    ),
                ),
                rx.spacer(),
                spacing="3",
                align="end",
                width="100%",
            ),
            # Headers
            key_value_editor(
                idx,
                "headers",
                "Headers",
                "Optional request headers for this hook route.",
                route.headers,
                hook_context=hc,
            ),
            # Query params
            key_value_editor(
                idx,
                "query_params",
                "Query Params",
                "Optional query params to append to the URL.",
                route.query_params,
                hook_context=hc,
            ),
            # Body
            body_payload_editor(idx, route.body_payload, route.body_params, hook_context=hc),
            # Extractors / Injections / Validators
            extract_inject_editor(idx, route, hook_context=hc),
            spacing="3",
            width="100%",
        ),
        width="100%",
        padding="1rem",
    )


# ── Hook route helper factories (plain functions, NOT state methods) ──────────


def _hook_update(is_pre: bool, idx: Any, field: str):
    """Return a lambda that updates a hook route field via the generic update_hook_route."""
    return lambda v: LoadTestState.update_hook_route(is_pre, idx, field, v)  # type: ignore[reportCallIssue]


def _hook_remove(is_pre: bool, idx: Any):
    """Return a lambda that removes a hook route."""
    return lambda: LoadTestState.remove_hook_route(is_pre, idx)  # type: ignore[reportCallIssue]
