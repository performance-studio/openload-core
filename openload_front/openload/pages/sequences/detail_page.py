"""Sequences detail/edit page."""
import reflex as rx
from openload.shared.components import base_page
from openload.states import SequencesState


def run_sequence_modal() -> rx.Component:
    """Modal for running a sequence."""
    return rx.dialog(
        rx.vstack(
            rx.heading("Run Sequence"),
            rx.text("Configure load test parameters and execute this sequence."),
            rx.input(
                placeholder="Test name",
                width="100%",
            ),
            rx.hstack(
                rx.button("Cancel", on_click=SequencesState.close_run_modal),
                rx.button(
                    "Run Sequence",
                    color_scheme="green",
                    on_click=SequencesState.submit_run_sequence,
                ),
                width="100%",
            ),
            width="100%",
            spacing="2",
        ),
        is_open=SequencesState.show_run_modal,
    )


@rx.page(route="/sequences/[sequence_id]", title="Edit Sequence")
def sequences_detail() -> rx.Component:
    """Sequence detail/edit page."""
    return base_page(
        rx.vstack(
            rx.hstack(
                rx.heading("Edit Sequence"),
                rx.spacer(),
                rx.button(
                    "Run",
                    color_scheme="green",
                    on_click=SequencesState.open_run_modal,
                ),
                rx.button(
                    "Delete",
                    color_scheme="red",
                    on_click=lambda: SequencesState.delete_sequence(
                        SequencesState.current_sequence.sequence_id
                    ),
                ),
                rx.link(
                    rx.button("Back", color_scheme="gray"),
                    href="/sequences",
                ),
                width="100%",
                justify="between",
            ),
            rx.cond(
                SequencesState.is_loading,
                rx.center(rx.spinner()),
                rx.vstack(
                    rx.hstack(
                        rx.input(
                            placeholder="Sequence name",
                            value=SequencesState.seq_edit_name,
                            on_change=SequencesState.set_seq_edit_name,
                            width="60%",
                        ),
                        rx.button(
                            "Save",
                            color_scheme="green",
                            on_click=SequencesState.save_sequence,
                        ),
                        width="100%",
                    ),
                    rx.text(
                        f"ID: {SequencesState.current_sequence.sequence_id}",
                        color="gray",
                    ),
                    rx.divider(),
                    rx.hstack(
                        rx.heading(f"Steps ({SequencesState.step_count})"),
                        rx.spacer(),
                        rx.button(
                            "Add Step",
                            color_scheme="green",
                            on_click=lambda: SequencesState.open_step_editor(),
                        ),
                        width="100%",
                        justify="between",
                    ),
                    width="100%",
                    spacing="2",
                ),
            ),
            run_sequence_modal(),
            width="100%",
            spacing="4",
            padding="4",
            on_mount=lambda: SequencesState.on_mount_detail(
                rx.router.page.path.split("/")[-1]
            ),
        ),
    )
