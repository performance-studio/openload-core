import reflex as rx

from ..service import get_runs


class AnalyticsState(rx.State):
    search_query: str = ""
    runs: list[dict] = []

    def on_mount(self):
        self.runs = get_runs()

    def set_search_query(self, query: str):
        self.search_query = query

    @rx.var
    def filtered_runs_var(self) -> list[dict]:
        if not self.search_query:
            return self.runs
        query = self.search_query.lower()
        return [
            r
            for r in self.runs
            if query in str(r["name"]).lower() or query in str(r.get("id", "")).lower()
        ]
