"""Common components for scheduled runs pages."""

import reflex as rx
from ...shared.utils.formatting import format_date


def scheduled_run_card(scheduled_run: rx.Var) -> rx.Component:
    """Card component for displaying a scheduled run."""
    return rx.link(
        rx.card(
            rx.vstack(
                rx.hstack(
                    rx.vstack(
                        rx.heading(scheduled_run.name, size="4"),
                        rx.text(
                            f"{scheduled_run.kind.upper()} • {scheduled_run.load_profile}",
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                        spacing="1",
                        align="start",
                        width="100%",
                    ),
                    rx.spacer(),
                    rx.cond(
                        scheduled_run.is_active,
                        rx.badge("Active", color_scheme="green", size="1"),
                        rx.badge("Inactive", color_scheme="gray", size="1"),
                    ),
                    width="100%",
                    align="center",
                    spacing="3",
                ),
                rx.divider(),
                rx.hstack(
                    rx.vstack(
                        rx.text("Cron", size="2", weight="bold", color=rx.color("gray", 12)),
                        rx.text(scheduled_run.cron_expression, size="2", font_family="monospace"),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Service", size="2", weight="bold", color=rx.color("gray", 12)),
                        rx.text(
                            scheduled_run.service_iid,
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Last Run", size="2", weight="bold", color=rx.color("gray", 12)),
                        rx.text(
                            rx.cond(
                                scheduled_run.last_run_at != "",
                                format_date(scheduled_run.last_run_at),
                                "Never",
                            ),
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        spacing="1",
                    ),
                    rx.vstack(
                        rx.text("Next Run", size="2", weight="bold", color=rx.color("gray", 12)),
                        rx.text(
                            rx.cond(
                                scheduled_run.next_run_at != "",
                                format_date(scheduled_run.next_run_at),
                                "Not scheduled",
                            ),
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        spacing="1",
                    ),
                    width="100%",
                    spacing="4",
                    align="start",
                ),
                spacing="3",
                width="100%",
            ),
            width="100%",
        ),
        href=f"/scheduled-runs/scheduled-run?sched_id={scheduled_run.scheduled_run_id}",
        underline="none",
        _hover={"opacity": 0.8},
        width="100%",
    )
