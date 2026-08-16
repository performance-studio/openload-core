"""App Info dashboard — service health, live load, resources, retention."""

import reflex as rx

from ...shared.components import base_page
from ...states import AppInfoState

# ---------------------------------------------------------------------------
# Low-level primitives
# ---------------------------------------------------------------------------


def _dot(color: str) -> rx.Component:
    return rx.box(
        width="8px",
        height="8px",
        border_radius="50%",
        background_color=color,
        flex_shrink="0",
    )


def _status_dot(status: rx.Var) -> rx.Component:
    return rx.cond(
        status == "ok",
        _dot(rx.color("green", 9)),
        rx.cond(
            status == "degraded",
            _dot(rx.color("red", 9)),
            _dot(rx.color("gray", 7)),
        ),
    )


def _enabled_badge(on: rx.Var) -> rx.Component:
    return rx.cond(
        on,
        rx.badge("Enabled", color_scheme="green", variant="soft", size="1"),
        rx.badge("Disabled", color_scheme="gray", variant="soft", size="1"),
    )


def _section_label(title: str) -> rx.Component:
    return rx.text(
        title,
        size="1",
        weight="bold",
        color=rx.color("gray", 10),
        text_transform="uppercase",
        letter_spacing="0.05em",
    )


def _skeleton_card(w: str = "100%", h: str = "80px") -> rx.Component:
    return rx.skeleton(width=w, height=h, border_radius="8px")


# ---------------------------------------------------------------------------
# System Health strip
# ---------------------------------------------------------------------------


def _service_tile(svc: dict) -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.hstack(
                _status_dot(svc["status"]),
                rx.text(svc["name"], size="3", weight="bold"),
                spacing="2",
                align="center",
            ),
            rx.cond(
                svc["status"] == "ok",
                rx.hstack(
                    rx.badge("Healthy", color_scheme="green", variant="soft", size="1"),
                    rx.text(
                        svc["latency_ms"].to_string() + " ms",
                        size="1",
                        color=rx.color("gray", 10),
                    ),
                    spacing="2",
                    align="center",
                ),
                rx.cond(
                    svc["status"] == "degraded",
                    rx.hstack(
                        rx.badge("Degraded", color_scheme="red", variant="soft", size="1"),
                        rx.text(
                            svc["detail"],
                            size="1",
                            color=rx.color("red", 10),
                            max_width="160px",
                            overflow="hidden",
                            text_overflow="ellipsis",
                            white_space="nowrap",
                        ),
                        spacing="2",
                        align="center",
                    ),
                    rx.badge("Disabled", color_scheme="gray", variant="soft", size="1"),
                ),
            ),
            spacing="2",
            align="start",
        ),
        flex="1",
        min_width="180px",
    )


def _health_section() -> rx.Component:
    return rx.vstack(
        _section_label("System Health"),
        rx.cond(
            AppInfoState.is_loading,
            rx.hstack(
                _skeleton_card("33%", "70px"),
                _skeleton_card("33%", "70px"),
                _skeleton_card("33%", "70px"),
                spacing="3",
                width="100%",
            ),
            rx.hstack(
                rx.foreach(AppInfoState.services, _service_tile),
                spacing="3",
                width="100%",
                flex_wrap="wrap",
            ),
        ),
        spacing="3",
        width="100%",
    )


# ---------------------------------------------------------------------------
# Live Load metrics
# ---------------------------------------------------------------------------


def _metric_tile(label: str, value: rx.Var, color: str = "gray") -> rx.Component:
    return rx.card(
        rx.vstack(
            rx.text(
                value,
                size="7",
                weight="bold",
                color=rx.color(color, 11),
                line_height="1",
            ),
            rx.text(
                label,
                size="1",
                color=rx.color("gray", 10),
                text_align="center",
                weight="medium",
            ),
            spacing="2",
            align="center",
            padding_y="0.25rem",
        ),
        flex="1",
        min_width="110px",
    )


def _load_section() -> rx.Component:
    return rx.vstack(
        _section_label("Live Load"),
        rx.cond(
            AppInfoState.is_loading,
            rx.hstack(
                *[_skeleton_card("13%", "80px") for _ in range(7)],
                spacing="3",
                width="100%",
            ),
            rx.hstack(
                _metric_tile("All Runs", AppInfoState.total_runs, "blue"),
                _metric_tile("Live Now", AppInfoState.running_runs, "green"),
                _metric_tile("Pending", AppInfoState.queued_runs, "amber"),
                _metric_tile("Active Sched.", AppInfoState.active_scheduled, "purple"),
                _metric_tile("Total Sched.", AppInfoState.total_scheduled, "gray"),
                _metric_tile("Projects", AppInfoState.projects_count, "orange"),
                _metric_tile("Services", AppInfoState.services_count, "cyan"),
                spacing="3",
                width="100%",
                flex_wrap="wrap",
            ),
        ),
        spacing="3",
        width="100%",
    )


# ---------------------------------------------------------------------------
# 7-day API activity chart + error code breakdown
# ---------------------------------------------------------------------------


def _error_code_chip(item: dict) -> rx.Component:
    return rx.badge(
        item["code"].to_string() + " x " + item["count"].to_string(),
        color_scheme=item["color"],
        variant="soft",
        size="2",
    )


def _history_chart() -> rx.Component:
    return rx.vstack(
        _section_label("API Activity — Last 7 Days"),
        rx.cond(
            AppInfoState.is_loading,
            rx.vstack(
                _skeleton_card("100%", "200px"),
                _skeleton_card("60%", "28px"),
                spacing="3",
                width="100%",
            ),
            rx.cond(
                AppInfoState.api_history.length() > 0,
                rx.vstack(
                    rx.recharts.area_chart(
                        rx.recharts.area(
                            data_key="successes",
                            stroke=rx.color("green", 9),
                            fill=rx.color("green", 3),
                            name="Success (1xx-3xx)",
                            is_animation_active=False,
                            type_="monotone",
                        ),
                        rx.recharts.area(
                            data_key="errors_4xx",
                            stroke=rx.color("amber", 9),
                            fill=rx.color("amber", 4),
                            name="4xx Errors",
                            is_animation_active=False,
                            type_="monotone",
                        ),
                        rx.recharts.area(
                            data_key="errors_5xx",
                            stroke=rx.color("red", 9),
                            fill=rx.color("red", 4),
                            name="5xx Errors",
                            is_animation_active=False,
                            type_="monotone",
                        ),
                        rx.recharts.x_axis(data_key="day"),
                        rx.recharts.y_axis(allow_decimals=False),
                        rx.recharts.cartesian_grid(stroke_dasharray="3 3"),
                        rx.recharts.legend(),
                        rx.recharts.graphing_tooltip(),
                        data=AppInfoState.api_history,
                        width="100%",
                        height=210,
                        margin={"top": 4, "right": 8, "left": 0, "bottom": 0},
                    ),
                    # Error code breakdown — only when there are errors
                    rx.cond(
                        AppInfoState.api_error_codes.length() > 0,
                        rx.vstack(
                            rx.text(
                                "Top error codes (7 days)",
                                size="1",
                                weight="medium",
                                color=rx.color("gray", 10),
                                text_transform="uppercase",
                                letter_spacing="0.05em",
                            ),
                            rx.hstack(
                                rx.foreach(
                                    AppInfoState.api_error_codes,
                                    _error_code_chip,
                                ),
                                spacing="2",
                                flex_wrap="wrap",
                            ),
                            spacing="2",
                            width="100%",
                        ),
                        rx.fragment(),
                    ),
                    spacing="3",
                    width="100%",
                ),
                rx.box(
                    rx.vstack(
                        rx.icon("chart_no_axes_column", size=28, color=rx.color("gray", 6)),
                        rx.text(
                            "No API calls recorded yet — data appears after the first request",
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        spacing="2",
                        align="center",
                    ),
                    display="flex",
                    justify_content="center",
                    align_items="center",
                    padding="2.5rem",
                    width="100%",
                    border=f"1px dashed {rx.color('gray', 5)}",
                    border_radius="8px",
                ),
            ),
        ),
        spacing="3",
        width="100%",
    )


# ---------------------------------------------------------------------------
# Resource Usage panel
# ---------------------------------------------------------------------------


def _mini_bar(pct: rx.Var, color: str = "blue") -> rx.Component:
    return rx.box(
        rx.box(
            width=pct.to_string() + "%",
            height="100%",
            background_color=rx.color(color, 8),
            border_radius="3px",
            transition="width 0.4s ease",
        ),
        width="100%",
        height="6px",
        background_color=rx.color("gray", 4),
        border_radius="3px",
        overflow="hidden",
    )


def _conn_row(label: str, open_: rx.Var, in_use: rx.Var, max_: rx.Var, max_str: rx.Var) -> rx.Component:
    return rx.vstack(
        rx.hstack(
            rx.text(label, size="2", color=rx.color("gray", 11), min_width="90px"),
            rx.text(
                open_.to_string() + " open",
                size="2",
                weight="medium",
            ),
            rx.text("·", size="2", color=rx.color("gray", 9)),
            rx.text(
                in_use.to_string() + " in use",
                size="2",
                color=rx.color("gray", 10),
            ),
            rx.spacer(),
            rx.text(
                "max " + max_str,
                size="1",
                color=rx.color("gray", 9),
            ),
            width="100%",
            spacing="1",
            align="center",
        ),
        spacing="1",
        width="100%",
    )


def _stat_row(label: str, value: rx.Var) -> rx.Component:
    return rx.hstack(
        rx.text(label, size="2", color=rx.color("gray", 11), min_width="110px"),
        rx.text(value, size="2", weight="medium"),
        width="100%",
        spacing="2",
    )


def _resources_panel() -> rx.Component:
    return rx.card(
        rx.vstack(
            _section_label("Resource Usage"),
            rx.divider(),
            # Memory
            rx.vstack(
                rx.hstack(
                    rx.text("Memory (heap)", size="2", weight="medium"),
                    rx.spacer(),
                    rx.text(
                        AppInfoState.proc_heap_pct.to_string() + "%",
                        size="2",
                        weight="bold",
                        color=rx.color("blue", 11),
                    ),
                    width="100%",
                    align="center",
                ),
                _mini_bar(AppInfoState.proc_heap_pct, "blue"),
                rx.hstack(
                    rx.text(
                        AppInfoState.proc_heap_in_use_mb.to_string() + " MB in use",
                        size="1",
                        color=rx.color("gray", 10),
                    ),
                    rx.spacer(),
                    rx.text(
                        AppInfoState.proc_sys_mb.to_string() + " MB sys",
                        size="1",
                        color=rx.color("gray", 9),
                    ),
                    width="100%",
                ),
                spacing="2",
                width="100%",
            ),
            rx.divider(),
            # Go runtime stats
            _stat_row("Goroutines", AppInfoState.proc_goroutines.to_string()),
            _stat_row("GC cycles", AppInfoState.proc_num_gc.to_string()),
            _stat_row("Uptime", AppInfoState.proc_uptime_human),
            rx.divider(),
            # DB connections
            rx.text("Connections", size="2", weight="medium"),
            _conn_row(
                "PostgreSQL",
                AppInfoState.proc_pg_open,
                AppInfoState.proc_pg_in_use,
                AppInfoState.proc_pg_max_open,
                AppInfoState.proc_pg_max_open_display,
            ),
            _conn_row(
                "ClickHouse",
                AppInfoState.proc_ch_open,
                AppInfoState.proc_ch_in_use,
                AppInfoState.proc_ch_max_open,
                AppInfoState.proc_ch_max_open_display,
            ),
            # S3 — show only when active
            rx.cond(
                AppInfoState.proc_s3_active,
                rx.hstack(
                    rx.text("S3 Storage", size="2", color=rx.color("gray", 11), min_width="90px"),
                    rx.text("1 open", size="2", weight="medium"),
                    rx.text("·", size="2", color=rx.color("gray", 9)),
                    rx.text(
                        AppInfoState.proc_s3_latency_ms.to_string() + " ms ping",
                        size="2",
                        color=rx.color("gray", 10),
                    ),
                    width="100%",
                    spacing="1",
                    align="center",
                ),
                rx.fragment(),
            ),
            spacing="3",
            align="start",
            width="100%",
        ),
        flex="1",
        min_width="280px",
    )


# ---------------------------------------------------------------------------
# Scheduler & Retention panel
# ---------------------------------------------------------------------------


def _policy_block(
    icon: str,
    title: str,
    enabled: rx.Var,
    days_label: str,
    days_val: rx.Var,
    last_run: rx.Var,
) -> rx.Component:
    return rx.vstack(
        rx.hstack(
            rx.icon(icon, size=14, color=rx.color("gray", 10)),
            rx.text(title, size="2", weight="bold"),
            rx.spacer(),
            _enabled_badge(enabled),
            spacing="2",
            align="center",
            width="100%",
        ),
        rx.cond(
            enabled,
            rx.vstack(
                rx.hstack(
                    rx.text(days_label, size="2", color=rx.color("gray", 11), min_width="90px"),
                    rx.text(
                        days_val.to_string() + " days",
                        size="2",
                        weight="medium",
                    ),
                    spacing="2",
                ),
                rx.hstack(
                    rx.text("Last run", size="2", color=rx.color("gray", 11), min_width="90px"),
                    rx.cond(
                        last_run != "",
                        rx.text(last_run, size="2", weight="medium"),
                        rx.text("Never", size="2", color=rx.color("gray", 9)),
                    ),
                    spacing="2",
                ),
                spacing="2",
                width="100%",
            ),
            rx.text(
                "Not configured",
                size="2",
                color=rx.color("gray", 9),
                padding_top="0.25rem",
            ),
        ),
        spacing="2",
        width="100%",
    )


def _scheduler_panel() -> rx.Component:
    return rx.card(
        rx.vstack(
            _section_label("Scheduler & Retention"),
            rx.divider(),
            _policy_block(
                icon="archive",
                title="Retention Archival",
                enabled=AppInfoState.cfg_retention_enabled,
                days_label="Keep for",
                days_val=AppInfoState.cfg_retention_days,
                last_run=AppInfoState.scheduler_last_retention,
            ),
            rx.divider(),
            _policy_block(
                icon="trash_2",
                title="S3 Purge",
                enabled=AppInfoState.cfg_max_retention_enabled,
                days_label="Purge after",
                days_val=AppInfoState.cfg_max_retention_days,
                last_run=AppInfoState.scheduler_last_purge,
            ),
            spacing="3",
            align="start",
            width="100%",
        ),
        flex="1",
        min_width="260px",
    )


# ---------------------------------------------------------------------------
# Worker fleet — distributed load generation
# ---------------------------------------------------------------------------


def _fleet_worker_row(w: rx.Var) -> rx.Component:
    """One worker in the fleet table."""
    return rx.table.row(
        rx.table.cell(
            rx.hstack(
                rx.badge(w["status"], color_scheme=w["color"], variant="soft", size="1"),
                rx.text(w["id"], size="1", weight="medium"),
                spacing="2",
                align="center",
            )
        ),
        rx.table.cell(
            rx.cond(
                w["run_id"] != "",
                rx.text(w["run_id"], size="1", font_family="monospace"),
                rx.text("—", size="1", color=rx.color("gray", 9)),
            )
        ),
        rx.table.cell(rx.text(w["shard_index"], size="1")),
        rx.table.cell(rx.text(w["vu_count"], size="1")),
        rx.table.cell(rx.text(w["requests"], size="1")),
        rx.table.cell(
            rx.text(
                w["failures"],
                size="1",
                color=rx.cond(w["failures"] > 0, rx.color("red", 11), rx.color("gray", 11)),
            )
        ),
        rx.table.cell(rx.text(w["pressure_label"], size="1")),
        rx.table.cell(rx.text(w["heartbeat_label"], size="1", color=rx.color("gray", 10))),
    )


def _fleet_panel() -> rx.Component:
    """Worker-fleet table.

    Hidden entirely when the fleet is off rather than rendered empty: a
    single-pod deployment has no fleet to report, and an empty worker table
    reads as "every worker is gone" — the one thing here that must not be
    misread.
    """
    return rx.cond(
        AppInfoState.fleet_enabled,
        rx.vstack(
            _section_label("Worker Fleet"),
            rx.hstack(
                _metric_tile("Live Workers", AppInfoState.fleet_live_workers, "green"),
                _metric_tile("Busy", AppInfoState.fleet_busy_workers, "blue"),
                _metric_tile("Master Pressure", AppInfoState.fleet_master_pressure_label, "amber"),
                _metric_tile("Master Share", AppInfoState.fleet_master_share_label, "purple"),
                spacing="3",
                width="100%",
                flex_wrap="wrap",
            ),
            rx.cond(
                AppInfoState.fleet_workers.length() > 0,
                rx.card(
                    rx.table.root(
                        rx.table.header(
                            rx.table.row(
                                rx.table.column_header_cell("Worker"),
                                rx.table.column_header_cell("Run"),
                                rx.table.column_header_cell("Shard"),
                                rx.table.column_header_cell("VUs"),
                                rx.table.column_header_cell("Requests"),
                                rx.table.column_header_cell("Failures"),
                                rx.table.column_header_cell("Pressure"),
                                rx.table.column_header_cell("Heartbeat"),
                            )
                        ),
                        rx.table.body(rx.foreach(AppInfoState.fleet_workers, _fleet_worker_row)),
                        variant="surface",
                        size="1",
                        width="100%",
                    ),
                    width="100%",
                ),
                rx.callout(
                    text="Fleet coordination is enabled, but no workers have registered yet.",
                    icon="info",
                    color_scheme="amber",
                    size="1",
                ),
            ),
            spacing="3",
            width="100%",
        ),
    )


# ---------------------------------------------------------------------------
# Bottom two-column row
# ---------------------------------------------------------------------------


def _bottom_row() -> rx.Component:
    return rx.cond(
        AppInfoState.is_loading,
        rx.hstack(
            _skeleton_card("50%", "240px"),
            _skeleton_card("50%", "240px"),
            spacing="4",
            width="100%",
        ),
        rx.hstack(
            _resources_panel(),
            _scheduler_panel(),
            spacing="4",
            width="100%",
            align="start",
            flex_wrap="wrap",
        ),
    )


# ---------------------------------------------------------------------------
# Page entry point
# ---------------------------------------------------------------------------


@rx.page(route="/app-info", title="App Dashboard", on_load=AppInfoState.load)
def app_info() -> rx.Component:
    """App info dashboard — accessible via direct URL only (not in sidebar nav)."""
    return base_page(
        rx.vstack(
            # ── Header ──────────────────────────────────────────────────────
            rx.box(
                rx.hstack(
                    rx.vstack(
                        rx.heading("App Dashboard", size="6", weight="bold"),
                        rx.text(
                            "Service health, live load & runtime metrics",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.spacer(),
                    rx.hstack(
                        rx.button(
                            rx.icon("refresh_cw", size=13),
                            "Refresh",
                            on_click=AppInfoState.refresh,
                            variant="soft",
                            color_scheme="gray",
                            size="2",
                        ),
                        rx.cond(
                            AppInfoState.auto_refresh,
                            rx.button(
                                rx.icon("pause", size=13),
                                "Auto",
                                on_click=AppInfoState.toggle_auto_refresh,
                                variant="solid",
                                color_scheme="blue",
                                size="2",
                            ),
                            rx.button(
                                rx.icon("play", size=13),
                                "Auto",
                                on_click=AppInfoState.toggle_auto_refresh,
                                variant="soft",
                                color_scheme="blue",
                                size="2",
                            ),
                        ),
                        spacing="2",
                    ),
                    width="100%",
                    align="center",
                ),
                width="100%",
                padding="1.5rem 1.5rem 1rem",
            ),
            rx.divider(margin="0"),
            # ── Error banner ─────────────────────────────────────────────────
            rx.cond(
                AppInfoState.error != "",
                rx.box(
                    rx.callout(
                        AppInfoState.error,
                        icon="triangle_alert",
                        color_scheme="red",
                        size="1",
                        width="100%",
                    ),
                    padding="0 1.5rem",
                    width="100%",
                ),
                rx.fragment(),
            ),
            # ── Content grid ─────────────────────────────────────────────────
            rx.vstack(
                _health_section(),
                rx.divider(),
                _load_section(),
                # The fleet panel renders nothing at all unless the fleet is
                # enabled, so the divider goes inside the same rx.cond — a bare
                # divider above an invisible section leaves a stray line.
                rx.cond(
                    AppInfoState.fleet_enabled,
                    rx.vstack(rx.divider(), _fleet_panel(), spacing="5", width="100%"),
                ),
                rx.divider(),
                _history_chart(),
                rx.divider(),
                _bottom_row(),
                spacing="5",
                width="100%",
                padding="1.25rem 1.5rem 2rem",
            ),
            spacing="0",
            width="100%",
        )
    )
