"""Sequences list page."""
import reflex as rx
from openload.shared.components import base_page
from openload.states import SequencesState


@rx.page(route="/sequences", title="Test Sequences")
def sequences_list() -> rx.Component:
    """Sequences list page."""
    return base_page(
        rx.vstack(
            rx.hstack(
                rx.heading("Test Sequences"),
                rx.spacer(),
                rx.link(
                    rx.button("Create Sequence", color_scheme="green"),
                    href="/sequences/create",
                ),
                width="100%",
                justify="between",
            ),
            rx.hstack(
                rx.input(
                    placeholder="Search sequences...",
                    value=SequencesState.search_query,
                    on_change=SequencesState.set_search_query,
                    width="60%",
                ),
                rx.button(
                    "Clear",
                    on_click=SequencesState.set_search_query(""),
                ),
                width="100%",
            ),
            rx.cond(
                SequencesState.is_loading,
                rx.center(rx.spinner()),
                rx.cond(
                    SequencesState.filtered_sequences.length() > 0,
                    rx.vstack(
                        rx.foreach(
                            SequencesState.filtered_sequences,
                            lambda seq: rx.card(
                                rx.vstack(
                                    rx.hstack(
                                        rx.vstack(
                                            rx.heading(seq.name),
                                            rx.text(seq.sequence_id, color="gray"),
                                            spacing="1",
                                        ),
                                        rx.spacer(),
                                        rx.link(
                                            rx.button("Edit", color_scheme="blue"),
                                            href=f"/sequences/{seq.sequence_id}",
                                        ),
                                        justify="between",
                                        width="100%",
                                    ),
                                    rx.divider(),
                                    rx.hstack(
                                        rx.badge(
                                            f"{seq.steps.length()} steps",
                                            color_scheme="gray",
                                        ),
                                        rx.text(seq.updated_at, color="gray"),
                                        spacing="2",
                                    ),
                                    width="100%",
                                    spacing="2",
                                ),
                                width="100%",
                            ),
                        ),
                        width="100%",
                        spacing="2",
                    ),
                    rx.center(
                        rx.text("No sequences yet.", color=rx.color("gray", 10))
                    ),
                ),
            ),
            width="100%",
            spacing="4",
            padding="4",
            on_mount=SequencesState.on_mount_list,
        ),
    )
