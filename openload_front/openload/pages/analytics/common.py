from urllib.parse import quote

import reflex as rx

from ...shared.components.badges import protocol_badge
from ...states.compare_selection_state import CompareSelectionState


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
            (time_var == "") | (time_var is None),
            "—",
            rx.text(rx.Var.create(f"({time_var}).toFixed(2)") + "ms"),
        ),
    )


@rx.memo
def run_card_header(name: str | rx.Var, has_report: bool | rx.Var, kind: str | rx.Var = "http") -> rx.Component:
    """Memoizable header section of run card with name, protocol badge, and report badge."""

    return rx.hstack(
        rx.icon(
            "activity",
            size=20,
            color=rx.color("accent", 11),
        ),
        rx.text(name, size="5", weight="bold"),
        rx.spacer(),
        protocol_badge(kind),
        rx.cond(
            has_report,
            rx.badge("Report", size="2", color_scheme="green"),
            rx.badge("No Report", size="2", color_scheme="gray"),
        ),
        width="100%",
        align="center",
    )


@rx.memo
def run_card_metadata(project_iid: str | rx.Var, service_iid: str | rx.Var) -> rx.Component:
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
            encoded_back_url = quote(back_url, safe="")
            href = f"/analytics/run/?run_id={run['run_id']}&back_url={encoded_back_url}"
        else:
            # For Reflex Var, the value should already be properly formatted from state
            href = f"/analytics/run/?run_id={run['run_id']}&back_url={back_url}"
    else:
        href = f"/analytics/run/?run_id={run['run_id']}"

    return rx.card(
        rx.hstack(
            # Checkbox for comparison selection
            # Bind is_checked to whether this run is in selected_run_ids
            rx.checkbox(
                checked=CompareSelectionState.selected_run_ids.contains(run["run_id"]),
                on_change=lambda _: CompareSelectionState.toggle_run(
                    run["run_id"], run["project_iid"], run["service_iid"]
                ),
            ),
            # Card content
            rx.link(
                rx.box(
                    rx.vstack(
                        run_card_header(
                            name=run["name"],
                            has_report=run["has_report"],
                            kind=run.get("kind", "http"),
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
                        rx.cond(
                            run["created_at"] != "",
                            rx.moment(
                                run["created_at"],
                                format="HH:mm:ss DD MMM YYYY",
                            ),
                            rx.text("—", size="2", color=rx.color("gray", 11)),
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
                flex_grow=1,
            ),
            width="100%",
            align="start",
            spacing="3",
        ),
        width="100%",
        bg=rx.color("accent", 2, alpha=True),
        border=f"1px solid {rx.color('accent', 5, alpha=True)}",
    )
