import reflex as rx


@rx.memo
def main_title(text: str) -> rx.Component:
    return rx.text(
        text,
        size="8",
        weight="bold",
        align="center",
    )


@rx.memo
def main_description(text: str) -> rx.Component:
    return rx.text(
        text,
        size="3",
        align="center",
        color=rx.color("gray", 11),
    )
