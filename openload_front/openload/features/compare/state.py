"""Comparative analysis feature state."""

import logging

import reflex as rx

from ...core.api.client import AnalyticsAPIClient

logger = logging.getLogger(__name__)


class CompareState(rx.State):
    """State for multi-run comparison."""

    # Run order: index 0 = baseline at all times
    run_order: list[str] = []

    # Raw data per run_id
    runs_data: dict[str, dict] = {}
    runs_stats: dict[str, list[dict]] = {}

    # Loading states
    is_loading: bool = False
    loading_run_ids: list[str] = []

    # Table UI state
    visible_columns: list[str] = [
        "name",
        "date",
        "status",
        "total_requests",
        "error_pct",
        "avg_time",
        "median_time",
        "p95",
        "p99",
        "req_per_sec",
    ]

    # Graph UI state
    graph_metric: str = "avg_time"
    graph_route: str = "all"
    available_routes: list[str] = []

    # Add runs modal
    add_modal_open: bool = False
    add_modal_search: str = ""
    available_runs_for_modal: list[dict] = []

    # Drag-drop state
    dragging_run_id: str = ""

    # --- Computed vars ---

    @rx.var
    def baseline_id(self) -> str:
        """First run in order is always the baseline."""
        return self.run_order[0] if self.run_order else ""

    @rx.var
    def baseline_data(self) -> dict:
        """Get baseline run data."""
        if not self.baseline_id:
            return {}
        return self.runs_data.get(self.baseline_id, {})

    @rx.var
    def table_rows(self) -> list[dict]:
        """Build table rows with delta calculations vs baseline."""
        if not self.baseline_data or not self.run_order:
            return []

        rows = []
        baseline = self.baseline_data

        for i, run_id in enumerate(self.run_order):
            run = self.runs_data.get(run_id, {})
            if not run:
                continue

            is_baseline = i == 0

            # Calculate error percentage
            total_reqs = run.get("total_requests", 1)
            failures = run.get("failures", 0)
            error_pct = (failures / total_reqs * 100) if total_reqs > 0 else 0

            baseline_total = baseline.get("total_requests", 1)
            baseline_failures = baseline.get("failures", 0)
            baseline_error_pct = (
                (baseline_failures / baseline_total * 100)
                if baseline_total > 0
                else 0
            )

            # Aggregate stats for this run
            stats = self.runs_stats.get(run_id, [])
            req_per_sec = sum(s.get("req_per_sec", 0) for s in stats) / len(stats) if stats else 0
            p95 = max((s.get("p95", 0) for s in stats), default=0)
            p99 = max((s.get("p99", 0) for s in stats), default=0)

            baseline_stats = self.runs_stats.get(self.baseline_id, [])
            baseline_req_per_sec = (
                sum(s.get("req_per_sec", 0) for s in baseline_stats) / len(baseline_stats)
                if baseline_stats
                else 0
            )
            baseline_p95 = max((s.get("p95", 0) for s in baseline_stats), default=0)
            baseline_p99 = max((s.get("p99", 0) for s in baseline_stats), default=0)

            row = {
                "run_id": run_id,
                "index": i,
                "is_baseline": is_baseline,
                "name": run.get("name", ""),
                "created_at": run.get("created_at", ""),
                "status": run.get("status", ""),
                "total_requests": run.get("total_requests", 0),
                "failures": run.get("failures", 0),
                "error_pct": round(error_pct, 2),
                "avg_time": round(run.get("avg_time", 0), 2),
                "median_time": round(run.get("median_time", 0), 2),
                "min_time": round(run.get("min_time", 0), 2),
                "max_time": round(run.get("max_time", 0), 2),
                "p95": round(p95, 2),
                "p99": round(p99, 2),
                "req_per_sec": round(req_per_sec, 2),
                # Deltas (only if not baseline)
                "delta_error_pct": None if is_baseline else round(error_pct - baseline_error_pct, 2),
                "delta_avg_time": None if is_baseline else round(run.get("avg_time", 0) - baseline.get("avg_time", 0), 2),
                "delta_median_time": None if is_baseline else round(run.get("median_time", 0) - baseline.get("median_time", 0), 2),
                "delta_p95": None if is_baseline else round(p95 - baseline_p95, 2),
                "delta_p99": None if is_baseline else round(p99 - baseline_p99, 2),
                "delta_req_per_sec": None if is_baseline else round(req_per_sec - baseline_req_per_sec, 2),
            }
            rows.append(row)

        return rows

    @rx.var
    def graph_data(self) -> list[dict]:
        """Build degradation chart data: runs in order with selected metric."""
        from datetime import datetime

        if not self.run_order:
            return []

        data = []
        for run_id in self.run_order:
            run = self.runs_data.get(run_id, {})
            if not run:
                continue

            # Get metric value for this run
            metric_val = run.get(self.graph_metric, 0)

            # If filtering by route, aggregate from stats for that route
            if self.graph_route != "all":
                stats = self.runs_stats.get(run_id, [])
                route_stat = next(
                    (s for s in stats if s.get("name") == self.graph_route),
                    None,
                )
                if route_stat:
                    metric_val = route_stat.get(self.graph_metric, 0)

            # Format timestamp as date (day-mon-year)
            created_at = run.get("created_at", "")
            date_label = created_at
            if created_at:
                try:
                    dt = datetime.fromisoformat(created_at.replace("Z", "+00:00"))
                    date_label = dt.strftime("%d-%b-%Y")
                except:
                    pass

            data.append({
                "run_id": run_id,
                "run_name": run.get("name", ""),
                "timestamp": created_at,
                "date_label": date_label,
                "metric": round(float(metric_val), 2),
                "is_baseline": run_id == self.baseline_id,
            })

        return data

    # --- Event handlers ---

    def on_mount(self) -> None:
        """Load runs from URL params and fetch their data."""
        from ...shared.utils.url import parse_query_param

        try:
            # Get run IDs from URL query parameters
            url = str(self.router.url)
            runs_param = parse_query_param(url, "runs")
            if runs_param:
                self.run_order = [rid.strip() for rid in runs_param.split(',') if rid.strip()]
                logger.debug(f"Loaded run_order from URL: {self.run_order}")
        except Exception as e:
            logger.debug(f"Failed to parse URL params: {e}", exc_info=True)

        if not self.run_order:
            logger.debug("No runs selected for comparison")
            return

        # Fetch data for each run
        self._fetch_all_runs()

    def _fetch_all_runs(self) -> None:
        """Fetch summary + stats for all runs in run_order."""
        self.is_loading = True
        self.loading_run_ids = list(self.run_order)

        for run_id in self.run_order:
            try:
                # Fetch summary
                summary = AnalyticsAPIClient.get_run(run_id)
                if summary:
                    self.runs_data[run_id] = summary

                # Fetch request stats
                stats = AnalyticsAPIClient.get_request_stats(run_id) or []
                if stats:
                    self.runs_stats[run_id] = stats
                    # Extract unique routes for graph selector
                    routes = set(s.get("name", "") for s in stats if s.get("name"))
                    self.available_routes = list(set(self.available_routes) | routes)

            except Exception as e:
                logger.error(f"Failed to fetch data for run {run_id}: {e}", exc_info=True)
            finally:
                if run_id in self.loading_run_ids:
                    self.loading_run_ids.remove(run_id)

        self.is_loading = len(self.loading_run_ids) > 0

    def remove_run(self, run_id: str) -> None:
        """Remove a run from the comparison."""
        order = list(self.run_order)
        if run_id in order:
            order.remove(run_id)
        self.run_order = order
        # Clean up data for this run
        self.runs_data.pop(run_id, None)
        self.runs_stats.pop(run_id, None)

    def reorder_runs(self, item: dict, to_index: int) -> None:
        """Handle drag-drop reorder of runs."""
        run_id = item.get("run_id")
        if not run_id or run_id not in self.run_order:
            return

        order = list(self.run_order)
        order.remove(run_id)
        order.insert(to_index, run_id)
        self.run_order = order
        # Recomputing table_rows will automatically use new baseline (row 0)

    def move_run_up(self, run_id: str) -> None:
        """Move a run up in the comparison order."""
        order = list(self.run_order)
        if run_id not in order:
            return
        idx = order.index(run_id)
        if idx <= 0:  # Can't move baseline (row 0) up
            return
        order[idx], order[idx - 1] = order[idx - 1], order[idx]
        self.run_order = order

    def move_run_down(self, run_id: str) -> None:
        """Move a run down in the comparison order."""
        order = list(self.run_order)
        if run_id not in order:
            return
        idx = order.index(run_id)
        if idx >= len(order) - 1:
            return
        order[idx], order[idx + 1] = order[idx + 1], order[idx]
        self.run_order = order

    def set_graph_metric(self, metric: str) -> None:
        """Change the metric displayed on degradation graph."""
        self.graph_metric = metric

    def set_graph_route(self, route: str) -> None:
        """Filter degradation graph to a specific route."""
        self.graph_route = route

    def toggle_column(self, col: str) -> None:
        """Show/hide a column in the table."""
        cols = list(self.visible_columns)
        if col in cols:
            cols.remove(col)
        else:
            cols.append(col)
        self.visible_columns = cols

    def open_add_modal(self) -> None:
        """Open the 'add runs' modal."""
        self.add_modal_open = True
        self._load_available_runs()

    def close_add_modal(self) -> None:
        """Close the modal."""
        self.add_modal_open = False
        self.add_modal_search = ""

    def set_add_modal_search(self, q: str) -> None:
        """Update search query for runs modal."""
        self.add_modal_search = q
        self._load_available_runs()

    def _load_available_runs(self) -> None:
        """Fetch available runs for modal, filtering by search."""
        try:
            result = AnalyticsAPIClient.get_runs(search=self.add_modal_search)
            runs = result.get("runs", []) if result else []
            # Filter out runs already in comparison
            self.available_runs_for_modal = [
                r for r in runs if r.get("run_id") not in self.run_order
            ]
        except Exception as e:
            logger.error(f"Failed to load available runs: {e}", exc_info=True)
            self.available_runs_for_modal = []

    def add_run(self, run_id: str) -> None:
        """Add a run to the comparison."""
        if run_id in self.run_order:
            return

        # Add to run_order
        order = list(self.run_order)
        order.append(run_id)
        self.run_order = order

        # Fetch its data
        try:
            summary = AnalyticsAPIClient.get_run(run_id)
            if summary:
                self.runs_data[run_id] = summary

            stats = AnalyticsAPIClient.get_request_stats(run_id) or []
            if stats:
                self.runs_stats[run_id] = stats
                routes = set(s.get("name", "") for s in stats if s.get("name"))
                self.available_routes = list(set(self.available_routes) | routes)
        except Exception as e:
            logger.error(f"Failed to fetch data for added run {run_id}: {e}", exc_info=True)

        self.close_add_modal()

    def start_drag(self, run_id: str) -> None:
        """Start dragging a run."""
        self.dragging_run_id = run_id

    def drop_on(self, target_run_id: str) -> None:
        """Drop dragged run on target run, swap positions."""
        if not self.dragging_run_id or self.dragging_run_id == target_run_id:
            self.dragging_run_id = ""
            return

        order = list(self.run_order)
        if self.dragging_run_id not in order or target_run_id not in order:
            self.dragging_run_id = ""
            return

        src_idx = order.index(self.dragging_run_id)
        dst_idx = order.index(target_run_id)
        order[src_idx], order[dst_idx] = order[dst_idx], order[src_idx]
        self.run_order = order
        self.dragging_run_id = ""
