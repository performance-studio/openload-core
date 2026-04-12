import reflex as rx

from ...shared.components import base_page
from ...features.projects.state import ProjectState


def _protocol_badge(protocol: rx.Var) -> rx.Component:
    color = rx.cond(
        protocol == "http",
        "blue",
        rx.cond(protocol == "grpc", "purple", "orange"),
    )
    return rx.badge(protocol.to_string().upper(), color_scheme=color, variant="soft", size="1")


def _service_card(service: rx.Var) -> rx.Component:
    return rx.link(
        rx.box(
            rx.vstack(
                rx.hstack(
                    rx.text(
                        service["name"],
                        size="4",
                        weight="bold",
                        overflow="hidden",
                        white_space="nowrap",
                        text_overflow="ellipsis",
                        width="0",
                        flex_grow="1",
                    ),
                    _protocol_badge(service["protocol"]),
                    align="center",
                    width="100%",
                    gap="2",
                ),
                rx.text(
                    rx.cond(
                        service["description"] != "",
                        service["description"],
                        "No description.",
                    ),
                    size="2",
                    color=rx.color("gray", 11),
                    overflow="hidden",
                    white_space="nowrap",
                    text_overflow="ellipsis",
                    width="100%",
                ),
                spacing="3",
                align="start",
                height="100%",
            ),
            padding="1.25rem",
            border=f"1px solid {rx.color('gray', 5)}",
            border_radius="0.75rem",
            bg=rx.color("gray", 1),
            width="100%",
            height="120px",
            overflow="hidden",
            style={
                "_hover": {
                    "border_color": rx.color("accent", 7),
                    "bg": rx.color("accent", 2),
                },
                "transition": "all 0.15s ease",
            },
        ),
        href=ProjectState.service_url_prefix + service.iid,
        underline="none",
    )


def _services_section() -> rx.Component:
    return rx.vstack(
        rx.hstack(
            rx.heading("Services", size="5", weight="bold"),
            rx.badge(
                ProjectState.project_service_count.to_string(),
                variant="soft",
                color_scheme="gray",
            ),
            rx.spacer(),
            rx.link(
                rx.button(
                    rx.icon("plus", size=14),
                    "Add Service",
                    size="2",
                    variant="soft",
                ),
                href=ProjectState.create_service_url,
                underline="none",
            ),
            width="100%",
            align="center",
        ),
        rx.cond(
            ProjectState.current_services.length() > 0,
            rx.vstack(
                rx.grid(
                    rx.foreach(
                        ProjectState.paginated_services,
                        _service_card,
                    ),
                    width="100%",
                    grid_template_columns="repeat(auto-fill, minmax(280px, 1fr))",
                    gap="1.25rem",
                ),
                rx.box(
                    rx.hstack(
                        rx.button(
                            "← Previous",
                            on_click=(
                                ProjectState.services_prev_page
                            ),
                            is_disabled=(
                                ~ProjectState.services_has_prev
                            ),
                            size="1",
                        ),
                        rx.text(
                            rx.cond(
                                ProjectState.services_total_pages
                                > 0,
                                f"Page "
                                f"{ProjectState.services_page}"
                                f" / "
                                f"{ProjectState.services_total_pages}",
                                "No services",
                            ),
                            size="2",
                        ),
                        rx.button(
                            "Next →",
                            on_click=(
                                ProjectState.services_next_page
                            ),
                            is_disabled=(
                                ~ProjectState.services_has_next
                            ),
                            size="1",
                        ),
                        spacing="2",
                        justify="center",
                    ),
                    position="sticky",
                    bottom="1.5em",
                    z_index="40",
                    padding_y="1rem",
                    width="100%",
                    display="flex",
                    justify_content="center",
                ),
                spacing="5",
                width="100%",
            ),
            rx.box(
                rx.vstack(
                    rx.icon("server", size=36, color=rx.color("gray", 7)),
                    rx.text(
                        "No services yet. Add the first one.",
                        size="3",
                        color=rx.color("gray", 10),
                    ),
                    rx.link(
                        rx.button(
                            rx.icon("plus", size=14),
                            "Add Service",
                            size="2",
                            variant="soft",
                        ),
                        href=ProjectState.create_service_url,
                        underline="none",
                    ),
                    spacing="3",
                    align="center",
                ),
                width="100%",
                padding="2rem",
                border=f"1px dashed {rx.color('gray', 5)}",
                border_radius="0.75rem",
                display="flex",
                justify_content="center",
            ),
        ),
        spacing="4",
        width="100%",
    )


@rx.page(route="/project/[iid]", title="Project")
def project_detail() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.box(
                rx.cond(
                    ProjectState.current_project.iid != "",
                    rx.vstack(
                        # Breadcrumb
                        rx.hstack(
                            rx.link(
                                rx.text("Projects", size="2", color=rx.color("gray", 10)),
                                href="/projects",
                                underline="none",
                            ),
                            rx.icon("chevron-right", size=14, color=rx.color("gray", 9)),
                            rx.text(
                                ProjectState.current_project.name,
                                size="2",
                                color=rx.color("gray", 12),
                            ),
                            spacing="1",
                            align="center",
                        ),
                        rx.divider(),
                        # Project header
                        rx.hstack(
                            rx.vstack(
                                rx.hstack(
                                    rx.icon_button(
                                        rx.icon("settings", size=18),
                                        size="2",
                                        variant="soft",
                                        on_click=ProjectState.open_edit_dialog,
                                    ),
                                    rx.heading(
                                        ProjectState.current_project.name,
                                        size="7",
                                        weight="bold",
                                    ),
                                    spacing="3",
                                    align="center",
                                ),
                                rx.cond(
                                    ProjectState.current_project.description != "",
                                    rx.text(
                                        ProjectState.current_project.description,
                                        size="4",
                                        color=rx.color("gray", 11),
                                        word_break="break-word",
                                    ),
                                ),
                                spacing="2",
                                align="start",
                            ),
                            rx.spacer(),
                            align="start",
                            width="100%",
                        ),
                        rx.divider(),
                        # Services
                        _services_section(),
                        spacing="6",
                        width="100%",
                    ),
                    # Not found / loading
                    rx.vstack(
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
                            rx.text("Loading…", color=rx.color("gray", 10)),
                        ),
                        align="center",
                        min_height="40vh",
                        justify="center",
                    ),
                ),
                width="100%",
            ),
            # Edit project dialog
            rx.dialog.root(
                rx.dialog.content(
                    rx.vstack(
                        rx.dialog.title("Edit Project"),
                        rx.divider(),
                        rx.vstack(
                            rx.vstack(
                                rx.text("Name", size="3", weight="bold"),
                                rx.input(
                                    value=ProjectState.p_edit_name,
                                    on_change=ProjectState.set_p_edit_name,
                                    placeholder="Project name",
                                    size="3",
                                    width="100%",
                                ),
                                spacing="2",
                                width="100%",
                            ),
                            rx.vstack(
                                rx.text("Description", size="3", weight="bold"),
                                rx.text_area(
                                    value=ProjectState.p_edit_description,
                                    on_change=ProjectState.set_p_edit_description,
                                    placeholder="Project description (optional)",
                                    size="3",
                                    width="100%",
                                    rows="3",
                                ),
                                spacing="2",
                                width="100%",
                            ),
                            rx.divider(),
                            rx.hstack(
                                rx.text("Internal ID", size="2", color=rx.color("gray", 11)),
                                rx.code(rx.cond(ProjectState.current_project.id != 0, ProjectState.current_project.id, "—")),
                                width="100%",
                            ),
                            rx.hstack(
                                rx.text("Identifier", size="2", color=rx.color("gray", 11)),
                                rx.cond(
                                    ProjectState.editing_p_iid,
                                    rx.hstack(
                                        rx.input(
                                            value=ProjectState.p_edit_iid,
                                            on_change=ProjectState.set_p_edit_iid,
                                            size="1",
                                            width="100%",
                                        ),
                                        rx.icon_button(
                                            rx.icon("check", size=16),
                                            size="1",
                                            variant="soft",
                                            color_scheme="green",
                                            on_click=ProjectState.close_edit_p_iid,
                                        ),
                                        rx.icon_button(
                                            rx.icon("x", size=16),
                                            size="1",
                                            variant="soft",
                                            color_scheme="red",
                                            on_click=ProjectState.cancel_edit_p_iid,
                                        ),
                                        width="100%",
                                        spacing="1",
                                        align="center",
                                    ),
                                    rx.hstack(
                                        rx.code(ProjectState.p_edit_iid),
                                        rx.icon_button(
                                            rx.icon("pencil", size=14),
                                            size="1",
                                            variant="ghost",
                                            on_click=ProjectState.start_edit_p_iid,
                                        ),
                                        width="100%",
                                        spacing="2",
                                        align="center",
                                    ),
                                ),
                                width="100%",
                            ),
                            rx.hstack(
                                rx.text("Created", size="2", color=rx.color("gray", 11)),
                                rx.moment(
                                    ProjectState.current_project.created_at,
                                    format="HH:mm:ss DD MMM YYYY",
                                ),
                                width="100%",
                            ),
                            rx.divider(),
                            rx.box(
                                rx.button(
                                    "Delete Project",
                                    size="3",
                                    variant="solid",
                                    color_scheme="red",
                                    width="100%",
                                    on_click=ProjectState.open_delete_dialog,
                                ),
                                width="100%",
                            ),
                            spacing="4",
                            width="100%",
                        ),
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
                        rx.hstack(
                            rx.button(
                                "Save",
                                size="3",
                                on_click=ProjectState.submit_edit_project,
                                disabled=ProjectState.is_submitting,
                            ),
                            rx.button(
                                "Cancel",
                                size="3",
                                variant="soft",
                                color_scheme="gray",
                                on_click=ProjectState.close_edit_dialog,
                                disabled=ProjectState.is_submitting,
                            ),
                            spacing="3",
                            justify="end",
                            width="100%",
                        ),
                        spacing="4",
                        width="100%",
                    ),
                    padding="2rem",
                ),
                open=ProjectState.show_edit_dialog,
                on_open_change=ProjectState.close_edit_dialog,
            ),
            # Delete confirmation dialog
            rx.alert_dialog.root(
                rx.alert_dialog.content(
                    rx.vstack(
                        rx.alert_dialog.title("Delete Project"),
                        rx.alert_dialog.description(
                            "This will delete the project and all its services. This action cannot be undone.",
                        ),
                        rx.hstack(
                            rx.alert_dialog.cancel(
                                rx.button("Cancel", variant="soft", color_scheme="gray"),
                            ),
                            rx.alert_dialog.action(
                                rx.button(
                                    "Delete",
                                    size="3",
                                    color_scheme="red",
                                    on_click=ProjectState.confirm_delete_project,
                                    disabled=ProjectState.is_submitting,
                                ),
                            ),
                            spacing="3",
                            justify="end",
                            width="100%",
                        ),
                        spacing="4",
                        width="100%",
                    ),
                    padding="2rem",
                ),
                open=ProjectState.show_delete_dialog,
                on_open_change=ProjectState.close_delete_dialog,
            ),
            width="100%",
            min_height="100vh",
            spacing="0",
            padding="2rem",
            on_mount=ProjectState.on_mount_project_detail,
        )
    )
