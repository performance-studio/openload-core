import reflex as rx

from ..shared.components import base_page, action_card


@rx.page(route="/", title="OpenLoad")
def index() -> rx.Component:
    return base_page(
        rx.vstack(
            rx.box(
                rx.vstack(
                    rx.hstack(
                        action_card(
                            title="Projects",
                            description="View and manage your load test projects",
                            icon="square-library",
                            href="/projects",
                        ),
                        action_card(
                            title="Create a load test",
                            description="Set up a new load test configuration",
                            icon="test_tube_diagonal",
                            href="/create-test",
                        ),
                        spacing="8",
                        justify="center",
                        align="center",
                        width="100%",
                    ),
                    rx.hstack(
                        action_card(
                            title="Analytics",
                            description="View all load test runs and results",
                            icon="bar-chart-4",
                            href="/analytics",
                        ),
                        action_card(
                            title="Help",
                            description="Documentation and support resources",
                            icon="circle_help",
                            href="https://github.com/anthropics/openload",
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
            width="100%",
            min_height="100vh",
            spacing="0",
            align_items="center",
        )
    )
