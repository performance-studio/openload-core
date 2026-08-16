from typing import Any

import reflex as rx

from ...shared.components.badges import protocol_badge
from ...shared.components.charts import analytics_chart, charts_brush, response_time_chart
from ...states import RunAnalyticsState


def route_filter_dropdown() -> rx.Component:
    """Dropdown to filter the chart by a specific route."""
    return rx.dropdown_menu.root(
        rx.dropdown_menu.trigger(
            rx.button(
                rx.icon("route", size=16),
                rx.cond(
                    RunAnalyticsState.selected_route,
                    RunAnalyticsState.selected_route,
                    rx.text("All Routes"),
                ),
                size="2",
                variant=rx.cond(RunAnalyticsState.selected_route, "solid", "outline"),
            )
        ),
        rx.dropdown_menu.content(
            rx.dropdown_menu.item(
                "All Routes",
                on_click=lambda: RunAnalyticsState.set_selected_route(""),
            ),
            rx.dropdown_menu.separator(),
            rx.foreach(
                RunAnalyticsState.route_names,
                lambda name: rx.dropdown_menu.item(
                    name,
                    on_click=lambda: RunAnalyticsState.set_selected_route(name),
                ),
            ),
        ),
    )


def performance_chart_controls() -> rx.Component:
    """Dropdown menu with performance chart controls."""
    return rx.dropdown_menu.root(
        rx.dropdown_menu.trigger(
            rx.button(
                rx.icon("settings", size=20),
                rx.text("Performance Options"),
                size="2",
            )
        ),
        rx.dropdown_menu.content(
            rx.vstack(
                rx.text("Series", size="2", weight="bold"),
                rx.hstack(
                    rx.checkbox(
                        "Requests/s",
                        checked=RunAnalyticsState.performance_series["requests"],
                        on_change=lambda _: RunAnalyticsState.toggle_series("requests"),
                        size="2",
                    ),
                ),
                rx.hstack(
                    rx.checkbox(
                        "Failures/s",
                        checked=RunAnalyticsState.performance_series["failures"],
                        on_change=lambda _: RunAnalyticsState.toggle_series("failures"),
                        size="2",
                    ),
                ),
                rx.divider(),
                rx.text("Graph Type", size="2", weight="bold"),
                rx.radio_group(
                    ["Smooth", "Step"],
                    value=RunAnalyticsState.chart_type_label,
                    on_change=RunAnalyticsState.set_chart_type,
                ),
                spacing="3",
                padding="1rem",
                width="300px",
            ),
            on_close_auto_focus=rx.prevent_default,
        ),
    )


def response_time_chart_controls() -> rx.Component:
    """Dropdown menu with response time chart controls."""
    return rx.dropdown_menu.root(
        rx.dropdown_menu.trigger(
            rx.button(
                rx.icon("settings", size=20),
                rx.text("Latency Options"),
                size="2",
            )
        ),
        rx.dropdown_menu.content(
            rx.vstack(
                rx.text("Percentiles", size="2", weight="bold"),
                rx.hstack(
                    rx.checkbox(
                        "p50 (ms)",
                        checked=RunAnalyticsState.response_time_series["p50"],
                        on_change=lambda _: RunAnalyticsState.toggle_response_time_series("p50"),
                        size="2",
                    ),
                ),
                rx.hstack(
                    rx.checkbox(
                        "p75 (ms)",
                        checked=RunAnalyticsState.response_time_series["p75"],
                        on_change=lambda _: RunAnalyticsState.toggle_response_time_series("p75"),
                        size="2",
                    ),
                ),
                rx.hstack(
                    rx.checkbox(
                        "p95 (ms)",
                        checked=RunAnalyticsState.response_time_series["p95"],
                        on_change=lambda _: RunAnalyticsState.toggle_response_time_series("p95"),
                        size="2",
                    ),
                ),
                rx.hstack(
                    rx.checkbox(
                        "p99 (ms)",
                        checked=RunAnalyticsState.response_time_series["p99"],
                        on_change=lambda _: RunAnalyticsState.toggle_response_time_series("p99"),
                        size="2",
                    ),
                ),
                rx.divider(),
                rx.text("Graph Type", size="2", weight="bold"),
                rx.radio_group(
                    ["Smooth", "Step"],
                    value=RunAnalyticsState.response_time_chart_type_label,
                    on_change=RunAnalyticsState.set_response_time_chart_type,
                ),
                rx.cond(
                    RunAnalyticsState.is_websocket_run,
                    rx.fragment(
                        rx.divider(),
                        rx.text("Latency Mode", size="2", weight="bold"),
                        rx.text(
                            RunAnalyticsState.response_time_metric_label,
                            size="1",
                            color=rx.color("gray", 10),
                        ),
                        rx.radio_group(
                            ["Auto (combined)", "Messages only", "Handshake only"],
                            value=RunAnalyticsState.response_time_metric_mode_label,
                            on_change=RunAnalyticsState.set_response_time_metric_mode,
                        ),
                    ),
                    rx.box(),
                ),
                rx.divider(),
                rx.text("Result Filter", size="2", weight="bold"),
                rx.text(
                    "Applies to the selected latency view",
                    size="1",
                    color=rx.color("gray", 10),
                ),
                rx.radio_group(
                    ["all", "passed", "failed"],
                    value=RunAnalyticsState.response_time_result_filter,
                    on_change=RunAnalyticsState.set_response_time_result_filter,
                ),
                spacing="3",
                padding="1rem",
                width="320px",
            ),
            on_close_auto_focus=rx.prevent_default,
        ),
    )


def info_stat(label: str, value: rx.Var) -> rx.Component:
    """Single info stat cell."""
    return rx.vstack(
        rx.text(label, size="2", color=rx.color("gray", 11)),
        rx.text(value, size="4", weight="bold"),
    )


def run_info_grid() -> rx.Component:
    """General information grid for run analytics."""
    return rx.cond(
        RunAnalyticsState.loaded_run_data,
        rx.vstack(
            # Project and Service row
            rx.hstack(
                rx.cond(
                    RunAnalyticsState.run_data.project_iid != "",
                    rx.vstack(
                        rx.text(
                            "Project",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        rx.link(
                            rx.text(
                                RunAnalyticsState.run_data.project_iid,
                                size="4",
                                weight="bold",
                                color=rx.color("blue", 11),
                            ),
                            href=f"/project/{RunAnalyticsState.run_data.project_iid}",
                        ),
                    ),
                    rx.box(),
                ),
                rx.cond(
                    RunAnalyticsState.run_data.service_iid != "",
                    rx.vstack(
                        rx.text(
                            "Service",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        rx.link(
                            rx.text(
                                RunAnalyticsState.run_data.service_iid,
                                size="4",
                                weight="bold",
                                color=rx.color("blue", 11),
                            ),
                            href=f"/service/{RunAnalyticsState.run_data.project_iid}/{RunAnalyticsState.run_data.service_iid}",
                        ),
                    ),
                    rx.box(),
                ),
                width="100%",
                spacing="6",
            ),
            rx.divider(),
            # Test description (collapsed accordion; only when present)
            rx.cond(
                RunAnalyticsState.run_data.description != "",
                rx.vstack(
                    rx.accordion.root(
                        rx.accordion.item(
                            header=rx.hstack(
                                rx.icon("file-text", size=16),
                                rx.text("Description", size="3", weight="bold"),
                                spacing="2",
                                align="center",
                                width="100%",
                            ),
                            content=rx.text(
                                RunAnalyticsState.run_data.description,
                                size="2",
                                color=rx.color("gray", 11),
                                white_space="pre-wrap",
                            ),
                            value="run-description",
                        ),
                        collapsible=True,
                        variant="ghost",
                        width="100%",
                    ),
                    rx.divider(),
                    width="100%",
                    spacing="0",
                ),
                rx.box(),
            ),
            # Stats grid
            rx.grid(
                rx.vstack(
                    rx.text("Test Run Name", size="2", color=rx.color("gray", 11)),
                    rx.hstack(
                        rx.text(RunAnalyticsState.run_name, size="4", weight="bold"),
                        protocol_badge(RunAnalyticsState.run_data.kind),
                        spacing="2",
                    ),
                ),
                info_stat(
                    "Total Requests",
                    RunAnalyticsState.total_requests,
                ),
                info_stat("Failures", RunAnalyticsState.failures),
                info_stat(
                    "Median",
                    RunAnalyticsState.median_time_formatted + "ms",
                ),
                info_stat(
                    "Avg",
                    RunAnalyticsState.avg_time_formatted + "ms",
                ),
                info_stat(
                    "Min",
                    RunAnalyticsState.min_time_formatted + "ms",
                ),
                info_stat(
                    "Max",
                    RunAnalyticsState.max_time_formatted + "ms",
                ),
                columns="4",
                spacing="4",
                width="100%",
            ),
            rx.divider(),
            # Created At and Ended At timestamps
            rx.hstack(
                rx.vstack(
                    rx.text(
                        "Started At",
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    rx.moment(
                        RunAnalyticsState.run_data.started_at,
                        format="HH:mm:ss DD MMM YYYY",
                    ),
                    width="100%",
                ),
                rx.cond(
                    RunAnalyticsState.run_data.ended_at != "",
                    rx.vstack(
                        rx.text(
                            "Ended At",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        rx.moment(
                            RunAnalyticsState.run_data.ended_at,
                            format="HH:mm:ss DD MMM YYYY",
                        ),
                        width="100%",
                    ),
                    rx.box(),
                ),
                width="100%",
                spacing="6",
            ),
            rx.divider(),
            # Action buttons
            rx.hstack(
                # Stop button (only visible when running)
                rx.cond(
                    RunAnalyticsState.run_data.status == "running",
                    rx.button(
                        rx.icon("square", size=16),
                        "Stop",
                        on_click=RunAnalyticsState.cancel_run,
                        size="3",
                        color_scheme="red",
                        variant="solid",
                    ),
                ),
                # Repeat test button
                rx.button(
                    rx.icon("repeat-2", size=16),
                    "Repeat test",
                    on_click=RunAnalyticsState.navigate_to_repeat_test,
                    size="3",
                    variant="outline",
                ),
                # Delete run button
                rx.button(
                    rx.icon("trash-2", size=16),
                    "Delete",
                    on_click=RunAnalyticsState.delete_run,
                    size="3",
                    color_scheme="red",
                    variant="outline",
                ),
                spacing="2",
                width="100%",
            ),
            spacing="4",
            width="100%",
        ),
        rx.box(
            rx.text(
                "No run data available",
                size="3",
                color=rx.color("gray", 11),
            ),
            padding="1rem",
            width="100%",
        ),
    )


def _error_detail_section(title: str, content: str) -> rx.Component:
    """Render a single error detail section."""
    return rx.cond(
        content,
        rx.vstack(
            rx.text(title, size="2", weight="bold"),
            # rx.el.pre instead of rx.code_block: Prism applies its own
            # overflow-x:auto and white-space:pre to the inner <pre> which
            # bypasses any wrapper constraints. rx.el.pre gives us direct control.
            rx.el.pre(
                content,
                font_size="11px",
                font_family="monospace",
                white_space="pre-wrap",
                word_break="break-all",
                overflow_wrap="break-word",
                overflow_x="hidden",
                overflow_y="auto",
                max_height="200px",
                width="100%",
                max_width="100%",
                min_width="0",
                margin="0",
                padding="0.5rem",
                box_sizing="border-box",
                background=rx.color("gray", 3),
                border_radius="4px",
                border="1px solid",
                border_color=rx.color("gray", 5),
            ),
            spacing="1",
            width="100%",
            min_width="0",
        ),
        rx.vstack(
            rx.text(title, size="2", weight="bold"),
            rx.text("no data found", size="2", color=rx.color("gray", 10)),
            spacing="1",
            width="100%",
        ),
    )


def _response_headers_table(items: rx.Var[list[list[str]]]) -> rx.Component:
    """Scrollable key-value table for response headers."""
    return rx.cond(
        items.length() > 0,
        rx.vstack(
            rx.text("Response Headers", size="2", weight="bold"),
            rx.box(
                rx.table.root(
                    rx.table.header(
                        rx.table.row(
                            rx.table.column_header_cell("Header", width="40%"),
                            rx.table.column_header_cell("Value"),
                        )
                    ),
                    rx.table.body(
                        rx.foreach(
                            items,
                            lambda pair: rx.table.row(
                                rx.table.cell(
                                    rx.text(pair[0], size="1", weight="medium", font_family="monospace"),
                                    vertical_align="top",
                                    padding="4px 8px",
                                ),
                                rx.table.cell(
                                    rx.text(pair[1], size="1", font_family="monospace", word_break="break-all"),
                                    padding="4px 8px",
                                ),
                            ),
                        )
                    ),
                    width="100%",
                    size="1",
                    variant="surface",
                ),
                max_height="200px",
                overflow_y="auto",
                overflow_x="auto",
                width="100%",
                max_width="100%",
                min_width="0",
                border="1px solid",
                border_color=rx.color("gray", 4),
                border_radius="4px",
            ),
            spacing="1",
            width="100%",
            min_width="0",
        ),
        rx.vstack(
            rx.text("Response Headers", size="2", weight="bold"),
            rx.text("no data found", size="2", color=rx.color("gray", 10)),
            spacing="1",
            width="100%",
        ),
    )


def _error_item(evt: dict[str, Any]) -> rx.Component:
    """One collapsible row per individual error event sample.

    Uses native <details>/<summary> so each row manages its own open/closed state
    independently — no shared Radix accordion state that causes all rows to toggle together.
    """
    return rx.el.details(
        rx.el.summary(
            rx.hstack(
                rx.text(evt["timestamp"], size="2", width="150px", color=rx.color("gray", 11)),
                rx.text(evt["route_method"], size="2", width="60px"),
                rx.text(
                    evt["route_path"],
                    size="2",
                    flex="1",
                    max_width="200px",
                    overflow="hidden",
                    text_overflow="ellipsis",
                    white_space="nowrap",
                    title=evt["route_path"],
                ),
                rx.badge(evt["status_code"], width="60px", color_scheme="red"),
                rx.text(evt["response_time_ms_str"], "ms", size="2", width="80px"),
                spacing="2",
                width="100%",
                align="center",
            ),
            cursor="pointer",
            padding="0.4rem 0.5rem",
            list_style="none",
            aria_label=evt["aria_label"],
        ),
        rx.box(
            rx.vstack(
                rx.divider(),
                _error_detail_section("Request Headers", evt["request_headers"]),
                _error_detail_section("Query Params", evt["query_params"]),
                _error_detail_section("Request Body", evt["request_body"]),
                _error_detail_section("Response Body", evt["response_body"]),
                _response_headers_table(evt["response_headers_items"].to(list[list[str]])),
                spacing="2",
                width="100%",
                min_width="0",
            ),
            width="100%",
            max_width="100%",
            min_width="0",
            overflow_x="hidden",
            padding="0.5rem",
            box_sizing="border-box",
        ),
        width="100%",
        max_width="100%",
        min_width="0",
        overflow_x="hidden",
        border_bottom="1px solid",
        border_color=rx.color("gray", 4),
    )


def failure_logs_section() -> rx.Component:
    """Failure logs with aggregated error details."""
    return rx.cond(
        RunAnalyticsState.has_errors,
        rx.vstack(
            rx.heading("Failure Logs", size="5"),
            # Error summary
            rx.vstack(
                rx.text("Error Summary", size="3", weight="bold", color=rx.color("gray", 11)),
                rx.foreach(
                    RunAnalyticsState.error_status_items,
                    lambda item: rx.hstack(
                        rx.text(item[0], ": ", size="2", weight="bold"),
                        rx.text(item[1], " failures", size="2"),
                        spacing="2",
                    ),
                ),
                padding="1rem",
                border="1px solid",
                border_color=rx.color("gray", 5),
                border_radius="0.5rem",
                spacing="2",
            ),
            # Failed Requests Log
            rx.vstack(
                rx.text("Failed Requests Log", size="3", weight="bold"),
                # Column header (outside scroll area so it stays visible)
                rx.hstack(
                    rx.text("Time", size="1", weight="bold", color=rx.color("gray", 10), width="60px"),
                    rx.text("Method", size="1", weight="bold", color=rx.color("gray", 10), width="60px"),
                    rx.text("Path", size="1", weight="bold", color=rx.color("gray", 10), flex="1", max_width="200px"),
                    rx.text("Status", size="1", weight="bold", color=rx.color("gray", 10), width="60px"),
                    rx.text("ms", size="1", weight="bold", color=rx.color("gray", 10), width="80px"),
                    spacing="2",
                    width="100%",
                    align="center",
                    padding="0.25rem 0.5rem",
                    background=rx.color("gray", 2),
                    border_radius="0.25rem",
                ),
                # Scrollable error items (fixed height for ~10 items)
                rx.box(
                    rx.vstack(
                        rx.foreach(RunAnalyticsState.error_events, _error_item),
                        spacing="0",
                        width="100%",
                        max_width="100%",
                        min_width="0",
                    ),
                    height="500px",
                    overflow_y="auto",
                    overflow_x="hidden",
                    border="1px solid",
                    border_color=rx.color("gray", 4),
                    border_radius="0.25rem",
                    width="100%",
                    max_width="100%",
                    min_width="0",
                ),
                # Pagination buttons (not scrollable)
                rx.hstack(
                    rx.button(
                        rx.icon("chevron-left", size=14),
                        "Prev",
                        on_click=RunAnalyticsState.prev_error_page,
                        size="2",
                        variant="soft",
                        disabled=~RunAnalyticsState.has_prev_error_page,
                    ),
                    rx.text(
                        "Page ",
                        RunAnalyticsState.error_page + 1,
                        " of ",
                        RunAnalyticsState.error_page_count,
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    rx.button(
                        "Next",
                        rx.icon("chevron-right", size=14),
                        on_click=RunAnalyticsState.next_error_page,
                        size="2",
                        variant="soft",
                        disabled=~RunAnalyticsState.has_next_error_page,
                    ),
                    spacing="2",
                    align="center",
                    justify="center",
                    width="100%",
                    padding_top="0.25rem",
                ),
                spacing="2",
                width="100%",
            ),
        ),
        rx.box(
            rx.text("No errors occurred", size="3", color=rx.color("gray", 11)),
            padding="1rem",
            width="100%",
        ),
    )


def _shard_row(shard: rx.Var) -> rx.Component:
    """One shard in the distribution grid."""
    return rx.table.row(
        rx.table.cell(rx.text(shard["shard_index"], size="2", weight="medium")),
        rx.table.cell(rx.text(shard["worker_label"], size="2", font_family="monospace")),
        rx.table.cell(rx.badge(shard["status"], color_scheme=shard["color"], variant="soft", size="1")),
        rx.table.cell(rx.text(shard["requests"], size="2")),
        rx.table.cell(
            rx.text(
                shard["failures"],
                size="2",
                color=rx.cond(shard["failures"] > 0, rx.color("red", 11), rx.color("gray", 11)),
            )
        ),
        rx.table.cell(rx.text(shard["p50_label"], size="2")),
        rx.table.cell(rx.text(shard["p95_label"], size="2")),
        rx.table.cell(rx.text(shard["p99_label"], size="2")),
        rx.table.cell(
            rx.cond(
                shard["error"] != "",
                rx.text(shard["error"], size="1", color=rx.color("red", 11)),
                rx.text("—", size="1", color=rx.color("gray", 9)),
            )
        ),
    )


def shard_distribution_section() -> rx.Component:
    """Per-shard breakdown of a distributed run.

    Renders nothing for a single-process run: there is one shard and it is the
    whole run, so the table would only restate the totals above it.

    The value of this panel is the comparison *between* rows. The merged run
    reports true percentiles over every shard's samples — correct, and unable
    to tell you that one pod ran three times slower than the rest.
    """
    return rx.cond(
        RunAnalyticsState.run_shards,
        rx.vstack(
            rx.hstack(
                rx.heading("Shard Distribution", size="5"),
                rx.badge(
                    RunAnalyticsState.shard_count_label,
                    color_scheme="blue",
                    variant="soft",
                    size="1",
                ),
                rx.spacer(),
                width="100%",
                align="center",
            ),
            rx.text(
                "Load was generated by several pods. Compare rows to spot a shard that lagged.",
                size="1",
                color=rx.color("gray", 10),
            ),
            rx.box(
                rx.table.root(
                    rx.table.header(
                        rx.table.row(
                            rx.table.column_header_cell("Shard"),
                            rx.table.column_header_cell("Generated by"),
                            rx.table.column_header_cell("Status"),
                            rx.table.column_header_cell("Requests"),
                            rx.table.column_header_cell("Failures"),
                            rx.table.column_header_cell("p50"),
                            rx.table.column_header_cell("p95"),
                            rx.table.column_header_cell("p99"),
                            rx.table.column_header_cell("Error"),
                        ),
                    ),
                    rx.table.body(rx.foreach(RunAnalyticsState.run_shards, _shard_row)),
                    variant="surface",
                    size="1",
                    width="100%",
                ),
                width="100%",
                overflow_x="auto",
            ),
            spacing="3",
            width="100%",
        ),
    )


def request_stats_section() -> rx.Component:
    """Request statistics table."""
    return rx.cond(
        RunAnalyticsState.filtered_request_stats,
        rx.vstack(
            rx.hstack(
                rx.heading("Request Statistics", size="5"),
                rx.spacer(),
                rx.hstack(
                    rx.button(
                        "All Phases",
                        size="1",
                        variant=rx.match(
                            RunAnalyticsState.scenario_role_filter,
                            ("", "solid"),
                            "soft",
                        ),
                        on_click=lambda: RunAnalyticsState.set_scenario_role_filter(""),
                    ),
                    rx.button(
                        "Main Only",
                        size="1",
                        variant=rx.match(
                            RunAnalyticsState.scenario_role_filter,
                            ("main", "solid"),
                            "soft",
                        ),
                        on_click=lambda: RunAnalyticsState.set_scenario_role_filter("main"),
                    ),
                    spacing="2",
                ),
                width="100%",
                align="center",
            ),
            rx.box(
                rx.table.root(
                    rx.table.header(
                        rx.table.row(
                            rx.table.column_header_cell("Type"),
                            rx.table.column_header_cell("Route"),
                            rx.table.column_header_cell("Phase"),
                            rx.table.column_header_cell("Requests"),
                            rx.table.column_header_cell("Failures"),
                            rx.table.column_header_cell("Median"),
                            rx.table.column_header_cell("Avg"),
                            rx.table.column_header_cell("Min"),
                            rx.table.column_header_cell("Max"),
                            rx.table.column_header_cell("p95"),
                            rx.table.column_header_cell("p99"),
                        ),
                    ),
                    rx.table.body(
                        rx.foreach(
                            RunAnalyticsState.formatted_request_stats,
                            lambda stat: rx.table.row(
                                rx.table.cell(rx.badge(stat["type"], variant="soft")),
                                rx.table.cell(
                                    rx.text(stat["name"], size="2", font_family="monospace"),
                                ),
                                rx.table.cell(
                                    rx.cond(
                                        stat["scenario_role"] != "",
                                        rx.text(stat["scenario_role"], size="2"),
                                        rx.text("main", size="2"),
                                    )
                                ),
                                rx.table.cell(rx.text(stat["requests"], size="2")),
                                rx.table.cell(rx.text(stat["failures"], size="2")),
                                rx.table.cell(rx.text(stat["median"], "ms", size="2")),
                                rx.table.cell(rx.text(stat["avg"], "ms", size="2")),
                                rx.table.cell(rx.text(stat["min"], "ms", size="2")),
                                rx.table.cell(rx.text(stat["max"], "ms", size="2")),
                                rx.table.cell(rx.text(stat["p95"], "ms", size="2")),
                                rx.table.cell(rx.text(stat["p99"], "ms", size="2")),
                            ),
                        ),
                    ),
                    width="100%",
                    size="2",
                    variant="surface",
                ),
                width="100%",
                overflow_x="auto",
            ),
            rx.cond(
                RunAnalyticsState.has_websocket_stats,
                rx.vstack(
                    rx.text("WebSocket Details", size="3", weight="bold", color=rx.color("gray", 11)),
                    rx.box(
                        rx.table.root(
                            rx.table.header(
                                rx.table.row(
                                    rx.table.column_header_cell("Route"),
                                    rx.table.column_header_cell("Handshakes"),
                                    rx.table.column_header_cell("HS Avg"),
                                    rx.table.column_header_cell("HS p95"),
                                    rx.table.column_header_cell("HS p99"),
                                    rx.table.column_header_cell("Messages"),
                                    rx.table.column_header_cell("Msg Avg"),
                                    rx.table.column_header_cell("Msg p95"),
                                    rx.table.column_header_cell("Msg p99"),
                                ),
                            ),
                            rx.table.body(
                                rx.foreach(
                                    RunAnalyticsState.formatted_request_stats,
                                    lambda stat: rx.cond(
                                        stat["type"] == "WS",
                                        rx.table.row(
                                            rx.table.cell(
                                                rx.text(stat["name"], size="2", font_family="monospace"),
                                            ),
                                            rx.table.cell(rx.text(stat["handshake_count"], size="2")),
                                            rx.table.cell(rx.text(stat["handshake_avg"], "ms", size="2")),
                                            rx.table.cell(rx.text(stat["handshake_p95"], "ms", size="2")),
                                            rx.table.cell(rx.text(stat["handshake_p99"], "ms", size="2")),
                                            rx.table.cell(rx.text(stat["message_count"], size="2")),
                                            rx.table.cell(rx.text(stat["message_avg"], "ms", size="2")),
                                            rx.table.cell(rx.text(stat["message_p95"], "ms", size="2")),
                                            rx.table.cell(rx.text(stat["message_p99"], "ms", size="2")),
                                        ),
                                        rx.table.row(),
                                    ),
                                ),
                            ),
                            width="100%",
                            size="2",
                            variant="surface",
                        ),
                        width="100%",
                        overflow_x="auto",
                    ),
                    spacing="2",
                    width="100%",
                ),
                rx.box(),
            ),
            spacing="4",
            width="100%",
        ),
        rx.box(
            rx.text(
                "No request statistics available",
                size="3",
                color=rx.color("gray", 11),
            ),
            padding="1rem",
            width="100%",
        ),
    )


def run_analytics_loaded_view() -> rx.Component:
    """Content when run data is loaded."""
    return rx.vstack(
        rx.heading("Run Analytics", size="7", weight="bold"),
        rx.text(
            "Performance metrics and charts",
            size="4",
            color=rx.color("gray", 11),
        ),
        rx.divider(),
        rx.card(
            rx.vstack(
                rx.hstack(
                    rx.heading("General Information", size="5"),
                    rx.match(
                        RunAnalyticsState.run_data.status,
                        ("completed", rx.badge("Completed", color_scheme="green")),
                        ("completed_with_errors", rx.badge("Completed w/ Errors", color_scheme="yellow")),
                        ("running", rx.badge("Running", color_scheme="blue")),
                        ("stopped", rx.badge("Stopped", color_scheme="orange")),
                        ("failed", rx.badge("Failed", color_scheme="red")),
                        ("queued", rx.badge("Queued", color_scheme="gray")),
                        rx.box(),
                    ),
                    rx.cond(
                        RunAnalyticsState.run_data.scheduled_run_id != "",
                        rx.badge("Scheduled Execution", color_scheme="blue"),
                        rx.box(),
                    ),
                    protocol_badge(RunAnalyticsState.run_data.kind),
                    rx.spacer(),
                    rx.cond(
                        RunAnalyticsState.run_data.status == "running",
                        rx.hstack(
                            rx.button(
                                rx.icon("refresh-cw", size=16),
                                "Refresh",
                                size="2",
                                on_click=RunAnalyticsState.refresh_progress,
                            ),
                            rx.hstack(
                                rx.text("Live:", size="2", color_scheme="gray"),
                                rx.select(
                                    ["1s", "5s", "15s", "30s", "60s", "Off"],
                                    value=RunAnalyticsState.poll_interval_value,
                                    on_change=RunAnalyticsState.set_poll_interval,
                                    size="1",
                                    width="80px",
                                ),
                                spacing="2",
                                align="center",
                            ),
                            spacing="2",
                            align="center",
                        ),
                        rx.box(),
                    ),
                    width="100%",
                    align="center",
                ),
                run_info_grid(),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        rx.card(
            request_stats_section(),
            shard_distribution_section(),
            width="100%",
        ),
        rx.card(
            failure_logs_section(),
            width="100%",
        ),
        rx.hstack(
            rx.text("Route Filter:", size="2", color=rx.color("gray", 11)),
            route_filter_dropdown(),
            spacing="2",
            align="center",
            width="100%",
        ),
        rx.card(
            rx.vstack(
                rx.hstack(
                    rx.vstack(
                        rx.heading("Performance Chart", size="5"),
                        rx.text(
                            "Overall metrics over time (aggregate across all routes)",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                    ),
                    performance_chart_controls(),
                    justify="between",
                    width="100%",
                    align="start",
                ),
                analytics_chart(),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        charts_brush(),
        rx.card(
            rx.vstack(
                rx.hstack(
                    rx.vstack(
                        rx.heading("Response Time", size="5"),
                        rx.text(
                            "Latency percentiles over time (p50, p75, p95, p99 in ms)",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        rx.text(
                            RunAnalyticsState.response_time_metric_label,
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        spacing="1",
                    ),
                    response_time_chart_controls(),
                    justify="between",
                    width="100%",
                    align="start",
                ),
                response_time_chart(),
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
                    rx.tooltip(
                        rx.icon_button(
                            rx.icon("copy", size=28),
                            size="2",
                            variant="ghost",
                            color_scheme="gray",
                            on_click=RunAnalyticsState.copy_planned_payload,
                        ),
                        content="Copy payload to clipboard",
                    ),
                    width="100%",
                    align="center",
                ),
                rx.text(
                    "Full configuration stored by the backend when this run was created "
                    "(includes name, target URL, load shape, routes, and SLA criteria).",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                rx.cond(
                    RunAnalyticsState.planned_payload_json != "",
                    rx.box(
                        rx.code_block(
                            RunAnalyticsState.planned_payload_json,
                            language="json",
                            font_size="11px",
                            width="100%",
                            word_break="break-word",
                            white_space="pre-wrap",
                            overflow_wrap="break-word",
                        ),
                        width="100%",
                        height="400px",
                        overflow_y="auto",
                        overflow_x="auto",
                        border=f"1px solid {rx.color('gray', 4)}",
                        border_radius="0.75rem",
                        padding="0.75rem",
                        bg=rx.color("gray", 2),
                    ),
                    rx.box(
                        rx.text(
                            "No payload stored for this run.",
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        padding="1rem",
                    ),
                ),
                spacing="4",
                width="100%",
            ),
            width="100%",
        ),
        rx.box(
            rx.link(
                rx.button("Back", size="3"),
                href=RunAnalyticsState.back_url,
            ),
            position="sticky",
            bottom="1rem",
            z_index="40",
            padding="0.5rem 1rem",
            background=rx.color("gray", 1),
            border_radius="0.5rem",
            box_shadow="0 2px 8px rgba(0,0,0,0.12)",
            display="inline-block",
            align_self="start",
        ),
        spacing="6",
        width="100%",
    )


def run_analytics_empty_view() -> rx.Component:
    """Content when run data is not loaded."""
    return rx.vstack(
        rx.cond(
            RunAnalyticsState.loading,
            rx.text("Loading...", size="4"),
            rx.text("Run data not found", size="4"),
        ),
        rx.link(rx.button("Back", size="3"), href=RunAnalyticsState.back_url),
        spacing="5",
        align="center",
        min_height="100vh",
    )
