import reflex as rx

from ..components import Sidebar, action_card
from ..states import SidebarState


@rx.page(route="/", title="OpenLoad")
def index() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                rx.box(
                    rx.vstack(
                        rx.hstack(
                            action_card(
                                "Projects",
                                "View and manage your load test projects",
                                "square-library",
                                "/projects",
                            ),
                            action_card(
                                "Create a load test",
                                "Set up a new load test configuration",
                                "test_tube_diagonal",
                                "/create-test",
                            ),
                            spacing="8",
                            justify="center",
                            align="center",
                            width="100%",
                        ),
                        rx.hstack(
                            action_card(
                                "Runs",
                                "View all load test runs and results",
                                "list",
                                "/runs",
                            ),
                            action_card(
                                "Help",
                                "Documentation and support resources",
                                "circle_help",
                                "https://github.com/anthropics/openload",
                            ),
                            spacing="8",
                            justify="center",
                            align="center",
                            width="100%",
                        ),
                        spacing="8",
                        justify="center",
                        align="center",
                        width="100%",
                    ),
                    width="100%",
                    flex_grow="1",
                    display="flex",
                    justify_content="center",
                    align_items="center",
                ),
                rx.color_mode.button(position="top-right"),
                width="100%",
                min_height="100vh",
                spacing="4",
                align_items="center",
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            transition="margin-left 0.3s ease",
            width="100%",
            min_height="100vh",
        ),
        width="100%",
        min_height="100vh",
    )
