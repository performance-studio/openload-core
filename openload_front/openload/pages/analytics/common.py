import reflex as rx


def stat_cell(label: str, value: str) -> rx.Component:
    """Reusable stat cell component."""
    return rx.vstack(
        rx.text(label, size="2", color=rx.color("gray", 11)),
        rx.text(value, size="4", weight="bold"),
    )


def run_card(run: rx.Var[dict]) -> rx.Component:
    """Individual run card for analytics list."""
    return rx.card(
        rx.link(
            rx.box(
                rx.vstack(
                    rx.hstack(
                        rx.icon("activity", size=20, color=rx.color("accent", 11)),
                        rx.text(run["name"], size="5", weight="bold"),
                        rx.spacer(),
                        rx.cond(
                            run["has_report"],
                            rx.badge("Report", size="2", color_scheme="green"),
                            rx.badge("No Report", size="2", color_scheme="gray"),
                        ),
                        width="100%",
                        align="center",
                    ),
                    rx.divider(),
                    rx.grid(
                        stat_cell("Requests", run["total_requests"]),
                        stat_cell("Failures", run["failures"]),
                        stat_cell("Median", f"{run['median_time']}ms"),
                        stat_cell("Avg", f"{run['avg_time']}ms"),
                        stat_cell("Min", f"{run['min_time']}ms"),
                        stat_cell("Max", f"{run['max_time']}ms"),
                        columns="2",
                        spacing="3",
                        width="100%",
                    ),
                    spacing="4",
                    align="start",
                    width="100%",
                ),
                width="100%",
            ),
            href=f"/analytics/run/?run_id={run['run_id']}",
            underline="none",
            _hover={"text_decoration": "none"},
        ),
        width="100%",
        bg=rx.color("accent", 2, alpha=True),
        border=f"1px solid {rx.color('accent', 5, alpha=True)}",
    )
