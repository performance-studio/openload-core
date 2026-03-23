import reflex as rx

from ..components import Sidebar
from ..states import SidebarState


@rx.page(route="/404", title="404 - Not Found")
def not_found() -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                rx.heading("404", size="9", weight="bold", color="red"),
                rx.text("Page Not Found", size="6", weight="medium"),
                rx.text(
                    "Oops! Looks like you've stumbled into the void.",
                    size="3",
                    color="gray",
                ),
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
            height="100vh",
        ),
        width="100%",
        height="100vh",
    )
