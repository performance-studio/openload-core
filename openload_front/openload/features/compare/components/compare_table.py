"""Comparison table component with fixed header and baseline row."""

import reflex as rx

from ..state import CompareState

# Column width specifications (percentage of table width)
_COLUMN_WIDTHS = ["3%", "3%", "15%", "12%", "8%", "10%", "10%", "10%", "10%", "10%", "9%"]


def _delta_cell(value_text, delta_val, color_key) -> rx.Component:
    """Render a cell with value and colored delta badge."""
    return rx.vstack(
        rx.text(value_text, size="2", weight="bold"),
        rx.cond(
            delta_val,
            rx.box(
                rx.text(f"Δ {delta_val}", size="1", color="black"),
                padding="0.25rem 0.5rem",
                border_radius="0.25rem",
                bg=rx.cond(
                    color_key == "green",
                    rx.color("green", 3, alpha=True),
                    rx.cond(
                        color_key == "red",
                        rx.color("red", 3, alpha=True),
                        rx.color("gray", 3, alpha=True),
                    ),
                ),
            ),
            rx.box(),
        ),
        spacing="1",
    )


def _table_row(row) -> rx.Component:
    """Render a single table row."""
    return rx.table.row(
        rx.table.cell(
            rx.hstack(
                rx.icon_button(
                    rx.icon("crown", size=16),
                    on_click=CompareState.set_as_baseline(row["run_id"]),
                    size="1",
                    is_disabled=row["is_baseline"],
                    color_scheme=rx.cond(row["is_baseline"], "gray", "amber"),
                ),
                rx.icon_button(
                    rx.icon("chevron-up", size=16),
                    on_click=CompareState.move_run_up(row["run_id"]),
                    size="1",
                    is_disabled=row["index"] == 0,
                ),
                rx.icon_button(
                    rx.icon("chevron-down", size=16),
                    on_click=CompareState.move_run_down(row["run_id"]),
                    size="1",
                ),
                spacing="0",
            ),
            padding="0.25rem",
        ),
        rx.table.cell(
            rx.icon_button(
                rx.icon("trash-2", size=16),
                on_click=CompareState.remove_run(row["run_id"]),
                size="1",
                color_scheme="red",
            ),
            padding="0.5rem",
        ),
        rx.table.cell(
            rx.hstack(
                rx.text(row["name"], size="2"),
                rx.cond(
                    row["is_baseline"],
                    rx.badge("Baseline", color_scheme="amber", size="1"),
                    rx.box(),
                ),
                spacing="2",
                align="center",
            ),
        ),
        rx.table.cell(
            rx.cond(
                row["created_at"] != "",
                rx.moment(row["created_at"], format="HH:mm:ss DD MMM YYYY"),
                rx.text("-", size="1"),
            )
        ),
        rx.table.cell(
            rx.badge(
                row["status"],
                color_scheme=rx.cond(
                    row["status"] == "completed",
                    "green",
                    "orange",
                ),
            ),
        ),
        rx.table.cell(rx.text(row["total_requests"], size="2")),
        rx.table.cell(
            _delta_cell(
                f"{row['avg_time']}ms",
                row["delta_avg_time"],
                row["color_avg_time"],
            )
        ),
        rx.table.cell(
            _delta_cell(
                f"{row['p95']}ms",
                row["delta_p95"],
                row["color_p95"],
            )
        ),
        rx.table.cell(
            _delta_cell(
                f"{row['p99']}ms",
                row["delta_p99"],
                row["color_p99"],
            )
        ),
        rx.table.cell(
            _delta_cell(
                f"{row['req_per_sec']}",
                row["delta_req_per_sec"],
                row["color_req_per_sec"],
            )
        ),
        rx.table.cell(
            _delta_cell(
                f"{row['error_pct']}%",
                row["delta_error_pct"],
                row["color_error_pct"],
            )
        ),
        bg=rx.cond(
            row["is_baseline"],
            rx.color("amber", 2),
            None,
        ),
    )


def _table_header() -> rx.Component:
    """Table header row (column names)."""
    return rx.table.header(
        rx.table.row(
            rx.table.column_header_cell("", width=_COLUMN_WIDTHS[0]),
            rx.table.column_header_cell("", width=_COLUMN_WIDTHS[1]),
            rx.table.column_header_cell("Run", width=_COLUMN_WIDTHS[2]),
            rx.table.column_header_cell("Date", width=_COLUMN_WIDTHS[3]),
            rx.table.column_header_cell("Status", width=_COLUMN_WIDTHS[4]),
            rx.table.column_header_cell("Requests", width=_COLUMN_WIDTHS[5]),
            rx.table.column_header_cell("Avg (ms)", width=_COLUMN_WIDTHS[6]),
            rx.table.column_header_cell("P95 (ms)", width=_COLUMN_WIDTHS[7]),
            rx.table.column_header_cell("P99 (ms)", width=_COLUMN_WIDTHS[8]),
            rx.table.column_header_cell("Req/s", width=_COLUMN_WIDTHS[9]),
            rx.table.column_header_cell("Error %", width=_COLUMN_WIDTHS[10]),
        ),
    )


def compare_table() -> rx.Component:
    """Comparison table with fixed header + baseline, scrollable body."""
    return rx.cond(
        CompareState.table_rows,
        rx.box(
            # Fixed: header + baseline row (always visible)
            rx.table.root(
                _table_header(),
                rx.table.body(
                    rx.foreach(CompareState.baseline_rows, _table_row),
                ),
                width="100%",
                size="2",
                style={"tableLayout": "fixed"},
            ),
            # Scrollable: non-baseline rows
            rx.box(
                rx.table.root(
                    rx.table.header(
                        rx.table.row(
                            rx.table.column_header_cell("", width=_COLUMN_WIDTHS[0]),
                            rx.table.column_header_cell("", width=_COLUMN_WIDTHS[1]),
                            rx.table.column_header_cell("Run", width=_COLUMN_WIDTHS[2]),
                            rx.table.column_header_cell("Date", width=_COLUMN_WIDTHS[3]),
                            rx.table.column_header_cell("Status", width=_COLUMN_WIDTHS[4]),
                            rx.table.column_header_cell("Requests", width=_COLUMN_WIDTHS[5]),
                            rx.table.column_header_cell("Avg (ms)", width=_COLUMN_WIDTHS[6]),
                            rx.table.column_header_cell("P95 (ms)", width=_COLUMN_WIDTHS[7]),
                            rx.table.column_header_cell("P99 (ms)", width=_COLUMN_WIDTHS[8]),
                            rx.table.column_header_cell("Req/s", width=_COLUMN_WIDTHS[9]),
                            rx.table.column_header_cell("Error %", width=_COLUMN_WIDTHS[10]),
                        ),
                        style={"visibility": "hidden", "height": "0"},
                    ),
                    rx.table.body(
                        rx.foreach(CompareState.non_baseline_rows, _table_row),
                    ),
                    width="100%",
                    size="2",
                    style={"tableLayout": "fixed"},
                ),
                max_height="380px",
                overflow_y="scroll",
                overflow_x="auto",
            ),
            border="1px solid",
            border_color=rx.color("gray", 6),
            border_radius="0.5rem",
            width="100%",
        ),
        rx.box(
            rx.vstack(
                rx.icon("inbox", size=48, color=rx.color("gray", 8)),
                rx.text(
                    "No runs to compare",
                    size="3",
                    color=rx.color("gray", 10),
                ),
                spacing="3",
                align="center",
            ),
            padding="2rem",
            border="1px solid",
            border_color=rx.color("gray", 6),
            border_radius="0.5rem",
            width="100%",
            text_align="center",
        ),
    )
