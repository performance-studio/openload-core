import reflex as rx

from ...states import LoadTestState


def top_field(
    label: str,
    helper: str,
    field: rx.Component,
) -> rx.Component:
    return rx.vstack(
        rx.text(label, size="3", weight="bold"),
        field,
        rx.text(helper, size="2", color=rx.color("gray", 11)),
        spacing="2",
        align="start",
        width="100%",
    )


def route_item_change(
    route_index: int,
    collection: str,
    item_index: int,
    field: str,
):
    return lambda value: LoadTestState.update_http_route_item(
        route_index,
        collection,
        item_index,
        field,
        value,
    )


def key_value_editor(
    route_index: int,
    collection: str,
    title: str,
    helper: str,
    items: rx.Var[list[dict]],
) -> rx.Component:
    def item_row(item: rx.Var[dict], item_index: int) -> rx.Component:
        return rx.hstack(
            rx.input(
                value=item.key,
                placeholder="key",
                on_change=route_item_change(route_index, collection, item_index, "key"),
            ),
            rx.input(
                value=item.value,
                placeholder="value",
                on_change=route_item_change(route_index, collection, item_index, "value"),
            ),
            rx.icon_button(
                rx.icon("trash-2"),
                size="2",
                variant="soft",
                color_scheme="red",
                on_click=LoadTestState.remove_http_route_item(
                    route_index, collection, item_index
                ),
            ),
            width="100%",
            align="center",
        )

    return rx.vstack(
        rx.hstack(
            rx.vstack(
                rx.text(title, size="3", weight="bold"),
                rx.text(helper, size="2", color=rx.color("gray", 11)),
                spacing="1",
                align="start",
            ),
            rx.spacer(),
            rx.button(
                "Add",
                size="2",
                variant="soft",
                on_click=LoadTestState.add_http_route_item(route_index, collection),
            ),
            width="100%",
            align="center",
        ),
        rx.cond(
            items.length() > 0,
            rx.vstack(
                rx.foreach(items, item_row),
                spacing="2",
                width="100%",
            ),
            rx.box(
                rx.text("No items yet.", size="2", color=rx.color("gray", 10)),
                width="100%",
                padding="0.75rem",
                border=f"1px dashed {rx.color('gray', 6)}",
                border_radius="0.75rem",
            ),
        ),
        spacing="3",
        align="start",
        width="100%",
    )
