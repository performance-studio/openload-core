"""Composite sub-run tab bar: sub-run tabs + timeline + config panel."""

import reflex as rx

from ...states import LoadTestState

# ── Shared helpers ──────────────────────────────────────────────────────────────


def _kind_badge(kind_var, size: str = "1") -> rx.Component:
    """Render a protocol badge from a kind Var using rx.cond."""
    return rx.cond(
        kind_var == "websocket",
        rx.badge("WS", size=size, color_scheme="blue", variant="solid"),
        rx.cond(
            kind_var == "grpc",
            rx.badge("gRPC", size=size, color_scheme="purple", variant="solid"),
            rx.badge("HTTP", size=size, color_scheme="green", variant="solid"),
        ),
    )


def _kind_color(kind_var):
    """Return a reactive color scheme string for a protocol kind Var."""
    return rx.cond(
        kind_var == "websocket",
        "blue",
        rx.cond(kind_var == "grpc", "purple", "green"),
    )


# ── Sub-run tabs ────────────────────────────────────────────────────────────────


def _sub_run_tab(sr, index: int) -> rx.Component:
    """A single sub-run tab pill with kind badge, name, offset, and remove button."""
    is_active = LoadTestState.active_sub_run_index == index
    color = _kind_color(sr.kind)

    return rx.hstack(
        rx.button(
            rx.hstack(
                _kind_badge(sr.kind),
                rx.cond(
                    sr.name != "",
                    rx.text(sr.name, size="2", weight="medium"),
                    rx.text(f"Sub-run {index + 1}", size="2", weight="medium"),
                ),
                rx.cond(
                    sr.start_after_seconds > 0,
                    rx.text("+" + sr.start_after_seconds.to(str) + "s", size="1", color=rx.color("gray", 10)),
                ),
                spacing="2",
                align="center",
            ),
            size="2",
            variant=rx.cond(is_active, "solid", "outline"),
            color_scheme=color,
            on_click=LoadTestState.set_active_sub_run(index),
            flex="1",
            border_radius="0.5rem",
            box_shadow=rx.cond(
                is_active,
                f"0 1px 3px {rx.color(color, 5)}",
                "none",
            ),
        ),
        rx.cond(
            LoadTestState.sub_runs.length() > 1,
            rx.hstack(
                rx.icon_button(
                    rx.icon("chevron-left", size=12),
                    size="1",
                    variant="ghost",
                    color_scheme="gray",
                    disabled=index == 0,
                    on_click=LoadTestState.move_sub_run(index, -1),
                    border_radius="0.375rem",
                    title="Move left",
                ),
                rx.icon_button(
                    rx.icon("chevron-right", size=12),
                    size="1",
                    variant="ghost",
                    color_scheme="gray",
                    disabled=index == (LoadTestState.sub_runs.length() - 1),
                    on_click=LoadTestState.move_sub_run(index, 1),
                    border_radius="0.375rem",
                    title="Move right",
                ),
                rx.icon_button(
                    rx.icon("x", size=12),
                    size="1",
                    variant="ghost",
                    color_scheme="red",
                    on_click=LoadTestState.remove_sub_run(index),
                    border_radius="0.375rem",
                    title="Remove sub-run",
                ),
                spacing="1",
                align="center",
            ),
        ),
        align="center",
        spacing="1",
    )


# ── Timeline ────────────────────────────────────────────────────────────────────


def _timeline_segment(seg, _idx: int) -> rx.Component:
    """Render one timeline segment from pre-computed plain dict."""
    is_active = LoadTestState.active_sub_run_index == seg["index"]
    color = _kind_color(seg["kind"])
    name = seg["name"]
    dur = seg["duration"]
    offset = seg["offset"]
    width_pct = seg["width_pct"]
    margin_pct = seg["offset_pct"]

    return rx.box(
        rx.tooltip(
            rx.box(
                rx.vstack(
                    rx.text(name, size="1", weight="bold", color="white", text_align="center"),
                    rx.text(f"{dur}s", size="1", color=rx.color("white", 10), text_align="center"),
                    spacing="0",
                    align="center",
                    justify="center",
                    width="100%",
                ),
                bg=rx.cond(is_active, rx.color(color, 9), rx.color(color, 7)),
                border_radius="0.375rem",
                padding="0.4rem 0.75rem",
                min_width=f"{width_pct}%",
                margin_left=f"{margin_pct}%",
                cursor="pointer",
                transition="background-color 0.2s, transform 0.15s",
                _hover={"bg": rx.color(color, 8), "transform": "scale(1.02)"},
                border=rx.cond(
                    is_active,
                    f"2px solid {rx.color(color, 11)}",
                    "2px solid transparent",
                ),
            ),
            content=f"{name}: +{offset}s offset, {dur}s duration",
        ),
        on_click=LoadTestState.set_active_sub_run(seg["index"]),
        flex_shrink="0",
    )


def _timeline_bar() -> rx.Component:
    """Horizontal timeline with visual axis markers."""
    return rx.cond(
        LoadTestState.sub_runs.length() > 0,
        rx.box(
            rx.vstack(
                # Label row
                rx.hstack(
                    rx.icon("clock", size=14, color=rx.color("gray", 10)),
                    rx.text("Timeline", size="2", weight="bold", color=rx.color("gray", 11)),
                    spacing="1",
                    align="center",
                ),
                # Segment bar
                rx.box(
                    rx.hstack(
                        rx.foreach(LoadTestState.timeline_segments, _timeline_segment),
                        spacing="0",
                        width="100%",
                        align="center",
                    ),
                    bg=rx.color("gray", 3),
                    border_radius="0.5rem",
                    padding="0.35rem",
                    width="100%",
                    overflow="auto",
                ),
                # Time markers row
                rx.cond(
                    LoadTestState.timeline_segments.length() > 0,
                    rx.hstack(
                        rx.text("0s", size="1", color=rx.color("gray", 9)),
                        rx.spacer(),
                        rx.text("→", size="1", color=rx.color("gray", 9)),
                    ),
                ),
                spacing="1",
                width="100%",
            ),
            padding_y="0.5rem",
            width="100%",
        ),
    )


# ── Active sub-run config panel ─────────────────────────────────────────────────


def _sub_run_config_panel() -> rx.Component:
    """Inline editor for the active sub-run's name, start offset, and kind."""
    return rx.cond(
        LoadTestState.sub_runs.length() > 0,
        rx.box(
            rx.vstack(
                # Section header
                rx.hstack(
                    rx.icon("sliders-horizontal", size=14, color=rx.color("gray", 10)),
                    rx.text("Active Sub-Run", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.spacer(),
                    _kind_badge(
                        LoadTestState.sub_runs[LoadTestState.active_sub_run_index].kind,
                        size="2",
                    ),
                    spacing="2",
                    align="center",
                    width="100%",
                ),
                # Editable fields
                rx.hstack(
                    rx.vstack(
                        rx.text("Name", size="1", weight="medium", color=rx.color("gray", 10)),
                        rx.input(
                            value=LoadTestState.sub_runs[LoadTestState.active_sub_run_index].name,
                            placeholder="e.g. ws-receivers",
                            size="2",
                            on_change=LoadTestState.set_active_sub_run_name,
                            width="220px",
                            border_radius="0.375rem",
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.vstack(
                        rx.text("Start after", size="1", weight="medium", color=rx.color("gray", 10)),
                        rx.hstack(
                            rx.input(
                                value=LoadTestState.sub_runs[LoadTestState.active_sub_run_index].start_after_seconds.to(
                                    str
                                ),
                                placeholder="0",
                                type="number",
                                min="0",
                                size="2",
                                on_change=LoadTestState.set_active_sub_run_start_after,
                                width="100px",
                                border_radius="0.375rem",
                            ),
                            rx.text("seconds", size="1", color=rx.color("gray", 9)),
                            spacing="1",
                            align="center",
                        ),
                        spacing="1",
                        align="start",
                    ),
                    rx.spacer(),
                    spacing="4",
                    align="end",
                    width="100%",
                ),
                spacing="3",
                width="100%",
            ),
            padding="0.75rem",
            bg=rx.color("gray", 2),
            border=f"1px solid {rx.color('gray', 5)}",
            border_radius="0.5rem",
            width="100%",
        ),
    )


# ── Main composite tab bar ──────────────────────────────────────────────────────


def composite_tab_bar() -> rx.Component:
    """Full composite editor card: sub-run tabs, timeline, config panel."""
    return rx.card(
        rx.vstack(
            # ── Section: Sub-Run Tabs ───────────────────────────────────────
            rx.vstack(
                rx.hstack(
                    rx.icon("layers", size=14, color=rx.color("gray", 10)),
                    rx.text("Sub-Runs", size="2", weight="bold", color=rx.color("gray", 11)),
                    rx.spacer(),
                    rx.button(
                        rx.icon("plus", size=14),
                        "Add Sub-Run",
                        size="2",
                        variant="soft",
                        color_scheme="gray",
                        on_click=LoadTestState.add_sub_run,
                        border_radius="0.5rem",
                    ),
                    spacing="2",
                    align="center",
                    width="100%",
                ),
                rx.hstack(
                    rx.foreach(LoadTestState.sub_runs, _sub_run_tab),
                    spacing="2",
                    wrap="wrap",
                    width="100%",
                ),
                width="100%",
            ),
            rx.divider(),
            # ── Section: Timeline ───────────────────────────────────────────
            _timeline_bar(),
            rx.divider(),
            # ── Section: Active Sub-Run Config ──────────────────────────────
            _sub_run_config_panel(),
            spacing="0",
            width="100%",
        ),
        width="100%",
    )
