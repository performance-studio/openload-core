"""Composite sub-run tab bar: sub-run tabs + timeline visualization."""

import reflex as rx

from ...states import LoadTestState

KIND_COLORS = {
    "http": "green",
    "websocket": "blue",
    "grpc": "purple",
}
KIND_LABELS = {
    "http": "HTTP",
    "websocket": "WS",
    "grpc": "gRPC",
}


def _sub_run_tab(sr, index: int) -> rx.Component:
    """A single sub-run tab pill showing name, kind, and start offset."""
    is_active = LoadTestState.active_sub_run_index == index
    kind = sr.kind if sr.kind in KIND_COLORS else "http"
    color = KIND_COLORS.get(kind, "green")
    label = KIND_LABELS.get(kind, "HTTP")

    return rx.hstack(
        rx.button(
            rx.hstack(
                rx.badge(label, size="1", color_scheme=color, variant="solid"),
                rx.text(sr.name or f"Sub-run {index + 1}", size="2", weight="medium"),
                rx.text(
                    f"+{sr.start_after_seconds}s",
                    size="1",
                    color=rx.color("gray", 10),
                ),
                spacing="2",
                align="center",
            ),
            size="2",
            variant=rx.cond(is_active, "solid", "soft"),
            color_scheme=color,
            on_click=LoadTestState.set_active_sub_run(index),
            flex="1",
        ),
        rx.cond(
            LoadTestState.sub_runs.length() > 1,
            rx.icon_button(
                rx.icon("x", size=12),
                size="1",
                variant="ghost",
                color_scheme="red",
                on_click=LoadTestState.remove_sub_run(index),
            ),
        ),
        align="center",
        spacing="1",
    )


def _timeline_bar() -> rx.Component:
    """Horizontal timeline showing start_after_seconds for each sub-run."""
    return rx.box(
        rx.cond(
            LoadTestState.sub_runs.length() > 0,
            rx.vstack(
                rx.text("Timeline", size="2", weight="bold", color=rx.color("gray", 11)),
                rx.hstack(
                    rx.foreach(
                        LoadTestState.sub_runs,
                        lambda sr, idx: _timeline_segment(sr, idx),
                    ),
                    spacing="0",
                    width="100%",
                    align="center",
                    overflow="auto",
                ),
                spacing="1",
                width="100%",
            ),
        ),
        padding="0.5rem 0",
        width="100%",
    )


def _timeline_segment(sr, index: int) -> rx.Component:
    """A single segment in the timeline for one sub-run."""
    is_active = LoadTestState.active_sub_run_index == index
    kind = sr.kind if sr.kind in KIND_COLORS else "http"
    color = KIND_COLORS.get(kind, "green")

    # Width based on duration; min 80px
    try:
        dur = max(int(sr.duration_seconds or "60"), 1)
    except (ValueError, TypeError):
        dur = 60
    width_pct = max(dur / 6, 8)  # 60s ≈ 10%, 600s ≈ 100%, min 8%

    # Offset based on start_after_seconds
    try:
        offset = int(sr.start_after_seconds or 0)
    except (ValueError, TypeError):
        offset = 0
    offset_pct = min(offset / 6, 50)  # cap at 50%

    return rx.box(
        rx.tooltip(
            rx.box(
                rx.vstack(
                    rx.text(sr.name or f"Sub-run {index + 1}", size="1", weight="bold", color="white"),
                    rx.text(f"{dur}s", size="1", color="white"),
                    spacing="0",
                    align="center",
                    justify="center",
                ),
                bg=rx.cond(
                    is_active,
                    rx.color(color, 9),
                    rx.color(color, 7),
                ),
                border_radius="0.375rem",
                padding="0.25rem 0.5rem",
                min_width=f"{width_pct}%",
                margin_left=f"{offset_pct}%",
                height="auto",
                cursor="pointer",
                transition="background-color 0.2s",
                _hover={"bg": rx.color(color, 8)},
            ),
            content=f"{sr.name}: +{offset}s offset, {dur}s duration",
        ),
        on_click=LoadTestState.set_active_sub_run(index),
        flex_shrink="0",
        flex_grow="1",
    )


def _sub_run_config_panel() -> rx.Component:
    """Inline editor for the active sub-run's name and start_after_seconds."""
    return rx.cond(
        LoadTestState.sub_runs.length() > 0,
        rx.card(
            rx.vstack(
                rx.text("Sub-Run Settings", size="3", weight="bold"),
                rx.hstack(
                    rx.vstack(
                        rx.text("Name", size="2", color=rx.color("gray", 11)),
                        rx.input(
                            value=LoadTestState.sub_runs[LoadTestState.active_sub_run_index].name,
                            placeholder="e.g. ws-receivers",
                            size="2",
                            on_change=LoadTestState.set_active_sub_run_name,
                            width="200px",
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.vstack(
                        rx.text("Start After (seconds)", size="2", color=rx.color("gray", 11)),
                        rx.input(
                            value=LoadTestState.sub_runs[LoadTestState.active_sub_run_index].start_after_seconds.to(
                                str
                            ),
                            placeholder="0",
                            type="number",
                            min="0",
                            size="2",
                            on_change=LoadTestState.set_active_sub_run_start_after,
                            width="140px",
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.spacer(),
                    rx.badge(
                        KIND_LABELS.get(
                            LoadTestState.sub_runs[LoadTestState.active_sub_run_index].kind,
                            "HTTP",
                        ),
                        size="2",
                        color_scheme=KIND_COLORS.get(
                            LoadTestState.sub_runs[LoadTestState.active_sub_run_index].kind,
                            "green",
                        ),
                    ),
                    spacing="4",
                    align="end",
                    width="100%",
                ),
                spacing="3",
                width="100%",
            ),
            width="100%",
        ),
    )


def composite_tab_bar() -> rx.Component:
    """Full composite editor: sub-run tabs, timeline, and sub-run config panel."""
    return rx.box(
        rx.vstack(
            # --- Sub-run tabs row ---
            rx.hstack(
                rx.text("Sub-Runs:", size="2", weight="bold", color=rx.color("gray", 11)),
                rx.foreach(LoadTestState.sub_runs, _sub_run_tab),
                rx.button(
                    rx.icon("plus", size=14),
                    "Add Sub-Run",
                    size="2",
                    variant="soft",
                    color_scheme="gray",
                    on_click=LoadTestState.add_sub_run,
                ),
                align="center",
                spacing="2",
                wrap="wrap",
                width="100%",
            ),
            # --- Timeline ---
            _timeline_bar(),
            # --- Sub-run config ---
            _sub_run_config_panel(),
            spacing="2",
            width="100%",
            padding="0.75rem",
            bg=rx.color("gray", 2),
            border=f"1px solid {rx.color('gray', 4)}",
            border_radius="0.75rem",
        ),
        width="100%",
    )
