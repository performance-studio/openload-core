"""Create dataset wizard page."""

from typing import Any

import reflex as rx

from ...features.prepare_data.state import PrepareDataState
from ...shared.components import base_page
from .route_editor import routes_card, top_field


def step_indicator() -> rx.Component:
    """Show which step user is on."""
    return rx.hstack(
        rx.badge(
            f"Step {PrepareDataState.wizard_step} of 6",
            size="2",
            color_scheme="blue",
        ),
        rx.spacer(),
        rx.hstack(
            rx.foreach(
                [1, 2, 3, 4, 5, 6],
                lambda i: rx.badge(
                    i.to_string(),
                    size="2",
                    color_scheme=rx.cond(
                        i <= PrepareDataState.wizard_step,
                        "blue",
                        "gray",
                    ),
                    variant=rx.cond(
                        i == PrepareDataState.wizard_step,
                        "solid",
                        "soft",
                    ),
                ),
            ),
            spacing="1",
        ),
        width="100%",
        align="center",
    )


def step_1_name_description() -> rx.Component:
    """Step 1: Name and Description."""
    return rx.vstack(
        rx.heading("Dataset Name & Description", size="5"),
        rx.divider(),
        top_field(
            "Dataset Name *",
            "Human-readable name for this dataset.",
            rx.input(
                placeholder="e.g., Test Users, API Tokens",
                value=PrepareDataState.wizard_name,
                on_change=PrepareDataState.set_wizard_name,  # type: ignore[reportCallIssue]
                width="100%",
            ),
        ),
        top_field(
            "Description",
            "Optional notes about what this dataset contains.",
            rx.text_area(
                placeholder="e.g., 100 test user accounts with valid tokens",
                value=PrepareDataState.wizard_description,
                on_change=PrepareDataState.set_wizard_description,  # type: ignore[reportCallIssue]
                width="100%",
                min_height="100px",
            ),
        ),
        spacing="4",
        width="100%",
    )


def _phase_tab(label: str, phase: str) -> rx.Component:
    return rx.button(
        label,
        size="2",
        variant=rx.cond(PrepareDataState.wizard_active_phase == phase, "solid", "soft"),
        color_scheme=rx.cond(PrepareDataState.wizard_active_phase == phase, "blue", "gray"),
        on_click=PrepareDataState.set_wizard_active_phase(phase),  # type: ignore[reportCallIssue]
    )


def step_2_routes() -> rx.Component:
    """Step 2: HTTP Routes (Pre / Main / Post phases)."""
    return rx.vstack(
        rx.heading("Request Routes", size="5"),
        rx.divider(),
        rx.vstack(
            rx.text("Execution phases:", size="2", weight="bold"),
            rx.text(
                "Pre-routes run once before iterations (e.g., obtain a session token). "
                "Main routes run on every iteration — each iteration produces one row. "
                "Post-routes run after each iteration (e.g., cleanup).",
                size="2",
                color=rx.color("gray", 11),
            ),
            spacing="1",
        ),
        rx.hstack(
            _phase_tab("Pre-routes", "pre"),
            _phase_tab("Main routes", "main"),
            _phase_tab("Post-routes", "post"),
            rx.spacer(),
            rx.hstack(
                rx.badge(
                    PrepareDataState.wizard_pre_routes.length().to_string() + " pre",
                    size="1",
                    color_scheme="gray",
                ),
                rx.badge(
                    PrepareDataState.wizard_main_routes.length().to_string() + " main",
                    size="1",
                    color_scheme="blue",
                ),
                rx.badge(
                    PrepareDataState.wizard_post_routes.length().to_string() + " post",
                    size="1",
                    color_scheme="gray",
                ),
                spacing="1",
            ),
            width="100%",
            align="center",
            spacing="2",
        ),
        rx.box(
            rx.match(
                PrepareDataState.wizard_active_phase,
                (
                    "pre",
                    rx.text(
                        "Pre-routes: executed once before iterations to collect session variables (e.g., login, auth token).",
                        size="2",
                        color=rx.color("blue", 10),
                    ),
                ),
                (
                    "post",
                    rx.text(
                        "Post-routes: executed after each iteration for cleanup (e.g., logout, delete temp resources). Errors are ignored.",
                        size="2",
                        color=rx.color("gray", 10),
                    ),
                ),
                rx.text(
                    "Main routes: executed on every iteration. Each iteration produces one row. Use {{varname}} to inject values from pre-routes.",
                    size="2",
                    color=rx.color("blue", 10),
                ),
            ),
            padding="0.5rem 0.75rem",
            border_radius="0.5rem",
            background_color=rx.color("gray", 2),
            width="100%",
        ),
        rx.cond(
            PrepareDataState.wizard_active_phase == "pre",
            routes_card(PrepareDataState.wizard_pre_routes),
            rx.cond(
                PrepareDataState.wizard_active_phase == "post",
                routes_card(PrepareDataState.wizard_post_routes),
                routes_card(PrepareDataState.wizard_main_routes),
            ),
        ),
        rx.box(
            rx.vstack(
                rx.text("Template variables (use in path, headers, body, query params):", size="2", weight="bold"),
                rx.hstack(
                    rx.code("{{uuid}}", font_size="11px"),
                    rx.text("— random UUID", size="1", color=rx.color("gray", 11)),
                    rx.code("{{random_int:1:100}}", font_size="11px"),
                    rx.text("— random integer", size="1", color=rx.color("gray", 11)),
                    rx.code("{{random_string:8}}", font_size="11px"),
                    rx.text("— random alphanumeric", size="1", color=rx.color("gray", 11)),
                    spacing="2",
                    align="center",
                    wrap="wrap",
                ),
                rx.hstack(
                    rx.code("{{timestamp}}", font_size="11px"),
                    rx.text("— Unix timestamp", size="1", color=rx.color("gray", 11)),
                    rx.code("{{random_email}}", font_size="11px"),
                    rx.text("— random email", size="1", color=rx.color("gray", 11)),
                    rx.code("{{varname}}", font_size="11px"),
                    rx.text("— value extracted from a previous route", size="1", color=rx.color("gray", 11)),
                    spacing="2",
                    align="center",
                    wrap="wrap",
                ),
                spacing="2",
                width="100%",
                align="start",
            ),
            padding="0.75rem",
            border=f"1px dashed {rx.color('gray', 6)}",
            border_radius="0.75rem",
            width="100%",
        ),
        spacing="4",
        width="100%",
    )


def step_3_extractors() -> rx.Component:
    """Step 3: Field Extractors."""

    def extractor_row(ext: Any, idx: int) -> rx.Component:
        return rx.hstack(
            rx.input(
                placeholder="Column name (e.g., user_id)",
                value=ext["column"],
                on_change=lambda v: PrepareDataState.update_extractor_field(idx, "column", v),  # type: ignore[reportCallIssue]
                flex="1",
            ),
            rx.select(
                ["jsonpath", "regex"],
                value=ext["extractor_type"],
                on_change=lambda v: PrepareDataState.update_extractor_field(idx, "extractor_type", v),  # type: ignore[reportCallIssue]
                width="120px",
            ),
            rx.input(
                placeholder=rx.cond(
                    ext["extractor_type"] == "jsonpath",
                    "e.g., $.id",
                    "e.g., token=([^&]+)",
                ),
                value=ext["path"],
                on_change=lambda v: PrepareDataState.update_extractor_field(idx, "path", v),  # type: ignore[reportCallIssue]
                flex="2",
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=PrepareDataState.remove_extractor(idx),  # type: ignore[reportCallIssue]
            ),
            width="100%",
            align="center",
            spacing="2",
        )

    return rx.vstack(
        rx.heading("Field Extractors", size="5"),
        rx.divider(),
        rx.text(
            "Define which fields to extract from main-route responses. Each extractor becomes a column.",
            size="2",
            color=rx.color("gray", 11),
        ),
        rx.vstack(
            rx.hstack(
                rx.text("Column Name", size="2", weight="bold", flex="1", color=rx.color("gray", 10)),
                rx.text("Type", size="2", weight="bold", width="120px", color=rx.color("gray", 10)),
                rx.text("Path / Pattern", size="2", weight="bold", flex="2", color=rx.color("gray", 10)),
                rx.box(width="40px"),
                width="100%",
                spacing="2",
            ),
            rx.foreach(
                PrepareDataState.wizard_extractors,
                extractor_row,
            ),
            rx.cond(
                PrepareDataState.wizard_extractors.length() == 0,
                rx.box(
                    rx.text(
                        "No extractors yet. Add at least one to get started.",
                        size="2",
                        color=rx.color("gray", 10),
                    ),
                    width="100%",
                    padding="0.75rem",
                    border=f"1px dashed {rx.color('gray', 6)}",
                    border_radius="0.75rem",
                ),
            ),
            spacing="2",
            width="100%",
        ),
        rx.button(
            "+ Add Extractor",
            on_click=PrepareDataState.add_extractor,  # type: ignore[reportCallIssue]
            size="2",
            variant="soft",
        ),
        spacing="4",
        width="100%",
    )


def step_4_execution_config() -> rx.Component:
    """Step 4: Execution Configuration."""
    return rx.vstack(
        rx.heading("Execution Configuration", size="5"),
        rx.divider(),
        top_field(
            "Collection Mode",
            "Repeat: execute routes N times. Batch: unpack a JSON array from a single response.",
            rx.select(
                ["repeat", "batch"],
                value=PrepareDataState.wizard_collect_mode,
                on_change=PrepareDataState.set_wizard_collect_mode,  # type: ignore[reportCallIssue]
                width="100%",
            ),
        ),
        rx.cond(
            PrepareDataState.wizard_collect_mode == "repeat",
            top_field(
                "Repeat Count *",
                "Number of times to execute the routes (1-1000).",
                rx.input(
                    value=PrepareDataState.wizard_repeat_count.to_string(),
                    type="number",
                    min="1",
                    max="1000",
                    on_change=PrepareDataState.set_wizard_repeat_count,  # type: ignore[reportCallIssue]
                    width="100%",
                ),
            ),
        ),
        rx.cond(
            PrepareDataState.wizard_collect_mode == "batch",
            top_field(
                "Array Path *",
                "JSONPath to the array in the response (e.g., $.users or $.data.items).",
                rx.input(
                    placeholder="e.g., $.users",
                    value=PrepareDataState.wizard_batch_array_path,
                    on_change=PrepareDataState.set_wizard_batch_array_path,  # type: ignore[reportCallIssue]
                    width="100%",
                ),
            ),
        ),
        rx.grid(
            top_field(
                "Scope",
                "Global (available to all), Project, or Service.",
                rx.select(
                    ["global", "project", "service"],
                    value=PrepareDataState.wizard_scope,
                    on_change=PrepareDataState.set_wizard_scope,  # type: ignore[reportCallIssue]
                    width="100%",
                ),
            ),
            top_field(
                "Visibility",
                "Who can see and use this dataset.",
                rx.select(
                    ["owner", "team", "global"],
                    value=PrepareDataState.wizard_visibility,
                    on_change=PrepareDataState.set_wizard_visibility,  # type: ignore[reportCallIssue]
                    width="100%",
                ),
            ),
            columns="2",
            spacing="4",
            width="100%",
        ),
        spacing="4",
        width="100%",
    )


def step_5_preview() -> rx.Component:
    """Step 5: Preview the data."""
    return rx.vstack(
        rx.heading("Preview", size="5"),
        rx.divider(),
        rx.text(
            "Preview what data will be collected before saving. Runs one iteration.",
            size="2",
            color=rx.color("gray", 11),
        ),
        rx.button(
            "Generate Preview",
            on_click=PrepareDataState.generate_preview,  # type: ignore[reportCallIssue]
            size="2",
            is_disabled=PrepareDataState.wizard_preview_loading,
        ),
        rx.cond(
            PrepareDataState.wizard_preview_loading,
            rx.hstack(
                rx.spinner(size="2"),
                rx.text("Generating preview...", color=rx.color("gray", 11)),
                align="center",
                spacing="2",
            ),
        ),
        rx.cond(
            PrepareDataState.wizard_preview_error != "",
            rx.box(
                rx.text(
                    PrepareDataState.wizard_preview_error,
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
        rx.cond(
            (PrepareDataState.wizard_preview_rows.length() > 0) & (PrepareDataState.wizard_preview_error == ""),
            rx.vstack(
                rx.text(
                    PrepareDataState.wizard_preview_rows.length().to_string() + " rows",
                    size="3",
                    weight="bold",
                ),
                rx.table.root(
                    rx.table.header(
                        rx.table.row(
                            rx.table.column_header_cell("Row Data"),
                        ),
                    ),
                    rx.table.body(
                        rx.foreach(
                            PrepareDataState.wizard_preview_rows,
                            lambda row: rx.table.row(
                                rx.table.cell(
                                    rx.code(row.to_string(), font_size="11px"),
                                ),
                            ),
                        ),
                    ),
                    width="100%",
                ),
                spacing="2",
                width="100%",
            ),
        ),
        spacing="3",
        width="100%",
    )


def step_6_confirm() -> rx.Component:
    """Step 6: Confirm and execute."""
    return rx.vstack(
        rx.heading("Confirm & Execute", size="5"),
        rx.divider(),
        rx.text(
            "Review your configuration and click Execute to save and run the collection.",
            size="2",
            color=rx.color("gray", 11),
        ),
        rx.card(
            rx.vstack(
                rx.vstack(
                    rx.text("Name", size="2", weight="bold", color=rx.color("gray", 10)),
                    rx.text(PrepareDataState.wizard_name, size="2"),
                    spacing="1",
                ),
                rx.grid(
                    rx.vstack(
                        rx.text("Mode", size="2", weight="bold", color=rx.color("gray", 10)),
                        rx.text(PrepareDataState.wizard_collect_mode, size="2"),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Routes", size="2", weight="bold", color=rx.color("gray", 10)),
                        rx.text(
                            PrepareDataState.wizard_pre_routes.length().to_string()
                            + " pre / "
                            + PrepareDataState.wizard_main_routes.length().to_string()
                            + " main / "
                            + PrepareDataState.wizard_post_routes.length().to_string()
                            + " post",
                            size="2",
                        ),
                        spacing="1",
                    ),
                    columns="2",
                    spacing="4",
                    width="100%",
                ),
                rx.vstack(
                    rx.text("Extractors", size="2", weight="bold", color=rx.color("gray", 10)),
                    rx.text(PrepareDataState.wizard_extractors.length().to_string() + " extractor(s)", size="2"),
                    spacing="1",
                ),
                rx.cond(
                    PrepareDataState.wizard_collect_mode == "repeat",
                    rx.vstack(
                        rx.text("Repeat Count", size="2", weight="bold", color=rx.color("gray", 10)),
                        rx.text(PrepareDataState.wizard_repeat_count.to_string(), size="2"),
                        spacing="1",
                    ),
                ),
                spacing="2",
                width="100%",
            ),
            width="100%",
        ),
        rx.cond(
            PrepareDataState.wizard_error != "",
            rx.box(
                rx.text(
                    PrepareDataState.wizard_error,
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
        rx.button(
            rx.cond(
                PrepareDataState.wizard_edit_mode,
                rx.cond(PrepareDataState.wizard_save_loading, "Saving...", "Save Changes"),
                rx.cond(PrepareDataState.wizard_save_loading, "Executing...", "Execute & Save"),
            ),
            on_click=PrepareDataState.save_and_execute,  # type: ignore[reportCallIssue]
            size="2",
            is_disabled=PrepareDataState.wizard_save_loading,
        ),
        spacing="3",
        width="100%",
    )


@rx.page(route="/prepare-data/create", on_load=PrepareDataState.wizard_init)
def create_dataset_page() -> rx.Component:
    """6-step wizard for creating or editing a dataset."""
    return base_page(
        rx.vstack(
            # Header
            rx.box(
                rx.vstack(
                    rx.heading(
                        rx.cond(PrepareDataState.wizard_edit_mode, "Edit Dataset", "Create Dataset"),
                        size="7",
                        weight="bold",
                    ),
                    rx.text(
                        rx.cond(
                            PrepareDataState.wizard_edit_mode,
                            "Update your dataset configuration. Changes take effect on next run.",
                            "Configure HTTP requests and field extractors to build a reusable data collection.",
                        ),
                        size="3",
                        color=rx.color("gray", 11),
                    ),
                    spacing="1",
                    align="start",
                ),
                rx.divider(),
                width="100%",
                padding="1.5rem",
            ),
            # Wizard content (scrollable)
            rx.box(
                rx.vstack(
                    step_indicator(),
                    rx.cond(PrepareDataState.wizard_step == 1, step_1_name_description()),
                    rx.cond(PrepareDataState.wizard_step == 2, step_2_routes()),
                    rx.cond(PrepareDataState.wizard_step == 3, step_3_extractors()),
                    rx.cond(PrepareDataState.wizard_step == 4, step_4_execution_config()),
                    rx.cond(PrepareDataState.wizard_step == 5, step_5_preview()),
                    rx.cond(PrepareDataState.wizard_step == 6, step_6_confirm()),
                    spacing="4",
                    width="100%",
                    align="start",
                ),
                width="100%",
                padding="1.5rem",
                overflow_y="auto",
                height="calc(100vh - 210px)",
            ),
            # Navigation bar
            rx.box(
                rx.hstack(
                    rx.cond(
                        PrepareDataState.wizard_step == 1,
                        rx.button(
                            "← Back",
                            on_click=PrepareDataState.wizard_cancel,  # type: ignore[reportCallIssue]
                            size="2",
                            variant="soft",
                        ),
                        rx.button(
                            "← Back",
                            on_click=PrepareDataState.wizard_prev,  # type: ignore[reportCallIssue]
                            size="2",
                            variant="soft",
                        ),
                    ),
                    rx.spacer(),
                    rx.button(
                        "Cancel",
                        on_click=PrepareDataState.wizard_cancel,  # type: ignore[reportCallIssue]
                        size="2",
                        variant="soft",
                        color_scheme="red",
                    ),
                    rx.cond(
                        PrepareDataState.wizard_step < 6,
                        rx.button(
                            "Next →",
                            on_click=PrepareDataState.wizard_next,  # type: ignore[reportCallIssue]
                            size="2",
                            is_disabled=~PrepareDataState.wizard_can_advance,
                        ),
                    ),
                    width="100%",
                    align="center",
                    spacing="3",
                ),
                width="100%",
                padding="1rem 1.5rem",
                border_top=f"1px solid {rx.color('gray', 6)}",
            ),
            width="100%",
            height="100vh",
            spacing="0",
            overflow="hidden",
        )
    )
