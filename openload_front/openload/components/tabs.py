from typing import Any

import reflex as rx


def TabContent(content: rx.Component, value: str) -> rx.Component:
    return rx.tabs.content(
        content,
        value=value,
    )


def TabButton(
    tabs: list[dict[str, Any]],
    default_value: str = "tab1",
    value: str | None = None,
    on_change: Any = None,
) -> rx.Component:
    triggers = [
        rx.tabs.trigger(tab["label"], value=tab["value"])
        for tab in tabs
    ]
    content_panels = [
        rx.tabs.content(tab["content"], value=tab["value"])
        for tab in tabs
    ]

    return rx.tabs.root(
        rx.tabs.list(*triggers),
        *content_panels,
        default_value=default_value,
        value=value,
        on_change=on_change,
        orientation="horizontal",
        width="100%",
    )
