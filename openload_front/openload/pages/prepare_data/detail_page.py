"""Dataset detail page."""

import reflex as rx

from ...shared.components import base_page
from ...shared.utils.formatting import format_date
from ...states import PrepareDataState
from .common import dataset_status_color


@rx.page(route="/prepare-data/detail", on_load=PrepareDataState.on_mount_detail)
def prepare_data_detail_page() -> rx.Component:
    """Detail page for a dataset."""
    return base_page(
        rx.vstack(
            # Header
            rx.box(
                rx.hstack(
                    rx.link(
                        rx.button("← Back", size="2", variant="soft"),
                        href="/prepare-data",
                        _hover={"text_decoration": "none"},
                    ),
                    rx.vstack(
                        rx.hstack(
                            rx.heading(PrepareDataState.current_dataset.name, size="7", weight="bold"),
                            rx.badge(
                                PrepareDataState.current_dataset.status,
                                size="2",
                                color_scheme=dataset_status_color(PrepareDataState.current_dataset.status),
                            ),
                            rx.badge(
                                PrepareDataState.current_dataset.version.to_string(),
                                size="2",
                                color_scheme="gray",
                            ),
                            align="center",
                            spacing="2",
                        ),
                        spacing="1",
                        align="start",
                    ),
                    spacing="4",
                    width="100%",
                    align="center",
                ),
                rx.divider(),
                width="100%",
                padding="1.5rem",
            ),
            # Split panel
            rx.hstack(
                # Left panel: info, config, actions (30%)
                rx.box(
                    rx.vstack(
                        # Description
                        rx.cond(
                            PrepareDataState.current_dataset.description != "",
                            rx.text(
                                PrepareDataState.current_dataset.description,
                                size="2",
                                color=rx.color("gray", 11),
                            ),
                        ),
                        # Information card
                        rx.card(
                            rx.vstack(
                                rx.heading("Information", size="4", weight="bold"),
                                rx.divider(),
                                rx.grid(
                                    rx.vstack(
                                        rx.text("Dataset ID", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.code(PrepareDataState.current_dataset.dataset_id, font_size="11px"),
                                        spacing="1",
                                    ),
                                    rx.vstack(
                                        rx.text("Version", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.text("v" + PrepareDataState.current_dataset.version.to_string(), size="2"),
                                        spacing="1",
                                    ),
                                    rx.vstack(
                                        rx.text("Scope", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.text(PrepareDataState.current_dataset.scope, size="2"),
                                        spacing="1",
                                    ),
                                    rx.vstack(
                                        rx.text("Visibility", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.text(PrepareDataState.current_dataset.visibility, size="2"),
                                        spacing="1",
                                    ),
                                    columns="2",
                                    spacing="3",
                                    width="100%",
                                ),
                                rx.divider(),
                                rx.grid(
                                    rx.vstack(
                                        rx.text("Created", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.text(format_date(PrepareDataState.current_dataset.created_at), size="2"),
                                        spacing="1",
                                    ),
                                    rx.vstack(
                                        rx.text("Updated", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.text(format_date(PrepareDataState.current_dataset.updated_at), size="2"),
                                        spacing="1",
                                    ),
                                    columns="2",
                                    spacing="3",
                                    width="100%",
                                ),
                                spacing="3",
                                width="100%",
                            ),
                            width="100%",
                        ),
                        # Configuration card
                        rx.card(
                            rx.vstack(
                                rx.heading("Configuration", size="4", weight="bold"),
                                rx.divider(),
                                rx.vstack(
                                    rx.text("Collection Mode", size="2", weight="bold", color=rx.color("gray", 10)),
                                    rx.text(PrepareDataState.current_dataset.collect_mode, size="2"),
                                    spacing="1",
                                    width="100%",
                                ),
                                rx.cond(
                                    PrepareDataState.current_dataset.collect_mode == "repeat",
                                    rx.vstack(
                                        rx.text("Repeat Count", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.text(PrepareDataState.current_dataset.repeat_count.to_string(), size="2"),
                                        spacing="1",
                                        width="100%",
                                    ),
                                ),
                                rx.cond(
                                    PrepareDataState.current_dataset.collect_mode == "batch",
                                    rx.vstack(
                                        rx.text("Array Path", size="2", weight="bold", color=rx.color("gray", 10)),
                                        rx.code(PrepareDataState.current_dataset.batch_array_path, font_size="12px"),
                                        spacing="1",
                                        width="100%",
                                    ),
                                ),
                                spacing="3",
                                width="100%",
                            ),
                            width="100%",
                        ),
                        # Actions card
                        rx.card(
                            rx.vstack(
                                rx.heading("Actions", size="4", weight="bold"),
                                rx.divider(),
                                rx.vstack(
                                    rx.button(
                                        rx.cond(
                                            PrepareDataState.is_executing,
                                            rx.hstack(rx.spinner(size="1"), rx.text("Running..."), spacing="2"),
                                            PrepareDataState.wizard_run_label,
                                        ),
                                        on_click=PrepareDataState.run_dataset,  # type: ignore[reportCallIssue]
                                        size="2",
                                        width="100%",
                                        is_disabled=(PrepareDataState.current_dataset.status == "running")
                                        | PrepareDataState.is_executing,
                                    ),
                                    rx.button(
                                        "Edit",
                                        on_click=PrepareDataState.go_to_edit,  # type: ignore[reportCallIssue]
                                        size="2",
                                        variant="soft",
                                        color_scheme="blue",
                                        width="100%",
                                        is_disabled=PrepareDataState.is_executing,
                                    ),
                                    rx.button(
                                        "Clone",
                                        on_click=PrepareDataState.go_to_clone,  # type: ignore[reportCallIssue]
                                        size="2",
                                        variant="soft",
                                        width="100%",
                                        is_disabled=PrepareDataState.is_executing,
                                    ),
                                    rx.alert_dialog.root(
                                        rx.alert_dialog.trigger(
                                            rx.button(
                                                "Delete",
                                                on_click=PrepareDataState.open_delete_confirm,
                                                size="2",
                                                variant="soft",
                                                color_scheme="red",
                                                width="100%",
                                                is_disabled=PrepareDataState.is_executing,
                                            ),
                                        ),
                                        rx.alert_dialog.content(
                                            rx.alert_dialog.title("Delete Dataset"),
                                            rx.alert_dialog.description(
                                                "This will permanently delete the dataset and all collected rows. This action cannot be undone.",
                                            ),
                                            rx.hstack(
                                                rx.alert_dialog.cancel(
                                                    rx.button(
                                                        "Cancel",
                                                        variant="soft",
                                                        color_scheme="gray",
                                                        on_click=PrepareDataState.close_delete_confirm,
                                                    ),
                                                ),
                                                rx.alert_dialog.action(
                                                    rx.button(
                                                        "Delete",
                                                        color_scheme="red",
                                                        on_click=PrepareDataState.delete_dataset(  # type: ignore[reportCallIssue]
                                                            PrepareDataState.current_dataset.dataset_id
                                                        ),
                                                    ),
                                                ),
                                                spacing="3",
                                                justify="end",
                                            ),
                                        ),
                                        open=PrepareDataState.show_delete_confirm,
                                    ),
                                    spacing="2",
                                    width="100%",
                                ),
                                spacing="3",
                                width="100%",
                            ),
                            width="100%",
                        ),
                        rx.cond(
                            PrepareDataState.error_message != "",
                            rx.box(
                                rx.text(
                                    PrepareDataState.error_message,
                                    size="2",
                                    color=rx.color("red", 10),
                                ),
                                width="100%",
                                padding="0.75rem",
                                border=f"1px solid {rx.color('red', 4)}",
                                border_radius="0.5rem",
                                background_color=rx.color("red", 2),
                            ),
                        ),
                        spacing="3",
                        width="100%",
                        align="start",
                    ),
                    width="30%",
                    padding="1.5rem",
                    border_right=f"1px solid {rx.color('gray', 6)}",
                    height="100%",
                    overflow_y="auto",
                ),
                # Right panel: routes, extractors, rows (70%)
                rx.box(
                    rx.vstack(
                        # Routes card
                        rx.card(
                            rx.vstack(
                                rx.heading("Routes", size="4", weight="bold"),
                                rx.divider(),
                                rx.cond(
                                    PrepareDataState.current_dataset.routes.length() > 0,
                                    rx.table.root(
                                        rx.table.header(
                                            rx.table.row(
                                                rx.table.column_header_cell("Method"),
                                                rx.table.column_header_cell("Path"),
                                                rx.table.column_header_cell("Extra Config"),
                                            ),
                                        ),
                                        rx.table.body(
                                            rx.foreach(
                                                PrepareDataState.current_dataset.routes,
                                                lambda route: rx.table.row(
                                                    rx.table.cell(
                                                        rx.badge(route["method"], variant="soft"),
                                                    ),
                                                    rx.table.cell(
                                                        rx.text(route["path"], font_family="monospace", size="2"),
                                                    ),
                                                    rx.table.cell(
                                                        rx.cond(
                                                            (route.get("headers", "") != "")
                                                            | (route.get("body", "") != "")
                                                            | (route.get("timeout_ms", 0) != 0),
                                                            rx.badge("Yes", color_scheme="blue", variant="soft"),
                                                            rx.text("—", size="2", color=rx.color("gray", 10)),
                                                        ),
                                                    ),
                                                ),
                                            ),
                                        ),
                                        width="100%",
                                    ),
                                    rx.text("No routes configured.", size="2", color=rx.color("gray", 10)),
                                ),
                                spacing="2",
                                width="100%",
                            ),
                            width="100%",
                        ),
                        # Extractors card
                        rx.card(
                            rx.vstack(
                                rx.heading("Extractors", size="4", weight="bold"),
                                rx.divider(),
                                rx.cond(
                                    PrepareDataState.current_dataset.extractors.length() > 0,
                                    rx.table.root(
                                        rx.table.header(
                                            rx.table.row(
                                                rx.table.column_header_cell("Column"),
                                                rx.table.column_header_cell("Type"),
                                                rx.table.column_header_cell("Path"),
                                            ),
                                        ),
                                        rx.table.body(
                                            rx.foreach(
                                                PrepareDataState.current_dataset.extractors,
                                                lambda ext: rx.table.row(
                                                    rx.table.cell(ext["column"]),
                                                    rx.table.cell(ext["extractor_type"]),
                                                    rx.table.cell(ext["path"]),
                                                ),
                                            ),
                                        ),
                                        width="100%",
                                    ),
                                    rx.text("No extractors configured.", size="2", color=rx.color("gray", 10)),
                                ),
                                spacing="2",
                                width="100%",
                            ),
                            width="100%",
                        ),
                        # Rows card
                        rx.card(
                            rx.vstack(
                                rx.hstack(
                                    rx.vstack(
                                        rx.heading("Rows", size="4", weight="bold"),
                                        rx.cond(
                                            PrepareDataState.rows_total > 0,
                                            rx.text(
                                                "Showing "
                                                + PrepareDataState.rows_page_start.to_string()
                                                + "-"
                                                + PrepareDataState.rows_page_end.to_string()
                                                + " of "
                                                + PrepareDataState.rows_total.to_string(),
                                                size="2",
                                                color=rx.color("gray", 11),
                                            ),
                                            rx.text(
                                                "0 rows",
                                                size="2",
                                                color=rx.color("gray", 11),
                                            ),
                                        ),
                                        spacing="0",
                                    ),
                                    rx.spacer(),
                                    rx.button(
                                        "Export CSV",
                                        on_click=PrepareDataState.export_rows_csv,  # type: ignore[reportCallIssue]
                                        size="2",
                                        variant="soft",
                                        color_scheme="green",
                                        is_disabled=PrepareDataState.current_rows.length() == 0,
                                    ),
                                    width="100%",
                                    align="center",
                                    spacing="2",
                                ),
                                rx.divider(),
                                rx.cond(
                                    PrepareDataState.current_rows.length() > 0,
                                    rx.table.root(
                                        rx.table.header(
                                            rx.table.row(
                                                rx.foreach(
                                                    PrepareDataState.current_dataset.columns,
                                                    lambda col: rx.table.column_header_cell(col),
                                                ),
                                            ),
                                        ),
                                        rx.table.body(
                                            rx.foreach(
                                                PrepareDataState.current_rows,
                                                lambda row: rx.table.row(
                                                    rx.foreach(
                                                        PrepareDataState.current_dataset.columns,
                                                        lambda col: rx.table.cell(row[col]),
                                                    ),
                                                ),
                                            ),
                                        ),
                                        width="100%",
                                    ),
                                    rx.text(
                                        "No rows collected yet. Execute the dataset to generate data.",
                                        size="2",
                                        color=rx.color("gray", 10),
                                    ),
                                ),
                                # Pagination bar — always visible when rows are loaded
                                rx.cond(
                                    PrepareDataState.rows_total > 0,
                                    rx.hstack(
                                        rx.button(
                                            "← Prev",
                                            on_click=PrepareDataState.prev_rows_page,  # type: ignore[reportCallIssue]
                                            size="1",
                                            variant="soft",
                                            is_disabled=PrepareDataState.rows_page <= 1,
                                        ),
                                        rx.text(
                                            "Page "
                                            + PrepareDataState.rows_page.to_string()
                                            + " of "
                                            + PrepareDataState.rows_total_pages.to_string(),
                                            size="2",
                                            color=rx.color("gray", 11),
                                        ),
                                        rx.button(
                                            "Next →",
                                            on_click=PrepareDataState.next_rows_page,  # type: ignore[reportCallIssue]
                                            size="1",
                                            variant="soft",
                                            is_disabled=PrepareDataState.rows_page >= PrepareDataState.rows_total_pages,
                                        ),
                                        width="100%",
                                        justify="center",
                                        spacing="2",
                                    ),
                                ),
                                spacing="3",
                                width="100%",
                            ),
                            width="100%",
                        ),
                        spacing="3",
                        width="100%",
                        align="start",
                    ),
                    width="70%",
                    padding="1.5rem",
                    height="100%",
                    overflow_y="auto",
                    overflow_x="hidden",
                ),
                width="100%",
                height="calc(100vh - 140px)",
                spacing="0",
            ),
            width="100%",
            height="100vh",
            spacing="0",
            overflow="hidden",
        )
    )
