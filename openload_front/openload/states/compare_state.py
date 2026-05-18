"""Comparative analysis feature state."""

import logging
import re

from datetime import datetime

import reflex as rx

from ..core.api import AnalyticsAPIClient
from ..shared.utils.url import parse_query_param
from ..states.compare_selection_state import CompareSelectionState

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

    # Graph UI state — stores display names (same as dropdown options)
    graph_metric: str = "time metrics"
    graph_route: str = "all"
    available_routes: list[str] = []

    # Add runs modal
    add_modal_open: bool = False
    add_modal_search: str = ""
    available_runs_for_modal: list[dict] = []

    # --- Computed vars ---

    @rx.var
    def baseline_id(self) -> str:
        """ID of the baseline run (first in comparison order)."""
        return self.run_order[0] if self.run_order else ""

    @rx.var
    def compare_run_count(self) -> int:
        """Number of runs in comparison."""
        return len(self.run_order)

    @rx.var
    def compare_project(self) -> str:
        """Project IID shared by compared runs (from first run that has one)."""
        for run_id in self.run_order:
            run = self.runs_data.get(run_id, {})
            p = run.get("project_iid", "")
            if p:
                return p
        return ""

    @rx.var
    def compare_service(self) -> str:
        """Service IID shared by compared runs (from first run that has one)."""
        for run_id in self.run_order:
            run = self.runs_data.get(run_id, {})
            s = run.get("service_iid", "")
            if s:
                return s
        return ""

    @rx.var
    def route_options(self) -> list[str]:
        """Route options for dropdown: 'all' + available routes."""
        return ["all", *self.available_routes]

    @rx.var
    def baseline_data(self) -> dict:
        """Get baseline run data."""
        if not self.baseline_id:
            return {}
        return self.runs_data.get(self.baseline_id, {})

    @staticmethod
    def _elapsed_sec(run: dict) -> float:
        """Return wall-clock seconds for a run (0 if started_at/ended_at missing)."""
        try:
            s = run.get("started_at", "")
            e = run.get("ended_at", "")
            if not s or not e:
                return 0.0
            dt_s = datetime.fromisoformat(s.replace("Z", "+00:00"))
            dt_e = datetime.fromisoformat(e.replace("Z", "+00:00"))
            return max((dt_e - dt_s).total_seconds(), 0.0)
        except Exception:
            return 0.0

    @staticmethod
    def _delta_color(delta: float | None, lower_is_better: bool) -> str:
        """Return pre-computed color string for a delta value."""
        if delta is None or delta == 0:
            return "gray"
        if lower_is_better:
            return "green" if delta < 0 else "red"
        return "green" if delta > 0 else "red"

    @rx.var
    def table_rows(self) -> list[dict]:
        """Build table rows with delta calculations vs baseline."""
        if not self.baseline_data or not self.run_order:
            return []

        rows = []
        baseline = self.baseline_data

        baseline_total = baseline.get("total_requests", 1)
        baseline_failures = baseline.get("failures", 0)
        baseline_error_pct = (baseline_failures / baseline_total * 100) if baseline_total > 0 else 0

        baseline_stats = self.runs_stats.get(self.baseline_id, [])
        baseline_elapsed = CompareState._elapsed_sec(baseline)
        baseline_req_per_sec = baseline.get("total_requests", 0) / baseline_elapsed if baseline_elapsed > 0 else 0
        baseline_p95 = max((s.get("p95", 0) for s in baseline_stats), default=0)
        baseline_p99 = max((s.get("p99", 0) for s in baseline_stats), default=0)

        for i, run_id in enumerate(self.run_order):
            run = self.runs_data.get(run_id, {})
            if not run:
                continue

            is_baseline = i == 0

            total_reqs = run.get("total_requests", 1)
            failures = run.get("failures", 0)
            error_pct = (failures / total_reqs * 100) if total_reqs > 0 else 0

            # Aggregate stats for this run
            stats = self.runs_stats.get(run_id, [])
            elapsed_sec = CompareState._elapsed_sec(run)
            req_per_sec = run.get("total_requests", 0) / elapsed_sec if elapsed_sec > 0 else 0
            p95 = max((s.get("p95", 0) for s in stats), default=0)
            p99 = max((s.get("p99", 0) for s in stats), default=0)

            d_error = None if is_baseline else round(error_pct - baseline_error_pct, 2)
            d_avg = None if is_baseline else round(run.get("avg_time", 0) - baseline.get("avg_time", 0), 2)
            d_median = None if is_baseline else round(run.get("median_time", 0) - baseline.get("median_time", 0), 2)
            d_p95 = None if is_baseline else round(p95 - baseline_p95, 2)
            d_p99 = None if is_baseline else round(p99 - baseline_p99, 2)
            d_rps = None if is_baseline else round(req_per_sec - baseline_req_per_sec, 2)

            row = {
                "run_id": run_id,
                "run_url": f"/analytics/run/?run_id={run_id}",
                "index": i,
                "is_baseline": is_baseline,
                "name": run.get("name", ""),
                "created_at": run.get("created_at", ""),
                "status": (run.get("status", "") or "").lower(),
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
                # Deltas
                "delta_error_pct": d_error,
                "delta_avg_time": d_avg,
                "delta_median_time": d_median,
                "delta_p95": d_p95,
                "delta_p99": d_p99,
                "delta_req_per_sec": d_rps,
                # Pre-computed colors (green/red/gray)
                "color_error_pct": CompareState._delta_color(d_error, lower_is_better=True),
                "color_avg_time": CompareState._delta_color(d_avg, lower_is_better=True),
                "color_p95": CompareState._delta_color(d_p95, lower_is_better=True),
                "color_p99": CompareState._delta_color(d_p99, lower_is_better=True),
                "color_req_per_sec": CompareState._delta_color(d_rps, lower_is_better=False),
            }
            rows.append(row)

        return rows

    @rx.var
    def baseline_rows(self) -> list[dict]:
        """Baseline row only (first row)."""
        rows = self.table_rows
        return [rows[0]] if rows else []

    @rx.var
    def non_baseline_rows(self) -> list[dict]:
        """All non-baseline rows."""
        rows = self.table_rows
        return rows[1:] if len(rows) > 1 else []

    @rx.var
    def graph_data(self) -> list[dict]:
        """Build degradation chart data: aggregated by date with average metrics."""
        if not self.run_order:
            return []

        # First pass: collect runs grouped by date
        date_groups: dict[str, list[dict]] = {}
        date_parsed: dict[str, datetime] = {}  # pre-parsed for sort, avoids re-parsing in key fn

        for run_id in self.run_order:
            run = self.runs_data.get(run_id, {})
            if not run:
                continue

            created_at = run.get("created_at", "")
            date_label = created_at
            if created_at:
                try:
                    dt = datetime.fromisoformat(created_at.replace("Z", "+00:00"))
                    date_label = dt.strftime("%d-%m-%y")
                    date_parsed[date_label] = dt
                except Exception:
                    logger.debug("Failed to parse date label: %s", created_at)

            stats = self.runs_stats.get(run_id, [])

            # Filter stats by selected route if not "all"
            if self.graph_route != "all":
                stats = [s for s in stats if s.get("name", "") == self.graph_route]

            # Always compute all metric values for this run
            total_reqs = run.get("total_requests", 0)
            failures = run.get("failures", 0)
            error_pct_val = (failures / total_reqs * 100) if total_reqs > 0 else 0
            elapsed_sec = CompareState._elapsed_sec(run)
            if self.graph_route != "all" and stats:
                req_per_sec_val = sum(s.get("requests", 0) for s in stats) / elapsed_sec if elapsed_sec > 0 else 0
            else:
                req_per_sec_val = total_reqs / elapsed_sec if elapsed_sec > 0 else 0

            # Compute all metrics for multi-line charts
            p50 = max((s.get("p50", 0) for s in stats), default=0)
            p75 = max((s.get("p75", 0) for s in stats), default=0)
            p95 = max((s.get("p95", 0) for s in stats), default=0)
            p99 = max((s.get("p99", 0) for s in stats), default=0)

            # Time metrics: use per-route stats when filtered, run aggregate for "all"
            if self.graph_route != "all" and stats:
                avg_val = sum(s.get("avg", 0) for s in stats) / len(stats)
                mean_val = sum(s.get("median", 0) for s in stats) / len(stats)
                max_val = max((s.get("p99", 0) for s in stats), default=0)
                min_val = min((s.get("p50", 0) for s in stats), default=0)
            else:
                avg_val = run.get("avg_time", 0)
                mean_val = run.get("median_time", 0)
                max_val = run.get("max_time", 0)
                min_val = run.get("min_time", 0)

            run_data = {
                "run_id": run_id,
                "run_name": run.get("name", ""),
                # Time metrics (avg/mean/max/min)
                "avg_val": round(avg_val, 2),
                "mean_val": round(mean_val, 2),
                "max_val": round(max_val, 2),
                "min_val": round(min_val, 2),
                # Percentiles
                "p50_val": round(p50, 2),
                "p75_val": round(p75, 2),
                "p95_val": round(p95, 2),
                "p99_val": round(p99, 2),
                # Other metrics
                "req_per_sec_val": round(float(req_per_sec_val), 2),
                "total_requests": total_reqs,
                "error_pct_val": round(float(error_pct_val), 2),
                "is_baseline": run_id == self.baseline_id,
            }

            # Group by date
            if date_label not in date_groups:
                date_groups[date_label] = []
            date_groups[date_label].append(run_data)

        # Second pass: aggregate by date (compute averages)
        data = []
        for date_label in sorted(date_groups.keys(), key=lambda d: date_parsed.get(d, datetime.min)):
            runs_on_date = date_groups[date_label]
            if not runs_on_date:
                continue

            # Aggregate metrics: average for all metrics
            avg_val = sum(r["avg_val"] for r in runs_on_date) / len(runs_on_date)
            mean_val = sum(r["mean_val"] for r in runs_on_date) / len(runs_on_date)
            max_val = sum(r["max_val"] for r in runs_on_date) / len(runs_on_date)
            min_val = sum(r["min_val"] for r in runs_on_date) / len(runs_on_date)

            p50_val = sum(r["p50_val"] for r in runs_on_date) / len(runs_on_date)
            p75_val = sum(r["p75_val"] for r in runs_on_date) / len(runs_on_date)
            p95_val = sum(r["p95_val"] for r in runs_on_date) / len(runs_on_date)
            p99_val = sum(r["p99_val"] for r in runs_on_date) / len(runs_on_date)

            req_per_sec_val = sum(r["req_per_sec_val"] for r in runs_on_date) / len(runs_on_date)
            total_requests = sum(r["total_requests"] for r in runs_on_date)
            error_pct_val = sum(r["error_pct_val"] for r in runs_on_date) / len(runs_on_date)

            data.append(
                {
                    "run_id": "|".join(r["run_id"] for r in runs_on_date),
                    "run_name": ", ".join({r["run_name"] for r in runs_on_date}),
                    "date_label": date_label,
                    # Time metrics
                    "avg_val": round(avg_val, 2),
                    "mean_val": round(mean_val, 2),
                    "max_val": round(max_val, 2),
                    "min_val": round(min_val, 2),
                    # Percentiles
                    "p50_val": round(p50_val, 2),
                    "p75_val": round(p75_val, 2),
                    "p95_val": round(p95_val, 2),
                    "p99_val": round(p99_val, 2),
                    # Other metrics
                    "req_per_sec_val": round(float(req_per_sec_val), 2),
                    "total_requests": int(total_requests),
                    "error_pct_val": round(float(error_pct_val), 2),
                    "is_baseline": any(r["is_baseline"] for r in runs_on_date),
                }
            )

        return data

    # --- Event handlers ---

    def on_mount(self) -> None:
        """Load runs from URL params and fetch their data.

        Supports compact range syntax: ?runs=run_A-run_B,run_C,run_D-run_E
        Ranges are expanded via the backend before fetching data.
        """
        self.runs_data = {}
        self.runs_stats = {}
        self.available_routes = []
        self.graph_route = "all"
        try:
            url = str(self.router.url)
            runs_param = parse_query_param(url, "runs")
            if runs_param:
                if re.search(r"run_\w+-run_\w+", runs_param):
                    self.run_order = AnalyticsAPIClient.expand_run_ranges(runs_param)
                else:
                    self.run_order = [rid.strip() for rid in runs_param.split(",") if rid.strip()]
                logger.debug(f"Loaded run_order from URL: {self.run_order}")
        except Exception as e:
            logger.debug(f"Failed to parse URL params: {e}", exc_info=True)

        if not self.run_order:
            logger.debug("No runs selected for comparison")
            return

        self._fetch_all_runs()

    def _apply_batch_result(self, batch: dict) -> None:
        """Merge a batch_get_runs response into local state."""
        all_routes: set[str] = set(self.available_routes)
        for run_id, entry in batch.items():
            run = entry.run.model_dump() if entry.run else {}
            stats = [s.model_dump() for s in entry.stats] if entry.stats else []
            if run:
                self.runs_data[run_id] = run
            if stats:
                self.runs_stats[run_id] = stats
                all_routes |= {s.get("name", "") for s in stats if s.get("name")}
        self.available_routes = list(all_routes)

    def _fetch_all_runs(self) -> None:
        """Fetch summary + stats for all runs in a single batch request."""
        self.is_loading = True
        self.loading_run_ids = list(self.run_order)
        try:
            self._apply_batch_result(AnalyticsAPIClient.batch_get_runs(self.run_order))
        except Exception as e:
            logger.error(f"Batch fetch failed: {e}", exc_info=True)
        finally:
            self.loading_run_ids = []
            self.is_loading = False

    def clear_all(self):
        """Clear all runs and return to analytics page."""
        self.run_order = []
        self.runs_data = {}
        self.runs_stats = {}
        self.available_routes = []
        yield CompareSelectionState.clear_selection()
        yield rx.redirect("/analytics")

    def remove_run(self, run_id: str) -> None:
        """Remove a run from the comparison."""
        order = list(self.run_order)
        if run_id in order:
            order.remove(run_id)
        self.run_order = order
        # Clean up data for this run
        self.runs_data.pop(run_id, None)
        self.runs_stats.pop(run_id, None)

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

    def set_as_baseline(self, run_id: str) -> None:
        """Move a run to position 0 (baseline)."""
        order = list(self.run_order)
        if run_id not in order or order[0] == run_id:
            return
        order.remove(run_id)
        order.insert(0, run_id)
        self.run_order = order

    def set_graph_metric(self, metric: str) -> None:
        """Change the metric displayed on degradation graph."""
        self.graph_metric = metric

    def set_graph_route(self, route: str) -> None:
        """Filter degradation graph to a specific route."""
        self.graph_route = route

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
            runs = result.runs if result else []
            # Filter out runs already in comparison
            self.available_runs_for_modal = [r.model_dump() for r in runs if r.run_id not in self.run_order]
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

        try:
            self._apply_batch_result(AnalyticsAPIClient.batch_get_runs([run_id]))
        except Exception as e:
            logger.error(f"Failed to fetch data for added run {run_id}: {e}", exc_info=True)

        self.close_add_modal()
