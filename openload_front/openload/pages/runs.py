import reflex as rx

from ..components import Sidebar
from ..states import SidebarState, AnalyticsState


def status_badge(status: rx.Var[str]) -> rx.Component:
    """Status badge with color coding."""
    return rx.cond(
        status == "queued",
        rx.badge("Queued", size="2", color_scheme="yellow"),
        rx.cond(
            status == "running",
            rx.badge("Running", size="2", color_scheme="blue"),
            rx.cond(
                status == "completed",
                rx.badge("Completed", size="2", color_scheme="green"),
                rx.badge("Failed", size="2", color_scheme="red"),
            ),
        ),
    )


def run_card(run: rx.Var[dict]) -> rx.Component:
    """Run card with status and config summary."""
    return rx.card(
        rx.link(
            rx.box(
                rx.vstack(
                    rx.hstack(
                        rx.text(run["name"], size="5", weight="bold"),
                        rx.spacer(),
                        status_badge(run["status"]),
                        width="100%",
                        align="center",
                    ),
                    rx.divider(),
                    rx.grid(
                        rx.vstack(
                            rx.text("Target URL", size="2", color=rx.color("gray", 11)),
                            rx.text(
                                rx.cond(
                                    run["target_url"],
                                    run["target_url"],
                                    "N/A",
                                ),
                                size="3",
                                weight="bold",
                                word_break="break-word",
                            ),
                        ),
                        rx.vstack(
                            rx.text("Profile", size="2", color=rx.color("gray", 11)),
                            rx.text(
                                rx.cond(
                                    run["load_profile"],
                                    run["load_profile"],
                                    "N/A",
                                ),
                                size="3",
                                weight="bold",
                            ),
                        ),
                        rx.vstack(
                            rx.text("Workers", size="2", color=rx.color("gray", 11)),
                            rx.text(
                                run["workers"],
                                size="3",
                                weight="bold",
                            ),
                        ),
                        rx.vstack(
                            rx.text("Duration", size="2", color=rx.color("gray", 11)),
                            rx.text(
                                rx.cond(
                                    run["duration_seconds"],
                                    f"{run['duration_seconds']}s",
                                    "N/A",
                                ),
                                size="3",
                                weight="bold",
                            ),
                        ),
                        rx.vstack(
                            rx.text("Requests", size="2", color=rx.color("gray", 11)),
                            rx.text(
                                run["total_requests"],
                                size="3",
                                weight="bold",
                            ),
                        ),
                        rx.vstack(
                            rx.text("Failures", size="2", color=rx.color("gray", 11)),
                            rx.text(
                                run["failures"],
                                size="3",
                                weight="bold",
                            ),
                        ),
                        columns="3",
                        spacing="4",
                        width="100%",
                    ),
                    spacing="4",
                    align="start",
                    width="100%",
                ),
                width="100%",
            ),
            href=f"/analytics/run/?run_id={run['run_id']}",
            underline="none",
            _hover={"text_decoration": "none"},
        ),
        width="100%",
        bg=rx.color("accent", 2, alpha=True),
        border=f"1px solid {rx.color('accent', 5, alpha=True)}",
    )


@rx.page(route="/runs", title="Runs")
def runs() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                rx.box(
                    rx.heading("Active Runs", size="7", weight="bold"),
                    rx.text("Monitor and manage current load tests", size="4", color=rx.color("gray", 11)),
                    rx.divider(),
                    rx.input(
                        placeholder="Search runs...",
                        value=AnalyticsState.search_query,
                        on_change=AnalyticsState.set_search_query,
                        width="100%",
                        size="3",
                    ),
                    rx.spacer(),
                    rx.cond(
                        AnalyticsState.filtered_runs_var,
                        rx.vstack(
                            rx.foreach(
                                AnalyticsState.filtered_runs_var,
                                run_card,
                            ),
                            width="100%",
                        ),
                        rx.text(
                            "No runs found. Create a new test from the dashboard.",
                            size="4",
                            color=rx.color("gray", 11),
                        ),
                    ),
                    spacing="6",
                    width="100%",
                ),
                rx.color_mode.button(position="top-right"),
                width="100%",
                min_height="100vh",
                spacing="0",
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            transition="margin-left 0.3s ease",
            width="100%",
            min_height="100vh",
            padding="2rem",
        ),
        width="100%",
        min_height="100vh",
        on_mount=AnalyticsState.on_mount,
    )
