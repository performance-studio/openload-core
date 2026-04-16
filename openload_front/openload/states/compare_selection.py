"""Global state for run selection in compare feature."""

import reflex as rx


class CompareSelectionState(rx.State):
    """Tracks which runs are selected for comparison across analytics and scheduled pages."""

    selected_run_ids: list[str] = []
    compare_project_iid: str = ""
    compare_service_iid: str = ""

    def toggle_run(self, run_id: str, project_iid: str = "", service_iid: str = "") -> None:
        """Add or remove a run from selection, with project/service validation."""
        ids = list(self.selected_run_ids)

        if run_id in ids:
            # Removing a run
            ids.remove(run_id)
            # If no runs left, clear project/service filters
            if not ids:
                self.compare_project_iid = ""
                self.compare_service_iid = ""
        else:
            # Adding a run - validate project/service match
            if ids and (project_iid != self.compare_project_iid or service_iid != self.compare_service_iid):
                # Show toast error for mismatched project/service
                yield rx.toast.error("Can only compare runs from the same project and service")
                return

            # First run sets the project/service filter
            if not ids and project_iid and service_iid:
                self.compare_project_iid = project_iid
                self.compare_service_iid = service_iid

            ids.append(run_id)

        self.selected_run_ids = ids

    def clear_selection(self) -> None:
        """Clear all selections."""
        self.selected_run_ids = []
        self.compare_project_iid = ""
        self.compare_service_iid = ""

    def toggle_select_all(self, all_runs: list[dict]) -> None:
        """Select all or deselect all based on current state."""
        if not all_runs:
            return

        # If all are already selected, deselect all
        if len(self.selected_run_ids) >= len(all_runs):
            self.clear_selection()
        else:
            # Select all
            self.select_all_runs(all_runs)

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


    def select_all_runs(self, runs: list[dict]) -> None:
        """Select all runs from a filtered list (same project/service)."""
        if not runs:
            return

        # Get first run's project/service to validate
        first_run = runs[0]
        project_iid = first_run.get("project_iid", "")
        service_iid = first_run.get("service_iid", "")

        # Clear current selection and set filters
        self.selected_run_ids = []
        self.compare_project_iid = project_iid
        self.compare_service_iid = service_iid

        # Add all runs that match project/service
        ids = []
        for run in runs:
            run_project = run.get("project_iid", "")
            run_service = run.get("service_iid", "")
            if run_project == project_iid and (
                run_service == service_iid
            ):
                ids.append(run.get("run_id", ""))

        self.selected_run_ids = ids
