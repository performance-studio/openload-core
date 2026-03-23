import reflex as rx

from ..components import Sidebar
from ..states import SidebarState


@rx.page(route="/projects", title="Projects")
def projects() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                rx.heading("Projects", size="7", weight="bold"),
                rx.text("Projects page coming soon!", size="4"),
                rx.link(
                    rx.button("Go Home", size="3"),
                    href="/",
                ),
                spacing="5",
                align="center",
                min_height="60vh",
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            transition="margin-left 0.3s ease",
            width="100%",
            padding="4",
        ),
        width="100%",
        height="100vh",
    )
