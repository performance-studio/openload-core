import reflex as rx

from ..components import base_page


@rx.page(route="/projects", title="Projects")
def projects() -> rx.Component:
    return base_page(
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
        )
    )
