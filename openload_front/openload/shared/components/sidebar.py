import reflex as rx

from ...states import SidebarState


def sidebar_item(text: str, icon: str, href: str) -> rx.Component:
    return rx.link(
        rx.hstack(
            rx.icon(icon),
            rx.text(text, size="4"),
            width="100%",
            padding_x="0.5rem",
            padding_y="0.75rem",
            align="center",
            style={
                "_hover": {
                    "bg": rx.color("accent", 4),
                    "color": rx.color("accent", 11),
                },
                "border-radius": "0.5em",
            },
        ),
        href=href,
        underline="none",
        weight="medium",
        width="100%",
    )


def sidebar_items() -> rx.Component:
    return rx.vstack(
        sidebar_item("Dashboard", "layout-dashboard", "/"),
        sidebar_item("Projects", "square-library", "/projects"),
        sidebar_item("Analytics", "bar-chart-4", "/analytics"),
        sidebar_item("Compare", "git-compare-arrows", "/compare"),
        sidebar_item("Scheduled Runs", "calendar-clock", "/scheduled-runs"),
        sidebar_item("Create Test", "test_tube_diagonal", "/create-test"),
        sidebar_item("Prepare Data", "database", "/prepare-data"),
        spacing="1",
        width="100%",
    )


def Sidebar() -> rx.Component:
    return rx.box(
        rx.vstack(
            rx.hstack(
                rx.icon_button(
                    rx.cond(
                        SidebarState.sidebar_open,
                        rx.icon("panel-left-close"),
                        rx.icon("menu"),
                    ),
                    size="3",
                    on_click=SidebarState.toggle_sidebar,
                ),
                rx.cond(
                    SidebarState.sidebar_open,
                    rx.vstack(
                        rx.link(
                            rx.text("openload", size="3", weight="bold"),
                            href="/",
                            underline="none",
                            _hover={"text_decoration": "none"},
                        ),
                        width="100%",
                    ),
                ),
                rx.cond(
                    SidebarState.sidebar_open,
                    rx.spacer(),
                ),
                padding_x="0.5rem",
                align="center",
                width="100%",
            ),
            rx.vstack(
                rx.cond(
                    SidebarState.sidebar_open,
                    sidebar_items(),
                ),
                rx.spacer(),
                rx.cond(
                    SidebarState.sidebar_open,
                    sidebar_item("Help & Support", "life-buoy", "/#"),
                ),
                width="100%",
                spacing="5",
                flex_grow="1",
            ),
            position="fixed",
            left="0px",
            top="0px",
            z_index="5",
            padding_x="1em",
            padding_y="1.5em",
            bg=rx.color("accent", 3),
            align="start",
            height="100vh",
            width=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            transition="width 0.3s ease",
        ),
    )
