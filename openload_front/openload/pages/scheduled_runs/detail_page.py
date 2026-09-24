"""Scheduled run detail page."""

import reflex as rx

from ...shared.components import base_page
from ...states import CompareSelectionState, ScheduledRunsState
from ..analytics.common import run_card


def _field_skeleton(width: str = "120px") -> rx.Component:
    return rx.skeleton(height="1.25rem", width=width)


def _exec_skeleton_rows() -> rx.Component:
    return rx.vstack(
        rx.skeleton(height="80px", width="100%"),
        rx.skeleton(height="80px", width="100%"),
        rx.skeleton(height="80px", width="100%"),
        rx.skeleton(height="80px", width="100%"),
        rx.skeleton(height="80px", width="100%"),
        spacing="3",
        width="100%",
    )


@rx.page(
    route="/scheduled-runs/scheduled-run", title="Scheduled Run Detail", on_load=ScheduledRunsState.on_mount_detail
)
def scheduled_run_detail() -> rx.Component:
    """Scheduled run detail page."""
    return base_page(
        rx.vstack(
            rx.box(
                rx.vstack(
                    # Back button
                    rx.hstack(
                        rx.link(
                            rx.button(
                                "← Back to Scheduled Runs",
                                variant="soft",
                                size="2",
                            ),
                            href="/scheduled-runs",
                        ),
                        rx.spacer(),
                        width="100%",
                        align="center",
                    ),
                    rx.divider(),
                    # General info card
                    rx.card(
                        rx.vstack(
                            rx.hstack(
                                rx.vstack(
                                    rx.heading("General Information", size="5"),
                                    spacing="1",
                                    align="start",
                                ),
                                rx.spacer(),
                                rx.cond(
                                    ScheduledRunsState.is_loading,
                                    _field_skeleton("60px"),
                                    rx.cond(
                                        ScheduledRunsState.current_scheduled_run.is_active,
                                        rx.badge("Active", color_scheme="green"),
                                        rx.badge("Inactive", color_scheme="gray"),
                                    ),
                                ),
                                width="100%",
                                align="center",
                            ),
                            rx.divider(),
                            rx.grid(
                                rx.vstack(
                                    rx.text("Name", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("160px"),
                                        rx.text(
                                            ScheduledRunsState.current_scheduled_run.name,
                                            size="3",
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                rx.vstack(
                                    rx.text("Kind", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("80px"),
                                        rx.text(
                                            ScheduledRunsState.current_scheduled_run.kind,
                                            size="3",
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                rx.vstack(
                                    rx.text("Load Profile", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("100px"),
                                        rx.text(
                                            ScheduledRunsState.current_scheduled_run.load_profile,
                                            size="3",
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                rx.vstack(
                                    rx.text("Cron Expression", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("90px"),
                                        rx.text(
                                            ScheduledRunsState.current_scheduled_run.cron_expression,
                                            size="3",
                                            font_family="monospace",
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                columns="4",
                                spacing="4",
                                width="100%",
                            ),
                            rx.grid(
                                rx.vstack(
                                    rx.text("Target URL", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("280px"),
                                        rx.text(
                                            ScheduledRunsState.current_scheduled_run.target_url,
                                            size="2",
                                            color=rx.color("gray", 11),
                                            word_break="break-all",
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                columns="1",
                                spacing="4",
                                width="100%",
                            ),
                            rx.grid(
                                rx.vstack(
                                    rx.text("Project", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("80px"),
                                        rx.cond(
                                            ScheduledRunsState.current_scheduled_run.project_iid != "",
                                            rx.link(
                                                ScheduledRunsState.current_scheduled_run.project_iid,
                                                href="/project/" + ScheduledRunsState.current_scheduled_run.project_iid,
                                                size="2",
                                                color=rx.color("blue", 11),
                                            ),
                                            rx.text("—", size="2", color=rx.color("gray", 10)),
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                rx.vstack(
                                    rx.text("Service", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("80px"),
                                        rx.cond(
                                            ScheduledRunsState.current_scheduled_run.service_iid != "",
                                            rx.link(
                                                ScheduledRunsState.current_scheduled_run.service_iid,
                                                href="/service/"
                                                + ScheduledRunsState.current_scheduled_run.project_iid
                                                + "/"
                                                + ScheduledRunsState.current_scheduled_run.service_iid,
                                                size="2",
                                                color=rx.color("blue", 11),
                                            ),
                                            rx.text("—", size="2", color=rx.color("gray", 10)),
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                columns="2",
                                spacing="4",
                                width="100%",
                            ),
                            rx.grid(
                                rx.vstack(
                                    rx.text("Last Run", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("150px"),
                                        rx.cond(
                                            ScheduledRunsState.current_scheduled_run.last_run_at != "",
                                            rx.moment(
                                                ScheduledRunsState.current_scheduled_run.last_run_at,
                                                format="HH:mm:ss DD MMM YYYY",
                                            ),
                                            rx.text("Never", size="2"),
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                rx.vstack(
                                    rx.text("Next Run", size="2", weight="bold"),
                                    rx.cond(
                                        ScheduledRunsState.is_loading,
                                        _field_skeleton("150px"),
                                        rx.cond(
                                            ~ScheduledRunsState.current_scheduled_run.is_active,
                                            rx.text("Test is inactive", size="2"),
                                            rx.cond(
                                                ScheduledRunsState.current_scheduled_run.next_run_at != "",
                                                rx.moment(
                                                    ScheduledRunsState.current_scheduled_run.next_run_at,
                                                    format="HH:mm:ss DD MMM YYYY",
                                                ),
                                                rx.text("Not scheduled", size="2"),
                                            ),
                                        ),
                                    ),
                                    spacing="1",
                                ),
                                columns="2",
                                spacing="4",
                                width="100%",
                            ),
                            spacing="4",
                            width="100%",
                        ),
                        width="100%",
                    ),
                    # Actions card
                    rx.card(
                        rx.vstack(
                            rx.heading("Actions", size="5"),
                            rx.hstack(
                                rx.cond(
                                    ScheduledRunsState.current_scheduled_run_form_editable,
                                    rx.button(
                                        "Edit Job",
                                        on_click=rx.redirect(
                                            "/edit-scheduled-run?sched_id="
                                            + ScheduledRunsState.current_scheduled_run.scheduled_run_id
                                        ),
                                    ),
                                    rx.button(
                                        "Edit Job",
                                        disabled=True,
                                    ),
                                ),
                                rx.button(
                                    rx.cond(
                                        ScheduledRunsState.is_toggling,
                                        rx.hstack(
                                            rx.spinner(size="1"),
                                            rx.text("Working…"),
                                            spacing="2",
                                        ),
                                        rx.cond(
                                            ScheduledRunsState.current_scheduled_run.is_active,
                                            "Disable",
                                            "Enable",
                                        ),
                                    ),
                                    on_click=ScheduledRunsState.toggle_current_scheduled_run,
                                    disabled=ScheduledRunsState.is_toggling,
                                ),
                                rx.alert_dialog.root(
                                    rx.alert_dialog.trigger(
                                        rx.button(
                                            "Delete",
                                            color_scheme="red",
                                            variant="soft",
                                            on_click=ScheduledRunsState.open_delete_confirm,
                                        ),
                                    ),
                                    rx.alert_dialog.content(
                                        rx.alert_dialog.title("Delete Scheduled Run"),
                                        rx.alert_dialog.description(
                                            "Delete ",
                                            rx.text.strong(ScheduledRunsState.current_scheduled_run.name),
                                            "? This will stop all future executions. This action cannot be undone.",
                                        ),
                                        rx.hstack(
                                            rx.alert_dialog.cancel(
                                                rx.button(
                                                    "Cancel",
                                                    variant="soft",
                                                    color_scheme="gray",
                                                    on_click=ScheduledRunsState.close_delete_confirm,
                                                ),
                                            ),
                                            rx.alert_dialog.action(
                                                rx.button(
                                                    "Delete",
                                                    color_scheme="red",
                                                    on_click=ScheduledRunsState.delete_current_scheduled_run,
                                                ),
                                            ),
                                            spacing="3",
                                            justify="end",
                                        ),
                                    ),
                                    open=ScheduledRunsState.show_delete_confirm,
                                ),
                                spacing="3",
                            ),
                            rx.cond(
                                ScheduledRunsState.current_scheduled_run_form_editable,
                                rx.box(),
                                rx.text(
                                    ScheduledRunsState.current_scheduled_run_edit_message,
                                    size="2",
                                    color=rx.color("amber", 11),
                                ),
                            ),
                            spacing="3",
                            width="100%",
                        ),
                        width="100%",
                    ),
                    # Execution history card
                    rx.card(
                        rx.vstack(
                            rx.hstack(
                                rx.heading("Execution History", size="5"),
                                rx.spacer(),
                                rx.hstack(
                                    rx.text("Sort:", size="2", weight="bold"),
                                    rx.select(
                                        [
                                            "Date ↓",
                                            "Date ↑",
                                            "Requests ↓",
                                            "Requests ↑",
                                            "Avg Time ↓",
                                            "Avg Time ↑",
                                            "Status ↓",
                                            "Status ↑",
                                        ],
                                        value=ScheduledRunsState.execution_sort_combined,
                                        on_change=ScheduledRunsState.set_execution_sort_combined,
                                        size="1",
                                    ),
                                    spacing="2",
                                    align="center",
                                ),
                                width="100%",
                                align="center",
                            ),
                            rx.divider(),
                            rx.cond(
                                ScheduledRunsState.is_loading | ScheduledRunsState.is_exec_loading,
                                rx.vstack(
                                    rx.box(
                                        _exec_skeleton_rows(),
                                        max_height="480px",
                                        overflow_y="hidden",
                                        width="100%",
                                    ),
                                    rx.hstack(
                                        rx.skeleton(height="1.5rem", width="60px"),
                                        rx.skeleton(height="1rem", width="40px"),
                                        rx.skeleton(height="1.5rem", width="60px"),
                                        justify="center",
                                        align="center",
                                        spacing="3",
                                        width="100%",
                                        padding_top="0.5rem",
                                    ),
                                    width="100%",
                                    spacing="3",
                                ),
                                rx.cond(
                                    ScheduledRunsState.related_runs.length() > 0,
                                    rx.vstack(
                                        rx.box(
                                            rx.vstack(
                                                rx.foreach(
                                                    ScheduledRunsState.sorted_related_runs,
                                                    lambda run: run_card(
                                                        run=run,
                                                        back_url=ScheduledRunsState.detail_page_back_url_encoded,
                                                    ),
                                                ),
                                                spacing="3",
                                                width="100%",
                                            ),
                                            max_height="480px",
                                            overflow_y="scroll",
                                            width="100%",
                                            padding_right="0.25rem",
                                        ),
                                        rx.hstack(
                                            rx.button(
                                                "← Prev",
                                                on_click=ScheduledRunsState.exec_go_prev,
                                                disabled=~ScheduledRunsState.exec_has_prev,
                                                size="1",
                                                variant="soft",
                                            ),
                                            rx.text(
                                                ScheduledRunsState.exec_page.to_string()
                                                + " / "
                                                + ScheduledRunsState.exec_total_pages.to_string(),
                                                size="2",
                                                color=rx.color("gray", 11),
                                            ),
                                            rx.button(
                                                "Next →",
                                                on_click=ScheduledRunsState.exec_go_next,
                                                disabled=~ScheduledRunsState.exec_has_next,
                                                size="1",
                                                variant="soft",
                                            ),
                                            justify="center",
                                            align="center",
                                            spacing="3",
                                            width="100%",
                                            padding_top="0.5rem",
                                        ),
                                        width="100%",
                                        spacing="3",
                                    ),
                                    rx.center(
                                        rx.text(
                                            "No executions yet.",
                                            size="3",
                                            color=rx.color("gray", 10),
                                        ),
                                        height="200px",
                                    ),
                                ),
                            ),
                            spacing="3",
                            width="100%",
                        ),
                        width="100%",
                    ),
                    spacing="5",
                    width="100%",
                ),
                width="100%",
            ),
            # Floating action buttons
            rx.box(
                rx.vstack(
                    # Select All button
                    rx.cond(
                        ScheduledRunsState.related_runs.length() > 0,
                        rx.button(
                            rx.hstack(
                                rx.icon("layers", size=16),
                                rx.cond(
                                    CompareSelectionState.count >= ScheduledRunsState.related_runs.length(),
                                    rx.text("Deselect All"),
                                    rx.text("Select All"),
                                ),
                                spacing="2",
                            ),
                            on_click=ScheduledRunsState.toggle_select_all,
                            size="2",
                            color_scheme=rx.cond(
                                CompareSelectionState.count >= ScheduledRunsState.related_runs.length(),
                                "red",
                                "gray",
                            ),
                            variant="surface",
                        ),
                        rx.box(),
                    ),
                    # Compare button — only when 2+ runs selected
                    rx.cond(
                        CompareSelectionState.can_compare,
                        rx.button(
                            rx.hstack(
                                rx.icon("git-compare-arrows", size=16),
                                rx.text(f"Compare ({CompareSelectionState.count})"),
                                spacing="2",
                            ),
                            on_click=CompareSelectionState.navigate_to_compare,
                            size="3",
                            color_scheme="blue",
                        ),
                        rx.box(),
                    ),
                    spacing="2",
                    align="end",
                ),
                position="fixed",
                bottom="2rem",
                right="2rem",
                z_index="50",
            ),
            spacing="0",
            width="100%",
            min_height="100vh",
            padding="2rem",
        )
    )
