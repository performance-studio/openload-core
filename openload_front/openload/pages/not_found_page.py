import reflex as rx

from ..shared.components import base_page


@rx.page(route="/404", title="404 - Not Found")
def not_found() -> rx.Component:
    return base_page(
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
            justify="center",
            width="100%",
            min_height="100vh",
        )
    )
