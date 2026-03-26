import reflex as rx

from ..components import Sidebar
from ..states import SidebarState


def base_page(page: rx.Component) -> rx.Component:
    return rx.hstack(
        Sidebar(),
        rx.box(
            rx.vstack(
                page,
                rx.color_mode.button(position="top-right"),
                width="100%",
                min_height="100vh",
                spacing="0",
            ),
            margin_left=rx.cond(SidebarState.sidebar_open, "16em", "4.5em"),
            margin_right="1em",
            transition="margin-left 0.3s ease",
            width="100%",
            min_height="100vh",
        ),
        width="100%",
        min_height="100vh",
    )
