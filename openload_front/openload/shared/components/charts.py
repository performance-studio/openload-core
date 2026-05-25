import reflex as rx


def _chart_unavailable(label: str) -> rx.Component:
    return rx.box(
        rx.text(
            label,
            size="2",
            color=rx.color("gray", 10),
        ),
        display="flex",
        align_items="center",
        justify_content="center",
        width="100%",
        height="120px",
        border="1px dashed",
        border_color=rx.color("gray", 6),
        border_radius="var(--radius-2)",
    )


def performance_chart() -> rx.Component:
    return _chart_unavailable("Performance chart temporarily unavailable")


def analytics_chart() -> rx.Component:
    return performance_chart()


def response_time_chart() -> rx.Component:
    return _chart_unavailable("Response time chart temporarily unavailable")
