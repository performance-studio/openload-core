"""Analytics feature state."""

import reflex as rx

from . import api


class AnalyticsState(rx.State):
    """Analytics feature state."""

    search_query: str = ""
    runs: list[dict] = []

    def on_mount(self):
        """Load runs on mount."""
        self.runs = api.get_runs()

    def set_search_query(self, query: str):
        """Update search query."""
        self.search_query = query

    @rx.var
    def filtered_runs_var(self) -> list[dict]:
        """Filter runs by search query."""
        if not self.search_query:
            return self.runs
        query = self.search_query.lower()
        return [
            r
            for r in self.runs
            if query in str(r["name"]).lower() or query in str(r.get("id", "")).lower()
        ]
