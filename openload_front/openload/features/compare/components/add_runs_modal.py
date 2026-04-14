"""Modal for adding more runs to comparison."""

import reflex as rx


def add_runs_modal() -> rx.Component:
    """Modal dialog for selecting additional runs to compare."""
    from ..state import CompareState

    return rx.dialog(
        rx.dialog.content(
            rx.vstack(
                rx.dialog.title("Add Runs to Comparison"),
                rx.divider(),

                # Search input
                rx.input(
                    placeholder="Search runs...",
                    value=CompareState.add_modal_search,
                    on_change=CompareState.set_add_modal_search,
                    width="100%",
                    size="2",
                ),

                # Available runs list
                rx.box(
                    rx.cond(
                        CompareState.available_runs_for_modal,
                        rx.vstack(
                            rx.foreach(
                                CompareState.available_runs_for_modal,
                                lambda run: rx.button(
                                    rx.hstack(
                                        rx.vstack(
                                            rx.text(run["name"], weight="bold", size="2"),
                                            rx.text(
                                                run["created_at"],
                                                size="1",
                                                color=rx.color("gray", 10),
                                            ),
                                            spacing="1",
                                        ),
                                        rx.spacer(),
                                        rx.badge(run["status"], size="1"),
                                        spacing="2",
                                        width="100%",
                                        align="center",
                                    ),
                                    on_click=lambda: CompareState.add_run(run["run_id"]),
                                    width="100%",
                                    justify="start",
                                    variant="surface",
                                ),
                            ),
                            width="100%",
                            spacing="2",
                        ),
                        rx.box(
                            rx.vstack(
                                rx.icon("search", size=32, color=rx.color("gray", 8)),
                                rx.text("No runs found", color=rx.color("gray", 10)),
                                spacing="2",
                                align="center",
                            ),
                            padding="2rem",
                            text_align="center",
                            width="100%",
                        ),
                    ),
                    max_height="25rem",
                    overflow_y="auto",
                    width="100%",
                ),

                rx.divider(),

                # Dialog actions
                rx.hstack(
                    rx.dialog.close(
                        rx.button(
                            "Close",
                            variant="soft",
                        ),
                    ),
                    spacing="3",
                    justify="end",
                    width="100%",
                ),

                spacing="3",
                width="100%",
            ),
            style={"maxWidth": "600px"},
        ),
        is_open=CompareState.add_modal_open,
    )
