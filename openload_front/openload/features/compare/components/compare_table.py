"""Comparison table component with improved styling and delta highlighting."""

import reflex as rx


def compare_table() -> rx.Component:
    """Main comparison table component with drag-drop and delta highlighting."""
    from ..state import CompareState

    return rx.cond(
        CompareState.table_rows,
        rx.box(
            rx.table.root(
                rx.table.header(
                    rx.table.row(
                        rx.table.column_header_cell("", width="3%"),
                        rx.table.column_header_cell("", width="3%"),
                        rx.table.column_header_cell("Run", width="15%"),
                        rx.table.column_header_cell("Date", width="12%"),
                        rx.table.column_header_cell("Status", width="8%"),
                        rx.table.column_header_cell("Requests", width="10%"),
                        rx.table.column_header_cell("Error %", width="8%"),
                        rx.table.column_header_cell("Avg (ms)", width="10%"),
                        rx.table.column_header_cell("P95 (ms)", width="10%"),
                        rx.table.column_header_cell("P99 (ms)", width="10%"),
                        rx.table.column_header_cell("Req/s", width="10%"),
                    ),
                ),
                rx.table.body(
                    rx.foreach(
                        CompareState.table_rows,
                        lambda row: rx.table.row(
                            rx.table.cell(
                                rx.hstack(
                                    rx.icon_button(
                                        rx.icon("chevron-up", size=16),
                                        on_click=lambda: CompareState.move_run_up(row["run_id"]),
                                        size="1",
                                        is_disabled=row["index"] == 0,
                                    ),
                                    rx.icon_button(
                                        rx.icon("chevron-down", size=16),
                                        on_click=lambda: CompareState.move_run_down(row["run_id"]),
                                        size="1",
                                    ),
                                    spacing="0",
                                ),
                                padding="0.25rem",
                            ),
                            rx.table.cell(
                                rx.icon_button(
                                    rx.icon("trash-2", size=16),
                                    on_click=lambda: CompareState.remove_run(row["run_id"]),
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
                            rx.table.cell(rx.text(row["created_at"], size="1")),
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
                            rx.table.cell(rx.text(f"{row['error_pct']}%", size="2")),
                            rx.table.cell(
                                rx.vstack(
                                    rx.text(f"{row['avg_time']}ms", size="2", weight="bold"),
                                    rx.cond(
                                        row["delta_avg_time"],
                                        rx.text(f"Δ {row['delta_avg_time']}ms", size="1", color=rx.color("gray", 10)),
                                        rx.box(),
                                    ),
                                    spacing="1",
                                ),
                            ),
                            rx.table.cell(
                                rx.vstack(
                                    rx.text(f"{row['p95']}ms", size="2", weight="bold"),
                                    rx.cond(
                                        row["delta_p95"],
                                        rx.text(f"Δ {row['delta_p95']}ms", size="1", color=rx.color("gray", 10)),
                                        rx.box(),
                                    ),
                                    spacing="1",
                                ),
                            ),
                            rx.table.cell(
                                rx.vstack(
                                    rx.text(f"{row['p99']}ms", size="2", weight="bold"),
                                    rx.cond(
                                        row["delta_p99"],
                                        rx.text(f"Δ {row['delta_p99']}ms", size="1", color=rx.color("gray", 10)),
                                        rx.box(),
                                    ),
                                    spacing="1",
                                ),
                            ),
                            rx.table.cell(
                                rx.text(f"{row['req_per_sec']}", size="2"),
                            ),
                            bg=rx.cond(row["is_baseline"], rx.color("amber", 2), None),
                        ),
                    ),
                ),
                width="100%",
                size="2",
            ),
            border="1px solid",
            border_color=rx.color("gray", 6),
            border_radius="0.5rem",
            overflow_x="auto",
        ),
        rx.box(
            rx.vstack(
                rx.icon("inbox", size=48, color=rx.color("gray", 8)),
                rx.text("No runs to compare", size="3", color=rx.color("gray", 10)),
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
