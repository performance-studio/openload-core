import reflex as rx

from ...features.projects.state import ProjectState
from ...shared.components import base_page


def _http_urls_section() -> rx.Component:
    def url_item(url: rx.Var) -> rx.Component:
        return rx.box(
            rx.hstack(
                rx.badge(
                    url.method,
                    variant="soft",
                    color_scheme=rx.cond(
                        url.method == "GET",
                        "blue",
                        rx.cond(
                            url.method == "POST",
                            "green",
                            rx.cond(
                                url.method == "DELETE",
                                "red",
                                "purple",
                            ),
                        ),
                    ),
                    size="1",
                ),
                rx.code(url.path, size="2"),
                rx.spacer(),
                rx.text(
                    url.description,
                    size="2",
                    color=rx.color("gray", 11),
                ),
                width="100%",
                align="center",
                spacing="3",
            ),
            padding="1rem",
            border=f"1px solid {rx.color('gray', 5)}",
            border_radius="0.5rem",
            width="100%",
        )

    return rx.vstack(
        rx.heading("HTTP Endpoints", size="4", weight="bold"),
        rx.foreach(ProjectState.current_service.http_urls, url_item),
        spacing="3",
        width="100%",
    )


def _grpc_methods_section() -> rx.Component:
    def method_item(method: rx.Var) -> rx.Component:
        return rx.box(
            rx.vstack(
                rx.hstack(
                    rx.code(method.name, size="2", weight="bold"),
                    rx.spacer(),
                    rx.text(
                        method.description,
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    width="100%",
                    align="center",
                ),
                rx.hstack(
                    rx.vstack(
                        rx.text("Request:", size="1", color=rx.color("gray", 11)),
                        rx.code(
                            method.request_type,
                            size="1",
                            color=rx.color("gray", 12),
                        ),
                        spacing="0",
                    ),
                    rx.vstack(
                        rx.text("Response:", size="1", color=rx.color("gray", 11)),
                        rx.code(
                            method.response_type,
                            size="1",
                            color=rx.color("gray", 12),
                        ),
                        spacing="0",
                    ),
                    spacing="3",
                ),
                width="100%",
                spacing="2",
            ),
            padding="1rem",
            border=f"1px solid {rx.color('gray', 5)}",
            border_radius="0.5rem",
            width="100%",
        )

    return rx.vstack(
        rx.heading("gRPC Methods", size="4", weight="bold"),
        rx.foreach(ProjectState.current_service.grpc_methods, method_item),
        spacing="3",
        width="100%",
    )


@rx.page(route="/service/[project_iid]/[iid]", title="Service")
def service_detail() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.box(
                rx.cond(
                    ProjectState.current_service.iid != "",
                    rx.vstack(
                        # Breadcrumb
                        rx.hstack(
                            rx.link(
                                rx.text("Projects", size="2", color=rx.color("gray", 10)),
                                href="/projects",
                                underline="none",
                            ),
                            rx.icon("chevron-right", size=14, color=rx.color("gray", 9)),
                            rx.link(
                                rx.text(
                                    ProjectState.s_project_iid,
                                    size="2",
                                    color=rx.color("gray", 10),
                                ),
                                href=ProjectState.service_back_url,
                                underline="none",
                            ),
                            rx.icon("chevron-right", size=14, color=rx.color("gray", 9)),
                            rx.text(
                                ProjectState.current_service["name"],
                                size="2",
                                color=rx.color("gray", 12),
                            ),
                            spacing="1",
                            align="center",
                        ),
                        rx.divider(),
                        # Service header
                        rx.hstack(
                            rx.vstack(
                                rx.hstack(
                                    rx.icon_button(
                                        rx.icon("settings", size=18),
                                        size="2",
                                        variant="soft",
                                        on_click=ProjectState.open_service_edit_dialog,
                                    ),
                                    rx.heading(
                                        ProjectState.current_service.name,
                                        size="7",
                                        weight="bold",
                                        overflow="hidden",
                                        white_space="nowrap",
                                        text_overflow="ellipsis",
                                    ),
                                    rx.badge(
                                        ProjectState.current_service.protocol.upper(),
                                        variant="soft",
                                        color_scheme=rx.cond(
                                            ProjectState.current_service.protocol == "http",
                                            "blue",
                                            rx.cond(
                                                ProjectState.current_service.protocol == "grpc",
                                                "purple",
                                                "orange",
                                            ),
                                        ),
                                        flex_shrink="0",
                                    ),
                                    spacing="3",
                                    align="center",
                                    width="100%",
                                    overflow="hidden",
                                ),
                                rx.cond(
                                    ProjectState.current_service.description != "",
                                    rx.text(
                                        ProjectState.current_service.description,
                                        size="4",
                                        color=rx.color("gray", 11),
                                        word_break="break-word",
                                    ),
                                ),
                                spacing="2",
                                align="start",
                                flex="1",
                                min_width="0",
                            ),
                            rx.hstack(
                                rx.link(
                                    rx.button(
                                        "To load testing",
                                        size="2",
                                        variant="soft",
                                        color_scheme="blue",
                                    ),
                                    href=ProjectState.load_test_url,
                                    underline="none",
                                ),
                                rx.link(
                                    rx.button(
                                        "History Runs",
                                        size="2",
                                        variant="soft",
                                        color_scheme="green",
                                    ),
                                    href="/analytics?project_iid="
                                    + ProjectState.current_project.iid
                                    + "&service_iid="
                                    + ProjectState.current_service.iid,
                                    underline="none",
                                ),
                                spacing="2",
                                flex_shrink="0",
                                align="center",
                            ),
                            align="start",
                            width="100%",
                            gap="4",
                        ),
                        rx.divider(),
                        # Sections
                        rx.cond(
                            ProjectState.service_has_http,
                            _http_urls_section(),
                        ),
                        rx.cond(
                            ProjectState.service_has_grpc,
                            _grpc_methods_section(),
                        ),
                        rx.cond(
                            ProjectState.service_has_nothing,
                            rx.vstack(
                                rx.icon("server", size=36, color=rx.color("gray", 7)),
                                rx.text(
                                    "No endpoints or methods defined.",
                                    size="3",
                                    color=rx.color("gray", 10),
                                ),
                                spacing="3",
                                align="center",
                                min_height="30vh",
                                justify="center",
                            ),
                        ),
                        # HTTP Base URL display
                        rx.cond(
                            ProjectState.current_service.http_base_url != "",
                            rx.vstack(
                                rx.heading("HTTP Configuration", size="4", weight="bold"),
                                rx.box(
                                    rx.hstack(
                                        rx.text("Base URL:", size="2", weight="bold"),
                                        rx.code(ProjectState.current_service.http_base_url, size="2"),
                                        width="100%",
                                        align="center",
                                        spacing="3",
                                    ),
                                    padding="1rem",
                                    border=f"1px solid {rx.color('gray', 5)}",
                                    border_radius="0.5rem",
                                    width="100%",
                                ),
                                spacing="3",
                                width="100%",
                            ),
                        ),
                        # gRPC Base URL display
                        rx.cond(
                            ProjectState.current_service.grpc_base_url != "",
                            rx.vstack(
                                rx.heading("gRPC Configuration", size="4", weight="bold"),
                                rx.box(
                                    rx.hstack(
                                        rx.text("Base URL:", size="2", weight="bold"),
                                        rx.code(ProjectState.current_service.grpc_base_url, size="2"),
                                        width="100%",
                                        align="center",
                                        spacing="3",
                                    ),
                                    padding="1rem",
                                    border=f"1px solid {rx.color('gray', 5)}",
                                    border_radius="0.5rem",
                                    width="100%",
                                ),
                                spacing="3",
                                width="100%",
                            ),
                        ),
                        # Edit service dialog
                        rx.dialog.root(
                            rx.dialog.content(
                                rx.vstack(
                                    rx.dialog.title("Edit Service"),
                                    rx.divider(),
                                    rx.vstack(
                                        rx.vstack(
                                            rx.text("Name", size="3", weight="bold"),
                                            rx.input(
                                                value=ProjectState.se_name,
                                                on_change=ProjectState.set_se_name,
                                                placeholder="Service name",
                                                size="3",
                                                width="100%",
                                            ),
                                            spacing="2",
                                            width="100%",
                                        ),
                                        rx.vstack(
                                            rx.text("Description", size="3", weight="bold"),
                                            rx.text_area(
                                                value=ProjectState.se_description,
                                                on_change=ProjectState.set_se_description,
                                                placeholder="Service description (optional)",
                                                size="3",
                                                width="100%",
                                                rows="2",
                                            ),
                                            spacing="2",
                                            width="100%",
                                        ),
                                        rx.vstack(
                                            rx.text("Protocol", size="3", weight="bold"),
                                            rx.select(
                                                ["http", "grpc", "both"],
                                                value=ProjectState.se_protocol,
                                                on_change=ProjectState.set_se_protocol,
                                                size="3",
                                                width="100%",
                                            ),
                                            rx.cond(
                                                ProjectState.se_protocol == "both",
                                                rx.badge("http & grpc", color_scheme="blue", size="1"),
                                            ),
                                            spacing="2",
                                            width="100%",
                                        ),
                                        rx.vstack(
                                            rx.text("HTTP Base URL", size="3", weight="bold"),
                                            rx.input(
                                                value=ProjectState.se_http_base_url,
                                                on_change=ProjectState.set_se_http_base_url,
                                                placeholder="https://api.example.com",
                                                size="3",
                                                width="100%",
                                            ),
                                            spacing="2",
                                            width="100%",
                                        ),
                                        rx.vstack(
                                            rx.text("gRPC Base URL", size="3", weight="bold"),
                                            rx.input(
                                                value=ProjectState.se_grpc_base_url,
                                                on_change=ProjectState.set_se_grpc_base_url,
                                                placeholder="grpc-server:50051",
                                                size="3",
                                                width="100%",
                                            ),
                                            spacing="2",
                                            width="100%",
                                        ),
                                        rx.divider(),
                                        rx.vstack(
                                            rx.hstack(
                                                rx.text("Routes & Methods", size="3", weight="bold"),
                                                rx.spacer(),
                                                rx.button(
                                                    "Edit",
                                                    size="1",
                                                    on_click=ProjectState.open_routes_edit_dialog,
                                                ),
                                                width="100%",
                                                align="center",
                                            ),
                                            spacing="2",
                                            width="100%",
                                        ),
                                        rx.divider(),
                                        rx.hstack(
                                            rx.text("Identifier", size="2", color=rx.color("gray", 11)),
                                            rx.cond(
                                                ProjectState.editing_se_iid,
                                                rx.hstack(
                                                    rx.input(
                                                        value=ProjectState.se_edit_iid,
                                                        on_change=ProjectState.set_se_edit_iid,
                                                        size="1",
                                                        width="100%",
                                                    ),
                                                    rx.icon_button(
                                                        rx.icon("check", size=16),
                                                        size="1",
                                                        variant="soft",
                                                        color_scheme="green",
                                                        on_click=ProjectState.close_edit_se_iid,
                                                    ),
                                                    rx.icon_button(
                                                        rx.icon("x", size=16),
                                                        size="1",
                                                        variant="soft",
                                                        color_scheme="red",
                                                        on_click=ProjectState.cancel_edit_se_iid,
                                                    ),
                                                    width="100%",
                                                    spacing="1",
                                                    align="center",
                                                ),
                                                rx.hstack(
                                                    rx.code(ProjectState.se_edit_iid),
                                                    rx.icon_button(
                                                        rx.icon("pencil", size=14),
                                                        size="1",
                                                        variant="ghost",
                                                        on_click=ProjectState.start_edit_se_iid,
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
                                                ProjectState.current_service.created_at,
                                                format="HH:mm:ss DD MMM YYYY",
                                            ),
                                            width="100%",
                                        ),
                                        rx.divider(),
                                        rx.box(
                                            rx.button(
                                                "Delete Service",
                                                size="3",
                                                variant="solid",
                                                color_scheme="red",
                                                width="100%",
                                                on_click=ProjectState.open_service_delete_dialog,
                                            ),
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
                                                border="1px solid red",
                                                border_radius="0.5rem",
                                                bg="rgba(255, 0, 0, 0.05)",
                                                width="100%",
                                            ),
                                        ),
                                        rx.hstack(
                                            rx.button(
                                                "Save",
                                                size="3",
                                                on_click=ProjectState.submit_service_edit,
                                                disabled=ProjectState.is_submitting,
                                            ),
                                            rx.button(
                                                "Cancel",
                                                size="3",
                                                variant="soft",
                                                color_scheme="gray",
                                                on_click=ProjectState.close_service_edit_dialog,
                                                disabled=ProjectState.is_submitting,
                                            ),
                                            spacing="3",
                                            justify="end",
                                            width="100%",
                                        ),
                                        spacing="4",
                                        width="100%",
                                    ),
                                    spacing="4",
                                    width="100%",
                                ),
                                padding="2rem",
                            ),
                            open=ProjectState.show_service_edit_dialog,
                            on_open_change=ProjectState.close_service_edit_dialog,
                        ),
                        # Delete confirmation dialog
                        rx.alert_dialog.root(
                            rx.alert_dialog.content(
                                rx.vstack(
                                    rx.alert_dialog.title("Delete Service"),
                                    rx.alert_dialog.description(
                                        "This will delete the service and all its configuration. This action cannot be undone.",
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
                                                on_click=ProjectState.confirm_delete_service,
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
                            open=ProjectState.show_service_delete_dialog,
                            on_open_change=ProjectState.close_service_delete_dialog,
                        ),
                        # Routes & Methods edit dialog
                        rx.dialog.root(
                            rx.dialog.content(
                                rx.vstack(
                                    rx.dialog.title("Edit Routes & Methods"),
                                    rx.divider(),
                                    # HTTP endpoints section
                                    rx.vstack(
                                        rx.hstack(
                                            rx.vstack(
                                                rx.text("HTTP Endpoints", size="3", weight="bold"),
                                                spacing="1",
                                                align="start",
                                            ),
                                            rx.spacer(),
                                            rx.button(
                                                rx.icon("plus", size=14),
                                                "Add URL",
                                                size="2",
                                                variant="soft",
                                                on_click=ProjectState.add_http_url_edit,
                                            ),
                                            width="100%",
                                            align="center",
                                        ),
                                        rx.cond(
                                            ProjectState.re_http_urls.length() > 0,
                                            rx.vstack(
                                                rx.foreach(
                                                    ProjectState.re_http_urls,
                                                    lambda url, idx: rx.hstack(
                                                        rx.select(
                                                            [
                                                                "GET",
                                                                "POST",
                                                                "PUT",
                                                                "DELETE",
                                                                "PATCH",
                                                                "HEAD",
                                                                "OPTIONS",
                                                            ],
                                                            value=url.method,
                                                            on_change=lambda v: ProjectState.update_http_url_edit(
                                                                idx, "method", v
                                                            ),
                                                            size="2",
                                                            width="100px",
                                                        ),
                                                        rx.input(
                                                            placeholder="/api/endpoint",
                                                            value=url.path,
                                                            on_change=lambda v: ProjectState.update_http_url_edit(
                                                                idx, "path", v
                                                            ),
                                                            size="2",
                                                            width="100%",
                                                        ),
                                                        rx.input(
                                                            placeholder="optional description",
                                                            value=url.description,
                                                            on_change=lambda v: ProjectState.update_http_url_edit(
                                                                idx, "description", v
                                                            ),
                                                            size="2",
                                                            width="100%",
                                                        ),
                                                        rx.icon_button(
                                                            rx.icon("trash-2"),
                                                            size="2",
                                                            variant="soft",
                                                            color_scheme="red",
                                                            on_click=lambda: ProjectState.remove_http_url_edit(idx),
                                                        ),
                                                        width="100%",
                                                        spacing="2",
                                                        align="center",
                                                    ),
                                                ),
                                                spacing="2",
                                                width="100%",
                                            ),
                                            rx.box(
                                                rx.text("No URLs added yet.", size="2", color=rx.color("gray", 10)),
                                                width="100%",
                                                padding="0.75rem",
                                                border=f"1px dashed {rx.color('gray', 6)}",
                                                border_radius="0.75rem",
                                            ),
                                        ),
                                        spacing="3",
                                        width="100%",
                                    ),
                                    # gRPC methods section
                                    rx.vstack(
                                        rx.hstack(
                                            rx.vstack(
                                                rx.text("gRPC Methods", size="3", weight="bold"),
                                                spacing="1",
                                                align="start",
                                            ),
                                            rx.spacer(),
                                            rx.button(
                                                rx.icon("plus", size=14),
                                                "Add Method",
                                                size="2",
                                                variant="soft",
                                                on_click=ProjectState.add_grpc_method_edit,
                                            ),
                                            width="100%",
                                            align="center",
                                        ),
                                        rx.cond(
                                            ProjectState.re_grpc_methods.length() > 0,
                                            rx.vstack(
                                                rx.foreach(
                                                    ProjectState.re_grpc_methods,
                                                    lambda method, idx: rx.hstack(
                                                        rx.input(
                                                            placeholder="e.g. GetUser",
                                                            value=method.name,
                                                            on_change=lambda v: ProjectState.update_grpc_method_edit(
                                                                idx, "name", v
                                                            ),
                                                            size="2",
                                                            width="150px",
                                                        ),
                                                        rx.input(
                                                            placeholder="Request type",
                                                            value=method.request_type,
                                                            on_change=lambda v: ProjectState.update_grpc_method_edit(
                                                                idx, "request_type", v
                                                            ),
                                                            size="2",
                                                            width="100%",
                                                        ),
                                                        rx.input(
                                                            placeholder="Response type",
                                                            value=method.response_type,
                                                            on_change=lambda v: ProjectState.update_grpc_method_edit(
                                                                idx, "response_type", v
                                                            ),
                                                            size="2",
                                                            width="100%",
                                                        ),
                                                        rx.input(
                                                            placeholder="optional description",
                                                            value=method.description,
                                                            on_change=lambda v: ProjectState.update_grpc_method_edit(
                                                                idx, "description", v
                                                            ),
                                                            size="2",
                                                            width="100%",
                                                        ),
                                                        rx.icon_button(
                                                            rx.icon("trash-2"),
                                                            size="2",
                                                            variant="soft",
                                                            color_scheme="red",
                                                            on_click=lambda: ProjectState.remove_grpc_method_edit(idx),
                                                        ),
                                                        width="100%",
                                                        spacing="2",
                                                        align="center",
                                                    ),
                                                ),
                                                spacing="2",
                                                width="100%",
                                            ),
                                            rx.box(
                                                rx.text("No methods added yet.", size="2", color=rx.color("gray", 10)),
                                                width="100%",
                                                padding="0.75rem",
                                                border=f"1px dashed {rx.color('gray', 6)}",
                                                border_radius="0.75rem",
                                            ),
                                        ),
                                        spacing="3",
                                        width="100%",
                                    ),
                                    # Error message
                                    rx.cond(
                                        ProjectState.error_message != "",
                                        rx.box(
                                            rx.text(
                                                ProjectState.error_message,
                                                size="2",
                                                color="red",
                                            ),
                                            padding="1rem",
                                            border="1px solid red",
                                            border_radius="0.5rem",
                                            bg="rgba(255, 0, 0, 0.05)",
                                            width="100%",
                                        ),
                                    ),
                                    # Action buttons
                                    rx.hstack(
                                        rx.button(
                                            rx.cond(
                                                ProjectState.is_submitting,
                                                rx.spinner(size="2"),
                                                rx.icon("save", size=16),
                                            ),
                                            rx.cond(
                                                ProjectState.is_submitting,
                                                "Saving…",
                                                "Save Changes",
                                            ),
                                            size="3",
                                            on_click=ProjectState.submit_routes_edit,
                                            disabled=ProjectState.is_submitting,
                                        ),
                                        rx.button(
                                            "Cancel",
                                            size="3",
                                            variant="soft",
                                            color_scheme="gray",
                                            on_click=ProjectState.close_routes_edit_dialog,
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
                                max_width="700px",
                            ),
                            open=ProjectState.show_routes_edit_dialog,
                            on_open_change=ProjectState.close_routes_edit_dialog,
                        ),
                        spacing="6",
                        width="100%",
                    ),
                    # Error/loading state (FALSE component of main cond)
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
                                border="1px solid red",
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
            width="100%",
            min_height="100vh",
            spacing="0",
            padding="2rem",
            on_mount=ProjectState.on_mount_service_detail,
        )
    )
