import reflex as rx


class SidebarState(rx.State):
    sidebar_open: bool = True

    def toggle_sidebar(self) -> None:
        self.sidebar_open = not self.sidebar_open
