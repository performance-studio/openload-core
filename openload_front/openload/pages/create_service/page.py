import reflex as rx

from ...shared.components import base_page
from ...shared.constants.filters import HTTPMethod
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


def _http_url_editor() -> rx.Component:
    def url_row(url: rx.Var[dict], idx: int) -> rx.Component:
        return rx.hstack(
            rx.select(
                HTTPMethod.all(),
                value=url.method,
                on_change=lambda v: ProjectState.update_http_url(idx, "method", v),
                size="2",
                width="100px",
            ),
            rx.input(
                placeholder="/api/endpoint",
                value=url.path,
                on_change=lambda v: ProjectState.update_http_url(idx, "path", v),
                size="2",
                width="100%",
            ),
            rx.input(
                placeholder="optional description",
                value=url.description,
                on_change=lambda v: ProjectState.update_http_url(idx, "description", v),
                size="2",
                width="100%",
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=lambda: ProjectState.remove_http_url(idx),
            ),
            width="100%",
            spacing="2",
            align="center",
        )

    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.text("HTTP Endpoints", size="3", weight="bold"),
                rx.text(
                    "Define the HTTP routes/endpoints this service exposes.",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                spacing="1",
                align="start",
            ),
            rx.spacer(),
            rx.button(
                rx.icon("plus", size=14),
                "Add URL",
                size="2",
                variant="soft",
                on_click=ProjectState.add_http_url,
            ),
            width="100%",
            align="center",
        ),
        rx.cond(
            ProjectState.s_http_urls.length() > 0,
            rx.vstack(
                rx.foreach(ProjectState.s_http_urls, url_row),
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
    )


def _grpc_method_editor() -> rx.Component:
    def method_row(method: rx.Var[dict], idx: int) -> rx.Component:
        return rx.hstack(
            rx.input(
                placeholder="e.g. GetUser",
                value=method.name,
                on_change=lambda v: ProjectState.update_grpc_method(idx, "name", v),
                size="2",
                width="150px",
            ),
            rx.input(
                placeholder="Request type",
                value=method.request_type,
                on_change=lambda v: ProjectState.update_grpc_method(idx, "request_type", v),
                size="2",
                width="100%",
            ),
            rx.input(
                placeholder="Response type",
                value=method.response_type,
                on_change=lambda v: ProjectState.update_grpc_method(idx, "response_type", v),
                size="2",
                width="100%",
            ),
            rx.input(
                placeholder="optional description",
                value=method.description,
                on_change=lambda v: ProjectState.update_grpc_method(idx, "description", v),
                size="2",
                width="100%",
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=lambda: ProjectState.remove_grpc_method(idx),
            ),
            width="100%",
            spacing="2",
            align="center",
        )

    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.text("gRPC Methods", size="3", weight="bold"),
                rx.text(
                    "Define the gRPC service methods.",
                    size="2",
                    color=rx.color("gray", 11),
                ),
                spacing="1",
                align="start",
            ),
            rx.spacer(),
            rx.button(
                rx.icon("plus", size=14),
                "Add Method",
                size="2",
                variant="soft",
                on_click=ProjectState.add_grpc_method,
            ),
            width="100%",
            align="center",
        ),
        rx.cond(
            ProjectState.s_grpc_methods.length() > 0,
            rx.vstack(
                rx.foreach(ProjectState.s_grpc_methods, method_row),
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
    )


@rx.page(route="/create-service/[project_iid]", title="Create Service")
def create_service() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.box(
                rx.vstack(
                    # Header
                    rx.hstack(
                        rx.link(
                            rx.icon("arrow-left", size=18),
                            href=rx.cond(
                                ProjectState.s_project_iid != "",
                                ProjectState.service_back_url,
                                "/projects",
                            ),
                            color=rx.color("gray", 11),
                        ),
                        rx.vstack(
                            rx.heading("Create a Service", size="7", weight="bold"),
                            rx.text(
                                "Define a backend service and its API endpoints.",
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
                            "Service Name *",
                            "Human-readable name for the service.",
                            rx.input(
                                placeholder="e.g. User Service",
                                value=ProjectState.s_name,
                                on_change=ProjectState.set_s_name,
                                size="3",
                                width="100%",
                            ),
                        ),
                        _field(
                            "Identifier (IID) *",
                            "Unique slug within the project.",
                            rx.input(
                                placeholder="e.g. user-service",
                                value=ProjectState.s_iid,
                                on_change=ProjectState.set_s_iid,
                                size="3",
                                width="100%",
                            ),
                        ),
                        _field(
                            "Description",
                            "Brief description of the service.",
                            rx.text_area(
                                placeholder="e.g. Handles user authentication and profile management",
                                value=ProjectState.s_description,
                                on_change=ProjectState.set_s_description,
                                size="3",
                                width="100%",
                                rows="2",
                            ),
                        ),
                        _field(
                            "Protocol *",
                            "Choose the communication protocol(s).",
                            rx.select(
                                ["http", "grpc", "both"],
                                value=ProjectState.s_protocol,
                                on_change=ProjectState.set_s_protocol,
                                size="3",
                                width="100%",
                            ),
                        ),
                        # HTTP section
                        rx.cond(
                            ProjectState.show_http_section,
                            rx.vstack(
                                _field(
                                    "HTTP Base URL",
                                    "e.g. https://api.example.com (without trailing slash)",
                                    rx.input(
                                        placeholder="https://api.example.com",
                                        value=ProjectState.s_http_base_url,
                                        on_change=ProjectState.set_s_http_base_url,
                                        size="3",
                                        width="100%",
                                    ),
                                ),
                                _http_url_editor(),
                                spacing="6",
                                width="100%",
                            ),
                        ),
                        # gRPC section
                        rx.cond(
                            ProjectState.show_grpc_section,
                            rx.vstack(
                                _field(
                                    "gRPC Base URL",
                                    "e.g. grpc-server:50051 (host:port)",
                                    rx.input(
                                        placeholder="grpc-server:50051",
                                        value=ProjectState.s_grpc_base_url,
                                        on_change=ProjectState.set_s_grpc_base_url,
                                        size="3",
                                        width="100%",
                                    ),
                                ),
                                _grpc_method_editor(),
                                spacing="6",
                                width="100%",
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
                                    "Create Service",
                                ),
                                size="3",
                                on_click=ProjectState.submit_service,
                                disabled=ProjectState.is_submitting,
                            ),
                            rx.link(
                                rx.button("Cancel", size="3", variant="soft", color_scheme="gray"),
                                href=rx.cond(
                                    ProjectState.s_project_iid != "",
                                    ProjectState.service_back_url,
                                    "/projects",
                                ),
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
            on_mount=ProjectState.on_mount_create_service,
        )
    )
