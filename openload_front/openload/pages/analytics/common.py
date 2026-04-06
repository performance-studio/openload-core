import reflex as rx


def stat_cell(label: str, value: str) -> rx.Component:
    """Reusable stat cell component."""
    return rx.vstack(
        rx.text(label, size="2", color=rx.color("gray", 11)),
        rx.text(value, size="4", weight="bold"),
    )


def format_metric(value: float, decimals: int = 2) -> str:
    """Format a metric value to specified decimals."""
    try:
        if isinstance(value, (int, float)):
            return f"{float(value):.{decimals}f}"
        # For Reflex Vars, try to format them as is
        return f"{value:.{decimals}f}" if hasattr(value, '__float__') else str(value)
    except Exception:
        return str(value)


def run_card(run: rx.Var[dict], back_url=None) -> rx.Component:
    """Individual run card for analytics list.

    Args:
        run: Run data as Reflex Var
        back_url: Optional back URL (already URL-encoded), can be string or Reflex Var
    """
    # Build href with optional back_url parameter (back_url should already be encoded)
    if back_url is not None:
        href = f"/analytics/run/?run_id={run['run_id']}&back_url={back_url}"
    else:
        href = f"/analytics/run/?run_id={run['run_id']}"

    return rx.card(
        rx.link(
            rx.box(
                rx.vstack(
                    rx.hstack(
                        rx.icon(
                            "activity",
                            size=20,
                            color=rx.color("accent", 11),
                        ),
                        rx.text(run["name"], size="5", weight="bold"),
                        rx.spacer(),
                        rx.cond(
                            run["has_report"],
                            rx.badge(
                                "Report",
                                size="2",
                                color_scheme="green",
                            ),
                            rx.badge(
                                "No Report",
                                size="2",
                                color_scheme="gray",
                            ),
                        ),
                        width="100%",
                        align="center",
                    ),
                    # Project and Service links
                    rx.hstack(
                        rx.cond(
                            run["project_iid"] != "",
                            rx.link(
                                rx.text(
                                    run["project_iid"],
                                    size="2",
                                    color=rx.color("blue", 11),
                                ),
                                href=f"/project/{run['project_iid']}",
                            ),
                            rx.box(),
                        ),
                        rx.cond(
                            run["service_iid"] != "",
                            rx.link(
                                rx.text(
                                    run["service_iid"],
                                    size="2",
                                    color=rx.color("blue", 11),
                                ),
                                href=f"/service/{run['project_iid']}/{run['service_iid']}",
                            ),
                            rx.box(),
                        ),
                        spacing="2",
                        align="center",
                    ),
                    rx.divider(),
                    rx.grid(
                        stat_cell(
                            "Requests",
                            rx.cond(
                                run["total_requests"] != "",
                                run["total_requests"],
                                "0",
                            ),
                        ),
                        stat_cell(
                            "Failures",
                            rx.cond(
                                run["failures"] != "",
                                run["failures"],
                                "0",
                            ),
                        ),
                        stat_cell(
                            "Median",
                            f"{run['median_time']:.2f}ms",
                        ),
                        stat_cell(
                            "Avg",
                            f"{run['avg_time']:.2f}ms",
                        ),
                        stat_cell(
                            "Min",
                            f"{run['min_time']:.2f}ms",
                        ),
                        stat_cell(
                            "Max",
                            f"{run['max_time']:.2f}ms",
                        ),
                        columns="2",
                        spacing="3",
                        width="100%",
                    ),
                    rx.text(
                        run["created_at"],
                        size="2",
                        color=rx.color("gray", 11),
                    ),
                    spacing="4",
                    align="start",
                    width="100%",
                ),
                width="100%",
            ),
            href=href,
            underline="none",
            _hover={"text_decoration": "none"},
        ),
        width="100%",
        bg=rx.color("accent", 2, alpha=True),
        border=f"1px solid {rx.color('accent', 5, alpha=True)}",
    )
