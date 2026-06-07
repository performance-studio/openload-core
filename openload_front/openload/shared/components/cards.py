import reflex as rx


@rx.memo
def action_card(title: rx.Var[str], description: rx.Var[str], icon: rx.Var[str], href: rx.Var[str]) -> rx.Component:
    return rx.card(
        rx.link(
            rx.box(
                rx.vstack(
                    rx.icon(icon, size=64),
                    rx.text(
                        title,
                        size="8",
                        weight="bold",
                        align="center",
                    ),
                    rx.text(
                        description,
                        size="3",
                        align="center",
                        color=rx.color("gray", 11),
                    ),
                    spacing="4",
                    justify="center",
                    align="center",
                    width="100%",
                ),
                width="100%",
            ),
            href=href,
            underline="none",
            _hover={"text_decoration": "none"},
        ),
        width="100%",
        min_width="280px",
        max_width="350px",
        flex="1",
        bg=rx.color("accent", 2, alpha=True),
        border=f"1px solid {rx.color('accent', 5, alpha=True)}",
        as_child=True,
    )
