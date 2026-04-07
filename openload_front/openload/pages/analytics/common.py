from datetime import datetime
from urllib.parse import quote, unquote

import reflex as rx


def _format_time_value(value) -> str:
    """Format time value to 2 decimal places (for plain Python values only)."""
    if value is None or value == "":
        return "—"
    try:
        return f"{float(value):.2f}"
    except (ValueError, TypeError):
        return str(value)


def _format_datetime_value(value: str) -> str:
    """Format ISO datetime string to human-readable format (for plain Python values only)."""
    if not value:
        return "—"
    try:
        dt = datetime.fromisoformat(value.replace("Z", "+00:00"))
        return dt.strftime("%H:%M:%S %-d %b %Y").lower()
    except Exception:
        return value


@rx.memo
def stat_cell(label: str, value: str | rx.Var | rx.Component) -> rx.Component:
    """Reusable stat cell component.

    Args:
        label: The label text for the stat
        value: The value to display (string, Var, or Component)
    """
    # Value can be a string, Var, or Component
    if isinstance(value, rx.Component):
        display_value = value
    else:
        display_value = rx.text(value, size="4", weight="bold")

    return rx.vstack(
        rx.text(label, size="2", color=rx.color("gray", 11)),
        display_value,
    )


@rx.memo
def formatted_time_cell(label: str, time_var: rx.Var) -> rx.Component:
    """Stat cell for time values with conditional formatting."""
    return stat_cell(
        label=label,
        value=rx.cond(
            (time_var == "") | (time_var == None),
            "—",
            rx.text(rx.Var.create(f"({time_var}).toFixed(2)") + "ms"),
        ),
    )


@rx.memo
def run_card_header(name: str | rx.Var, has_report: bool | rx.Var) -> rx.Component:
    """Memoizable header section of run card with name and report badge."""
    return rx.hstack(
        rx.icon(
            "activity",
            size=20,
            color=rx.color("accent", 11),
        ),
        rx.text(name, size="5", weight="bold"),
        rx.spacer(),
        rx.cond(
            has_report,
            rx.badge("Report", size="2", color_scheme="green"),
            rx.badge("No Report", size="2", color_scheme="gray"),
        ),
        width="100%",
        align="center",
    )


@rx.memo
def run_card_metadata(
    project_iid: str | rx.Var, service_iid: str | rx.Var
) -> rx.Component:
    """Memoizable project/service links section of run card."""
    return rx.hstack(
        rx.cond(
            project_iid != "",
            rx.link(
                rx.text(
                    project_iid,
                    size="2",
                    color=rx.color("blue", 11),
                ),
                href=f"/project/{project_iid}",
            ),
            rx.box(),
        ),
        rx.cond(
            service_iid != "",
            rx.link(
                rx.text(
                    service_iid,
                    size="2",
                    color=rx.color("blue", 11),
                ),
                href=f"/service/{project_iid}/{service_iid}",
            ),
            rx.box(),
        ),
        spacing="2",
        align="center",
    )


@rx.memo
def run_card_stats_grid(
    total_requests: int | rx.Var,
    failures: int | rx.Var,
    median_time: float | rx.Var,
    avg_time: float | rx.Var,
    min_time: float | rx.Var,
    max_time: float | rx.Var,
) -> rx.Component:
    """Memoizable stats grid section of run card."""
    return rx.grid(
        stat_cell(
            label="Requests",
            value=rx.cond(total_requests != "", total_requests, "0"),
        ),
        stat_cell(
            label="Failures",
            value=rx.cond(failures != "", failures, "0"),
        ),
        stat_cell(
            label="Median",
            value=rx.cond(
                (median_time == "") | (median_time == 0),
                "—ms",
                rx.text(f"{median_time}ms", size="4", weight="bold"),
            ),
        ),
        stat_cell(
            label="Avg",
            value=rx.cond(
                (avg_time == "") | (avg_time == 0),
                "—ms",
                rx.text(f"{avg_time}ms", size="4", weight="bold"),
            ),
        ),
        stat_cell(
            label="Min",
            value=rx.cond(
                (min_time == "") | (min_time == 0),
                "—ms",
                rx.text(f"{min_time}ms", size="4", weight="bold"),
            ),
        ),
        stat_cell(
            label="Max",
            value=rx.cond(
                (max_time == "") | (max_time == 0),
                "—ms",
                rx.text(f"{max_time}ms", size="4", weight="bold"),
            ),
        ),
        columns="2",
        spacing="3",
        width="100%",
    )


def formatted_datetime_text(datetime_var: rx.Var, **kwargs) -> rx.Component:
    """Format a datetime Var to human-readable format using rx.cond."""
    # Since we can't call Python functions on Vars at component build time,
    # we'll display the raw ISO string for now and apply basic formatting
    # This is a limitation of Reflex's compile-time evaluation
    return rx.cond(
        datetime_var != "",
        rx.text(datetime_var, **kwargs),
        rx.text("—", **kwargs),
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


def run_card(run: rx.Var[dict], back_url: str | rx.Var | None = None) -> rx.Component:
    """Individual run card for analytics list.

    Composed of memoized sub-components for better performance.

    Args:
        run: Run data as Reflex Var
        back_url: Optional back URL (will be URL-encoded automatically)
    """
    # Build href with optional back_url parameter
    if back_url is not None:
        # Handle both Reflex Var and string types
        if isinstance(back_url, str):
            encoded_back_url = quote(back_url, safe='')
            href = f"/analytics/run/?run_id={run['run_id']}&back_url={encoded_back_url}"
        else:
            # For Reflex Var, the value should already be properly formatted from state
            href = f"/analytics/run/?run_id={run['run_id']}&back_url={back_url}"
    else:
        href = f"/analytics/run/?run_id={run['run_id']}"

    return rx.card(
        rx.link(
            rx.box(
                rx.vstack(
                    run_card_header(
                        name=run["name"],
                        has_report=run["has_report"],
                    ),
                    run_card_metadata(
                        project_iid=run["project_iid"],
                        service_iid=run["service_iid"],
                    ),
                    rx.divider(),
                    run_card_stats_grid(
                        total_requests=run["total_requests"],
                        failures=run["failures"],
                        median_time=run["median_time"],
                        avg_time=run["avg_time"],
                        min_time=run["min_time"],
                        max_time=run["max_time"],
                    ),
                    rx.text(
                        rx.cond(
                            run["created_at"] != "",
                            run["created_at"],
                            "—",
                        ),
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
