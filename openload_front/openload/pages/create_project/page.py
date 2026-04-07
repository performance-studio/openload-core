import reflex as rx

from ...shared.components import base_page
from ...features.projects.state import ProjectState


def _field(label: str, helper: str, component: rx.Component) -> rx.Component:
    return rx.vstack(
        rx.text(label, size="3", weight="bold"),
        component,
        rx.text(helper, size="2", color=rx.color("gray", 11)),
        spacing="2",
        align="start",
        width="100%",
    )


@rx.page(route="/create-project", title="Create Project")
def create_project() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.box(
                rx.vstack(
                    # Header
                    rx.hstack(
                        rx.link(
                            rx.icon("arrow-left", size=18),
                            href="/projects",
                            color=rx.color("gray", 11),
                        ),
                        rx.vstack(
                            rx.heading("Create a Project", size="7", weight="bold"),
                            rx.text(
                                "Projects group your backend services for load testing.",
                                size="4",
                                color=rx.color("gray", 11),
                            ),
                            spacing="1",
                            align="start",
                        ),
                        spacing="4",
                        align="center",
                        width="100%",
                    ),
                    rx.divider(),
                    # Form
                    rx.vstack(
                        _field(
                            "Project Name *",
                            "Human-readable name for the project.",
                            rx.input(
                                placeholder="e.g. My Backend API",
                                value=ProjectState.p_name,
                                on_change=ProjectState.set_p_name,
                                size="3",
                                width="100%",
                            ),
                        ),
                        _field(
                            "Identifier (IID) *",
                            "Unique slug used in URLs — lowercase letters, digits and hyphens only.",
                            rx.input(
                                placeholder="e.g. my-backend-api",
                                value=ProjectState.p_iid,
                                on_change=ProjectState.set_p_iid,
                                size="3",
                                width="100%",
                            ),
                        ),
                        _field(
                            "Description",
                            "Short description of what this project covers (optional).",
                            rx.text_area(
                                placeholder="e.g. REST API for the payments service",
                                value=ProjectState.p_description,
                                on_change=ProjectState.set_p_description,
                                size="3",
                                width="100%",
                                rows="3",
                            ),
                        ),
                        # Error
                        rx.cond(
                            ProjectState.error_message != "",
                            rx.box(
                                rx.text(
                                    ProjectState.error_message,
                                    size="2",
                                    color="red",
                                ),
                                padding="1rem",
                                border=f"1px solid red",
                                border_radius="0.5rem",
                                bg="rgba(255, 0, 0, 0.05)",
                                width="100%",
                            ),
                        ),
                        # Actions
                        rx.hstack(
                            rx.button(
                                rx.cond(
                                    ProjectState.is_submitting,
                                    rx.spinner(size="2"),
                                    rx.icon("plus", size=16),
                                ),
                                rx.cond(
                                    ProjectState.is_submitting,
                                    "Creating…",
                                    "Create Project",
                                ),
                                size="3",
                                on_click=ProjectState.submit_project,
                                disabled=ProjectState.is_submitting,
                            ),
                            rx.link(
                                rx.button("Cancel", size="3", variant="soft", color_scheme="gray"),
                                href="/projects",
                                underline="none",
                            ),
                            spacing="3",
                        ),
                        spacing="6",
                        width="100%",
                        max_width="560px",
                    ),
                    spacing="6",
                    width="100%",
                ),
                width="100%",
                max_width="1380px",
            ),
            width="100%",
            min_height="100vh",
            spacing="0",
            padding="2rem",
        )
    )
