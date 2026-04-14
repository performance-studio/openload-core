"""Global state for run selection in compare feature."""

import reflex as rx


class CompareSelectionState(rx.State):
    """Tracks which runs are selected for comparison across analytics and scheduled pages."""

    selected_run_ids: list[str] = []

    def toggle_run(self, run_id: str) -> None:
        """Add or remove a run from selection."""
        ids = list(self.selected_run_ids)
        if run_id in ids:
            ids.remove(run_id)
        else:
            ids.append(run_id)
        self.selected_run_ids = ids

    def clear_selection(self) -> None:
        """Clear all selections."""
        self.selected_run_ids = []

    def navigate_to_compare(self):
        """Navigate to compare page with selected runs as URL params."""
        if self.selected_run_ids:
            run_ids = ",".join(self.selected_run_ids)
            return rx.redirect(f"/compare?runs={run_ids}")

    @rx.var
    def count(self) -> int:
        """Number of selected runs."""
        return len(self.selected_run_ids)

    @rx.var
    def can_compare(self) -> bool:
        """Whether enough runs are selected to compare (minimum 2)."""
        return self.count >= 2
