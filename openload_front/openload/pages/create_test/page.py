import reflex as rx

from ...shared.components import base_page
from ...shared.components.tabs import TabButton
from ...states import LoadTestState
from .composite_tab import composite_tab_bar
from .grpc_tab import grpc_tab
from .http_tab import http_tab
from .websocket_tab import websocket_tab


@rx.page(route="/create-test", title="Create Test", on_load=LoadTestState.on_mount_combined)
def create_test() -> rx.Component:
    return base_page(
        rx.vstack(
            # ── Header row ──────────────────────────────────────────────────
            rx.hstack(
                rx.vstack(
                    rx.heading("Create a Load Test", size="7", weight="bold", align="left"),
                    rx.cond(
                        LoadTestState.is_composite,
                        rx.text(
                            "Editing sub-run: ",
                            LoadTestState.sub_runs[LoadTestState.active_sub_run_index].name,
                            size="2",
                            color=rx.color("gray", 11),
                        ),
                    ),
                    spacing="2",
                    align="start",
                ),
                rx.spacer(),
                # Composite toggle switch — always visible
                rx.hstack(
                    rx.switch(
                        checked=LoadTestState.is_composite,
                        on_change=LoadTestState.toggle_composite_mode,
                        size="1",
                    ),
                    rx.text(
                        "Composite",
                        size="2",
                        weight="medium",
                        color=rx.cond(
                            LoadTestState.is_composite,
                            rx.color("blue", 10),
                            rx.color("gray", 10),
                        ),
                    ),
                    spacing="1",
                    align="center",
                ),
                # Protocol badge or composite badges
                rx.cond(
                    LoadTestState.is_composite,
                    rx.hstack(
                        rx.badge("Composite", size="2", color_scheme="blue"),
                        rx.badge(LoadTestState.sub_run_counter_label, size="2", color_scheme="gray"),
                        spacing="2",
                    ),
                    rx.match(
                        LoadTestState.active_tab,
                        ("http", rx.badge("HTTP", size="2", color_scheme="green")),
                        ("grpc", rx.badge("gRPC", size="2", color_scheme="purple")),
                        ("websocket", rx.badge("WebSocket", size="2", color_scheme="green")),
                    ),
                ),
                width="100%",
                align="center",
            ),
            rx.divider(),
            # ── Test description (collapsed by default) ─────────────────────
            rx.accordion.root(
                rx.accordion.item(
                    header=rx.hstack(
                        rx.icon("file-text", size=16),
                        rx.text("Description", size="3", weight="bold"),
                        rx.spacer(),
                        rx.badge(
                            LoadTestState.test_description_counter,
                            size="1",
                            variant="soft",
                            color_scheme="gray",
                        ),
                        spacing="2",
                        align="center",
                        width="100%",
                    ),
                    content=rx.vstack(
                        rx.text(
                            "Optional notes about this test — shown on the run details page.",
                            size="2",
                            color=rx.color("gray", 10),
                        ),
                        rx.text_area(
                            placeholder="e.g., Smoke test of the checkout flow before the release…",
                            value=LoadTestState.test_description,
                            on_change=LoadTestState.set_test_description,
                            max_length=512,
                            width="100%",
                            min_height="100px",
                        ),
                        spacing="3",
                        width="100%",
                    ),
                    value="test-description",
                ),
                collapsible=True,
                variant="ghost",
                width="100%",
            ),
            # ── Composite info banner (below divider, above tabs) ───────────
            rx.cond(
                LoadTestState.is_composite,
                rx.vstack(
                    rx.callout(
                        text=(
                            "Composite run — edit each sub-run below. "
                            "Click sub-run tabs to switch between them. "
                            "All sub-runs are submitted together when you click Run."
                        ),
                        icon="layers",
                        color_scheme="blue",
                    ),
                    rx.cond(
                        LoadTestState.composite_import_warning != "",
                        rx.callout(
                            text=LoadTestState.composite_import_warning,
                            icon="triangle-alert",
                            color_scheme="amber",
                        ),
                    ),
                    width="100%",
                    spacing="2",
                ),
            ),
            # ── Composite sub-run tab bar + timeline ───────────────────────
            rx.cond(LoadTestState.is_composite, composite_tab_bar()),
            # ── Protocol tabs ──────────────────────────────────────────────
            TabButton(
                tabs=[
                    {"label": "HTTP", "value": "http", "content": http_tab()},
                    {"label": "gRPC", "value": "grpc", "content": grpc_tab()},
                    {"label": "WebSocket", "value": "websocket", "content": websocket_tab()},
                ],
                default_value="http",
                value=LoadTestState.active_tab,
                on_change=LoadTestState.set_active_tab,
            ),
            # ── Composite payload preview ──────────────────────────────────
            rx.cond(
                LoadTestState.is_composite,
                rx.card(
                    rx.vstack(
                        rx.hstack(
                            rx.heading("Composite Payload Preview", size="5"),
                            rx.spacer(),
                            rx.badge(LoadTestState.composite_sub_runs_count_label, size="2", color_scheme="blue"),
                            width="100%",
                            align="center",
                        ),
                        rx.text(
                            "Full composite payload that will be submitted, including all sub-runs and global hooks.",
                            size="3",
                            color=rx.color("gray", 11),
                        ),
                        rx.box(
                            rx.text(
                                LoadTestState.composite_payload_preview,
                                white_space="pre-wrap",
                                font_family="monospace",
                                font_size="12px",
                                bg=rx.color("gray", 2),
                                padding="1rem",
                                border_radius="0.5rem",
                                width="100%",
                                max_height="400px",
                                overflow="auto",
                            ),
                            width="100%",
                        ),
                        spacing="4",
                        width="100%",
                    ),
                    width="100%",
                ),
            ),
            spacing="0",
            width="100%",
            min_height="100vh",
            padding="2rem",
        ),
    )
