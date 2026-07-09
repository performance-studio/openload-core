"""Scenario tab bar: [ + Pre ] [ Pre 1 ← → x ] ... [ Main ] ... [ Post 1 ← → x ] [ + Post ]"""

from typing import Any

import reflex as rx

from ...states import LoadTestState


def _scenario_pill(scenario: Any, role: str) -> rx.Component:
    """Single pre or post scenario tab pill with move arrows and delete."""
    is_active = LoadTestState.active_scenario_id == scenario.scenario_id
    is_editing = LoadTestState.editing_scenario_id == scenario.scenario_id

    return rx.hstack(
        rx.icon_button(
            rx.icon("chevron-left", size=12),
            size="1",
            variant="ghost",
            on_click=LoadTestState.move_scenario_left(scenario.scenario_id),
            color_scheme="gray",
        ),
        rx.cond(
            is_editing,
            # Edit mode: input + confirm + cancel
            rx.hstack(
                rx.input(
                    value=LoadTestState.editing_scenario_label,
                    on_change=LoadTestState.set_editing_scenario_label,
                    size="1",
                    width="80px",
                    on_blur=LoadTestState.confirm_rename_scenario,
                ),
                rx.icon_button(
                    rx.icon("check", size=12),
                    size="1",
                    variant="ghost",
                    color_scheme="green",
                    on_click=LoadTestState.confirm_rename_scenario,
                ),
                rx.icon_button(
                    rx.icon("x", size=12),
                    size="1",
                    variant="ghost",
                    color_scheme="red",
                    on_click=LoadTestState.cancel_rename_scenario,
                ),
                spacing="1",
                align="center",
                flex="1",
            ),
            # Display mode: button with double-click to edit
            rx.button(
                scenario.label,
                size="2",
                variant=rx.cond(is_active, "solid", "soft"),
                color_scheme=rx.match(
                    role,
                    ("pre", "orange"),
                    "blue",
                ),
                on_click=LoadTestState.set_active_scenario(scenario.scenario_id),
                on_double_click=LoadTestState.start_rename_scenario(scenario.scenario_id),
                flex="1",
            ),
        ),
        rx.icon_button(
            rx.icon("chevron-right", size=12),
            size="1",
            variant="ghost",
            on_click=LoadTestState.move_scenario_right(scenario.scenario_id),
            color_scheme="gray",
        ),
        rx.icon_button(
            rx.icon("x", size=12),
            size="1",
            variant="ghost",
            color_scheme="red",
            on_click=LoadTestState.delete_scenario(scenario.scenario_id),
        ),
        align="center",
        spacing="1",
        padding_x="0.25rem",
        padding_y="0.25rem",
        border=rx.cond(
            is_active,
            f"1px solid {rx.color('gray', 7)}",
            f"1px solid {rx.color('gray', 4)}",
        ),
        border_radius="0.5rem",
        bg=rx.cond(is_active, rx.color("gray", 3), "transparent"),
    )


def _pre_pill(scenario: Any) -> rx.Component:
    return _scenario_pill(scenario, "pre")


def _post_pill(scenario: Any) -> rx.Component:
    return _scenario_pill(scenario, "post")


def scenarios_tab_bar() -> rx.Component:
    """Full scenario tab bar rendered inside each protocol tab."""
    main_active = LoadTestState.active_is_main
    return rx.box(
        rx.vstack(
            # Scenario row: Pre / Main / Post
            rx.hstack(
                # + Pre button
                rx.button(
                    rx.icon("plus", size=14),
                    "Pre",
                    size="2",
                    variant="soft",
                    color_scheme="orange",
                    on_click=LoadTestState.add_pre_scenario,
                ),
                # Pre scenario pills
                rx.foreach(LoadTestState.pre_scenarios, _pre_pill),
                # Main tab (fixed, never deletable)
                rx.button(
                    "Main",
                    size="2",
                    variant=rx.cond(main_active, "solid", "soft"),
                    color_scheme="green",
                    on_click=LoadTestState.set_active_scenario("main"),
                ),
                # Post scenario pills
                rx.foreach(LoadTestState.post_scenarios, _post_pill),
                # + Post button
                rx.button(
                    rx.icon("plus", size=14),
                    "Post",
                    size="2",
                    variant="soft",
                    color_scheme="blue",
                    on_click=LoadTestState.add_post_scenario,
                ),
                align="center",
                spacing="2",
                wrap="wrap",
                width="100%",
            ),
            # Global hooks row
            rx.hstack(
                rx.text("Global hooks:", size="2", color=rx.color("gray", 11)),
                rx.switch(
                    checked=LoadTestState.global_pre_hook_enabled,
                    on_change=LoadTestState.set_global_pre_hook_enabled,
                    size="1",
                ),
                rx.text(
                    "Pre-Hook",
                    size="2",
                    color=rx.cond(
                        LoadTestState.global_pre_hook_enabled,
                        rx.color("orange", 10),
                        rx.color("gray", 9),
                    ),
                ),
                rx.switch(
                    checked=LoadTestState.global_post_hook_enabled,
                    on_change=LoadTestState.set_global_post_hook_enabled,
                    size="1",
                ),
                rx.text(
                    "Post-Hook",
                    size="2",
                    color=rx.cond(
                        LoadTestState.global_post_hook_enabled,
                        rx.color("blue", 10),
                        rx.color("gray", 9),
                    ),
                ),
                align="center",
                spacing="2",
            ),
            spacing="1",
            width="100%",
            padding="0.75rem",
            bg=rx.color("gray", 2),
            border=f"1px solid {rx.color('gray', 4)}",
            border_radius="0.75rem",
        ),
        width="100%",
    )
