import reflex as rx

from ..components import base_page
from ..states import ProjectState


def _project_card(project: rx.Var) -> rx.Component:
    return rx.link(
        rx.box(
            rx.vstack(
                rx.hstack(
                    rx.vstack(
                        rx.text(project["name"], size="4", weight="bold"),
                        rx.badge(project["iid"], variant="soft", color_scheme="gray"),
                        spacing="1",
                        align="start",
                    ),
                    rx.spacer(),
                    rx.icon("square-library", size=20, color=rx.color("accent", 9)),
                    align="start",
                    width="100%",
                ),
                rx.text(
                    rx.cond(
                        project["description"] != "",
                        project["description"],
                        "No description provided.",
                    ),
                    size="2",
                    color=rx.color("gray", 11),
                    style={"overflow": "hidden", "display": "-webkit-box", "WebkitLineClamp": "2", "WebkitBoxOrient": "vertical"},
                ),
                rx.spacer(),
                rx.hstack(
                    rx.icon("layers", size=14, color=rx.color("gray", 10)),
                    rx.text(
                        project["services"].length().to_string() + " service(s)",
                        size="1",
                        color=rx.color("gray", 10),
                    ),
                    spacing="1",
                    align="center",
                ),
                spacing="3",
                align="start",
                height="100%",
            ),
            padding="1.25rem",
            border=f"1px solid {rx.color('gray', 5)}",
            border_radius="0.75rem",
            bg=rx.color("gray", 1),
            width="280px",
            height="160px",
            style={
                "_hover": {
                    "border_color": rx.color("accent", 7),
                    "bg": rx.color("accent", 2),
                },
                "transition": "all 0.15s ease",
            },
        ),
        href="/project/" + project["iid"],
        underline="none",
    )


def _blank_state() -> rx.Component:
    return rx.vstack(
        rx.icon("square-library", size=56, color=rx.color("gray", 8)),
        rx.vstack(
            rx.heading("No projects yet", size="5", weight="bold", color=rx.color("gray", 12)),
            rx.text(
                "Projects help you organise services and load tests.",
                size="3",
                color=rx.color("gray", 11),
                text_align="center",
            ),
            spacing="2",
            align="center",
        ),
        rx.link(
            rx.button(
                rx.icon("plus", size=16),
                "Create Project",
                size="3",
                color_scheme="blue",
            ),
            href="/create-project",
            underline="none",
        ),
        spacing="5",
        align="center",
        justify="center",
        min_height="50vh",
        width="100%",
    )


@rx.page(route="/projects", title="Projects")
def projects() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.box(
                rx.vstack(
                    rx.hstack(
                        rx.vstack(
                            rx.heading("Projects", size="7", weight="bold"),
                            rx.text(
                                "Manage your backend services and load test targets.",
                                size="4",
                                color=rx.color("gray", 11),
                            ),
                            spacing="1",
                            align="start",
                        ),
                        rx.spacer(),
                        rx.cond(
                            ProjectState.projects.length() > 0,
                            rx.link(
                                rx.button(
                                    rx.icon("plus", size=16),
                                    "New Project",
                                    size="2",
                                    variant="soft",
                                ),
                                href="/create-project",
                                underline="none",
                            ),
                        ),
                        width="100%",
                        align="center",
                    ),
                    rx.divider(),
                    rx.cond(
                        ProjectState.projects.length() > 0,
                        rx.flex(
                            rx.foreach(ProjectState.projects, _project_card),
                            spacing="5",
                            width="100%",
                            flex_wrap="wrap",
                            gap="1.25rem",
                        ),
                        _blank_state(),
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
            on_mount=ProjectState.on_mount_list,
        )
    )
