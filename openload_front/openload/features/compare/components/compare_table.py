"""Comparison table component - simplified for now."""

import reflex as rx


def compare_table() -> rx.Component:
    """Main comparison table component."""
    from ..state import CompareState

    return rx.cond(
        CompareState.table_rows,
        rx.table.root(
            rx.table.header(
                rx.table.row(
                    rx.table.column_header_cell(""),
                    rx.table.column_header_cell(""),
                    rx.table.column_header_cell("Run"),
                    rx.table.column_header_cell("Date"),
                    rx.table.column_header_cell("Status"),
                    rx.table.column_header_cell("Total Reqs"),
                    rx.table.column_header_cell("Error %"),
                    rx.table.column_header_cell("Avg RT (ms)"),
                    rx.table.column_header_cell("P95 (ms)"),
                    rx.table.column_header_cell("P99 (ms)"),
                    rx.table.column_header_cell("Req/s"),
                ),
            ),
            rx.table.body(
                rx.foreach(
                    CompareState.table_rows,
                    lambda row: rx.table.row(
                        rx.table.cell(rx.icon("grip-vertical")),
                        rx.table.cell(
                            rx.icon_button(
                                rx.icon("trash-2"),
                                on_click=lambda: CompareState.remove_run(row["run_id"]),
                            )
                        ),
                        rx.table.cell(
                            rx.cond(
                                row["is_baseline"],
                                rx.badge("★ Baseline"),
                                rx.text(row["name"]),
                            )
                        ),
                        rx.table.cell(rx.text(row["created_at"])),
                        rx.table.cell(rx.badge(row["status"])),
                        rx.table.cell(rx.text(str(row["total_requests"]))),
                        rx.table.cell(rx.text(f"{row['error_pct']}%")),
                        rx.table.cell(rx.text(f"{row['avg_time']}ms")),
                        rx.table.cell(rx.text(f"{row['p95']}ms")),
                        rx.table.cell(rx.text(f"{row['p99']}ms")),
                        rx.table.cell(rx.text(f"{row['req_per_sec']}")),
                        bg=rx.cond(row["is_baseline"], "amber.50", None),
                    ),
                ),
            ),
            width="100%",
        ),
        rx.text("No runs to compare", color="gray"),
    )
