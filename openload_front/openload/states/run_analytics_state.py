import asyncio
import json
import time as _time

from typing import Any
from urllib.parse import parse_qs, urlparse

import reflex as rx

from ..core.api import AnalyticsAPIClient
from ..core.entities import AggregatedErrorItem
from ..core.services.analytics_service import (
    get_analytics_chart_data,
    get_error_events,
    get_history_data,
    get_request_stats,
    get_run,
    get_run_shards,
)
from ..shared.constants.run_status import TERMINAL_STATUSES
from ..shared.models import RequestStatEntity, RunEntity
from ..shared.utils.formatting import format_json


def _percentile_key(metric_mode: str, result_filter: str, percentile: str) -> str:
    """Return the dict/attribute key for the requested latency metric and result filter combination.

    metric_mode: "auto" | "message" | "handshake"
    result_filter: "all" | "passed" | "failed"
    percentile: "p50" | "p75" | "p95" | "p99"
    """
    if metric_mode == "auto":
        if result_filter == "passed":
            return f"pass_{percentile}"
        if result_filter == "failed":
            return f"fail_{percentile}"
        return percentile
    if result_filter == "passed":
        return f"{metric_mode}_pass_{percentile}"
    if result_filter == "failed":
        return f"{metric_mode}_fail_{percentile}"
    return f"{metric_mode}_{percentile}"


def _enrich_event(e: dict) -> dict:
    """Return a copy of e with response_headers_items and pre-formatted fields added."""
    raw = e.get("response_headers", "")
    items: list[list[str]] = []
    if raw:
        try:
            parsed = json.loads(raw)
            if isinstance(parsed, dict):
                items = [[k, str(v)] for k, v in sorted(parsed.items())]
        except Exception:
            pass
    method = e.get("route_method", "")
    path = e.get("route_path", "")
    code = e.get("status_code", "")
    return {
        **e,
        "response_headers_items": items,
        # Pre-format here so Reflex templates can render without :.2f on a Var
        "response_time_ms_str": f"{e.get('response_time_ms', 0):.2f}",
        "aria_label": f"{method} {path} {code}",
    }


# Shard outcome -> badge colour. A shard that never reported reads "failed",
# and that is the row an operator is looking for.
_SHARD_STATUS_COLORS = {
    "completed": "green",
    "running": "blue",
    "failed": "red",
    "aborted": "orange",
}


class RunAnalyticsState(rx.State):
    _current_run_id: str = ""
    run_data: RunEntity | None = None
    request_stats: list[RequestStatEntity] = []
    error_events: list[dict[str, Any]] = []
    analytics_chart_data: list[dict[str, Any]] = []
    # Per-shard breakdown of a distributed run; empty for single-process runs.
    # This is the attribution the merged run destroys: merging unions every
    # shard's samples to compute true run percentiles, which is correct and
    # also erases the answer to "which pod dragged it".
    run_shards: list[dict[str, Any]] = []
    _loading: bool = False
    _is_polling: bool = False
    _poll_generation: int = 0
    performance_series: dict[str, bool] = {
        "requests": True,
        "failures": True,
    }
    response_time_series: dict[str, bool] = {
        "p50": True,
        "p75": True,
        "p95": True,
        "p99": True,
    }
    chart_type: str = "basis"
    response_time_chart_type: str = "basis"
    selected_route: str = ""
    back_url: str = "/analytics"  # Default back URL is analytics page
    scenario_role_filter: str = ""  # "" (all), "main", "pre", "post"
    live_updates_enabled: bool = True
    poll_interval_seconds: int = 5
    response_time_result_filter: str = "all"  # "all", "passed", "failed"
    response_time_metric_mode: str = "auto"  # "auto", "message", "handshake"
    error_events_total: int = 0  # Total count of error events on backend
    error_page: int = 0  # Current page in the failure log (0-indexed, 25 per page)
    error_logs_page: int = 0  # Current page for aggregated error logs pagination
    _error_refresh_running: bool = False

    @rx.var
    def query_run_id(self) -> str:
        """Extract run_id from URL query params."""
        try:
            url = str(self.router.url)
            parsed = urlparse(url)
            values = parse_qs(parsed.query).get("run_id", [])
            return values[0] if values else ""
        except Exception:
            return ""

    def load_run_data(self, run_id: str) -> None:
        self._loading = True
        self._current_run_id = run_id
        self.selected_route = ""
        self.scenario_role_filter = ""
        self.response_time_metric_mode = "auto"
        self.run_data = get_run(run_id)
        self.request_stats = get_request_stats(run_id, self.scenario_role_filter)
        # Pre-select the first main route so the chart shows primary traffic by default.
        # "all" in the dropdown still shows the full aggregated time-series.
        main_routes = [s for s in self.request_stats if (s.scenario_role or "") in ("", "main")]
        if main_routes:
            self.selected_route = main_routes[0].name
        self._fetch_error_page(0)
        self.analytics_chart_data = get_analytics_chart_data(get_history_data(run_id))
        self._load_shards(run_id)
        self._loading = False

    @rx.var
    def shard_count_label(self) -> str:
        n = len(self.run_shards)
        return f"{n} shards" if n != 1 else "1 shard"

    def _load_shards(self, run_id: str) -> None:
        """Load the per-shard breakdown; empty for a single-process run."""
        self._apply_shards(get_run_shards(run_id))

    def _apply_shards(self, raw: list[dict]) -> None:
        """Map an already-fetched per-shard payload into render-ready rows."""
        # Colour and labels are precomputed here because Reflex Vars cannot do
        # arithmetic comparisons inline in the template.
        shards: list[dict] = []
        for rec in raw:
            if not isinstance(rec, dict):
                continue
            status = str(rec.get("status", ""))
            worker = str(rec.get("worker_id", "")) or "master"
            failures = int(rec.get("failures", 0))
            error = str(rec.get("error", "") or "")
            # Every comparison is resolved HERE, not in the template. Items of a
            # list[dict] state var arrive in rx.foreach as untyped
            # ObjectItemOperation, and `var > 0` raises TypeError at compile
            # time — which crash-loops the whole frontend, because Reflex
            # compiles every page at boot.
            shards.append(
                {
                    **rec,
                    "worker_label": worker,
                    "color": _SHARD_STATUS_COLORS.get(status, "gray"),
                    "failures_color": "red" if failures > 0 else "gray",
                    "error_label": error or "—",
                    "p50_label": f"{float(rec.get('p50_ms', 0)):.0f} ms",
                    "p95_label": f"{float(rec.get('p95_ms', 0)):.0f} ms",
                    "p99_label": f"{float(rec.get('p99_ms', 0)):.0f} ms",
                }
            )
        shards.sort(key=lambda s: s.get("shard_index", 0))
        self.run_shards = shards

    def _fetch_error_page(self, page: int) -> None:
        """Fetch exactly one page (25 events) from the server and update state."""
        if not self._current_run_id:
            return
        offset = page * 25
        result = get_error_events(self._current_run_id, offset, 25)
        self.error_events = [_enrich_event(e.model_dump()) for e in result.events] if result.events else []
        self.error_events_total = result.total
        self.error_page = page

    @rx.event(background=True)
    async def poll_progress(self, run_id: str, generation: int):
        # Throttle intervals (seconds) for expensive sub-fetches.
        # Heavy ops (request_stats, error_events) are polled much less frequently
        # to avoid rebuilding large state arrays on every chart tick.
        stats_refresh_interval = 30  # request_stats: every 30s
        errors_refresh_interval = 30  # error_events: every 30s
        shards_refresh_interval = 30  # shard rows: every 30s, distributed runs only

        _last_stats_at: float = 0.0
        _last_errors_at: float = 0.0
        _last_shards_at: float = 0.0

        while True:
            async with self:
                base_interval = self.poll_interval_seconds

            # Adaptive interval: increase poll delay for long-running tests so the
            # browser accumulates fewer large state updates.  Cap at 30s.
            now = _time.monotonic()
            interval = min(base_interval, 30)

            await asyncio.sleep(interval)

            async with self:
                if self._poll_generation != generation or not self._is_polling:
                    return
                updates_enabled = self.live_updates_enabled
                # Only distributed runs have shard rows worth refreshing; for a
                # single-process run the endpoint has nothing to say.
                track_shards = bool(self.run_shards)

            now = _time.monotonic()

            # I/O outside the state lock
            data = AnalyticsAPIClient.get_run_progress(run_id)
            if data is None:
                continue

            # Throttled: request_stats changes slowly during a live run.
            request_stats = None
            if now - _last_stats_at >= stats_refresh_interval:
                request_stats = get_request_stats(run_id, "")
                _last_stats_at = now

            # Throttled: a shard's row changes when it finishes, which for a
            # ramp-aligned fleet happens a handful of times per run.
            shards = None
            if track_shards and now - _last_shards_at >= shards_refresh_interval:
                shards = get_run_shards(run_id)
                _last_shards_at = now

            # Error events during a live run come from the snapshot (included in the
            # progress response as "error_events").  Only fall back to a DB fetch
            # (throttled) when the snapshot doesn't include them (e.g. completed runs).
            live_error_events_raw = getattr(data, "error_events", None) if data else None
            error_events = None
            error_events_total_live = None
            if live_error_events_raw is not None:
                error_events = (
                    [_enrich_event(e.model_dump()) for e in live_error_events_raw]
                    if isinstance(live_error_events_raw, list)
                    else []
                )
                error_events_total_live = len(error_events)
                _last_errors_at = now  # suppress the throttled DB fetch this cycle
            elif now - _last_errors_at >= errors_refresh_interval:
                # Fallback: fetch from DB for completed runs or runners that don't embed errors.
                result = get_error_events(run_id, 0, 100)
                error_events = [_enrich_event(e.model_dump()) for e in result.events] if result.events else []
                error_events_total_live = result.total
                _last_errors_at = now

            status = data.status or "running"
            raw = getattr(data, "history", [])

            # If live updates were disabled and the run is still active, skip
            # the UI update but continue polling so we can detect completion.
            skip_ui_update = not updates_enabled and status not in TERMINAL_STATUSES

            async with self:
                if self._poll_generation != generation or not self._is_polling:
                    return

                if not skip_ui_update:
                    if raw:
                        self.analytics_chart_data = get_analytics_chart_data(raw)

                    # Update error events and request stats only when freshly fetched.
                    # Don't reset error_page during live polling — user may be on a later page.
                    if error_events is not None:
                        self.error_events = error_events
                    if error_events_total_live is not None:
                        self.error_events_total = error_events_total_live
                    if request_stats is not None:
                        self.request_stats = request_stats

                    if shards is not None:
                        self._apply_shards(shards)

                    # Update live counters; accurate aggregate stats (min/max/avg/median)
                    # come from the final DB reload below — don't compute them from the snapshot.
                    if self.run_data is not None:
                        new_total = getattr(data, "total_requests", self.run_data.total_requests)
                        new_failures = getattr(data, "total_failures", self.run_data.failures)
                        # Only reconstruct if values changed.
                        if (
                            new_total != self.run_data.total_requests
                            or new_failures != self.run_data.failures
                            or status != self.run_data.status
                        ):
                            self.run_data = RunEntity(
                                **{
                                    **self.run_data.model_dump(),
                                    "total_requests": new_total,
                                    "failures": new_failures,
                                    "status": status,
                                }
                            )

                if status in TERMINAL_STATUSES:
                    self._is_polling = False

            # When the run finishes, continue polling 1-2 more times for latest snapshot,
            # then reload final data from the DB to ensure all metrics are present.
            if status in TERMINAL_STATUSES:
                # Poll once or twice more to capture the final snapshot data
                for _ in range(2):
                    await asyncio.sleep(2)

                    final_data = AnalyticsAPIClient.get_run_progress(run_id)
                    if final_data is None:
                        continue

                    final_request_stats = get_request_stats(run_id, "")

                    final_status = final_data.status or "running"
                    final_raw = getattr(final_data, "history", [])

                    async with self:
                        if final_raw:
                            self.analytics_chart_data = get_analytics_chart_data(final_raw)

                        if final_request_stats is not None:
                            self.request_stats = final_request_stats

                        if self.run_data is not None:
                            new_total = getattr(final_data, "total_requests", self.run_data.total_requests)
                            raw_failures = getattr(final_data, "total_failures", self.run_data.failures)
                            # Never let the snapshot decrease the failure count — the snapshot
                            # may return 0 after runner cleanup even though failures occurred.
                            new_failures = max(raw_failures, self.run_data.failures)
                            if (
                                new_total != self.run_data.total_requests
                                or new_failures != self.run_data.failures
                                or final_status != self.run_data.status
                            ):
                                self.run_data = RunEntity(
                                    **{
                                        **self.run_data.model_dump(),
                                        "total_requests": new_total,
                                        "failures": new_failures,
                                        "status": final_status,
                                    }
                                )

                try:
                    await asyncio.sleep(1)
                    run_data, history_data, request_stats, error_events_data = await asyncio.gather(
                        asyncio.to_thread(get_run, run_id),
                        asyncio.to_thread(get_history_data, run_id),
                        asyncio.to_thread(get_request_stats, run_id, ""),
                        asyncio.to_thread(get_error_events, run_id, 0, 25),
                    )

                    final_error_events = (
                        [_enrich_event(e.model_dump()) for e in error_events_data.events]
                        if error_events_data.events
                        else []
                    )
                    final_error_total = error_events_data.total

                    # Only wait for error events when the run actually had failures.
                    expects_errors = run_data is not None and run_data.failures > 0
                    for _ in range(3):
                        if request_stats and history_data and (not expects_errors or final_error_events):
                            break
                        await asyncio.sleep(2)
                        if not history_data:
                            history_data = await asyncio.to_thread(get_history_data, run_id)
                        if not request_stats:
                            request_stats = await asyncio.to_thread(get_request_stats, run_id, "")
                        if expects_errors and not final_error_events:
                            error_events_data = await asyncio.to_thread(get_error_events, run_id, 0, 25)
                            final_error_events = (
                                [_enrich_event(e.model_dump()) for e in error_events_data.events]
                                if error_events_data.events
                                else []
                            )
                            final_error_total = error_events_data.total

                    chart_data = get_analytics_chart_data(history_data or [])

                    async with self:
                        if run_data is not None:
                            self.run_data = run_data
                        if history_data:
                            self.analytics_chart_data = chart_data
                        self.request_stats = request_stats or []
                        self.error_events = final_error_events or []
                        self.error_events_total = final_error_total
                        self.error_page = 0
                        self._loading = False

                    # If failures > 0 but error events still empty (ClickHouse write lag),
                    # spawn one background refresh task. Guard prevents double-spawn.
                    if not final_error_events:
                        async with self:
                            needs_refresh = self.failures > 0 and not self._error_refresh_running
                            if needs_refresh:
                                self._error_refresh_running = True
                        if needs_refresh:
                            yield RunAnalyticsState.auto_refresh_error_events(run_id)

                except Exception:
                    async with self:
                        self._loading = False
                return

    @rx.event(background=True)
    async def auto_refresh_error_events(self, run_id: str):
        """Retry fetching error events after test completion to handle ClickHouse write lag."""
        try:
            for _ in range(6):
                await asyncio.sleep(5)
                async with self:
                    if self.error_events or self._current_run_id != run_id:
                        return

                events_data = await asyncio.to_thread(get_error_events, run_id, 0, 25)
                events = [_enrich_event(e.model_dump()) for e in events_data.events] if events_data.events else []
                total = events_data.total
                if events:
                    async with self:
                        self.error_events = events
                        self.error_events_total = total
                        self.error_page = 0
                    return
        finally:
            async with self:
                self._error_refresh_running = False

    def set_scenario_role_filter(self, role: str) -> None:
        self.scenario_role_filter = role if role else ""
        if self._current_run_id:
            # Always fetch all stats from backend (role filtering not supported)
            # Store the full list, filtering happens in UI layer
            self.request_stats = get_request_stats(self._current_run_id, "")

    def set_response_time_result_filter(self, value: str) -> None:
        if value in ("all", "passed", "failed"):
            self.response_time_result_filter = value

    def set_response_time_metric_mode(self, value: str) -> None:
        _map = {
            "auto": "auto",
            "message": "message",
            "handshake": "handshake",
            "Auto (combined)": "auto",
            "Messages only": "message",
            "Handshake only": "handshake",
        }
        if value in _map:
            self.response_time_metric_mode = _map[value]

    @rx.var
    def response_time_metric_mode_label(self) -> str:
        """Display label for the latency mode radio group."""
        _map = {"auto": "Auto (combined)", "message": "Messages only", "handshake": "Handshake only"}
        return _map.get(self.response_time_metric_mode, "Auto (combined)")

    @rx.var
    def is_run_live(self) -> bool:
        """True while the run is actively executing (not yet in a terminal state)."""
        return (
            self.run_data is not None and self.run_data.status != "" and self.run_data.status not in TERMINAL_STATUSES
        )

    @rx.var
    def loaded_run_data(self) -> bool:
        """Check if we have run data from either run_data or request_stats."""
        return self.run_data is not None or bool(self.request_stats)

    @rx.var
    def filtered_request_stats(self) -> list[RequestStatEntity]:
        if not self.request_stats:
            return []
        if not self.scenario_role_filter:
            return self.request_stats
        if self.scenario_role_filter == "main":
            return [s for s in self.request_stats if (s.scenario_role or "") in ("", "main")]
        return [s for s in self.request_stats if s.scenario_role == self.scenario_role_filter]

    @rx.var
    def formatted_request_stats(self) -> list[dict]:
        """filtered_request_stats with float latency fields pre-formatted to 2 decimal places."""
        result = []
        for s in self.filtered_request_stats:
            result.append(
                {
                    "type": s.type,
                    "name": s.name,
                    "scenario_role": s.scenario_role or "",
                    "requests": str(s.requests),
                    "failures": str(s.failures),
                    "median": f"{s.median:.2f}",
                    "avg": f"{s.avg:.2f}",
                    "min": f"{s.min:.2f}",
                    "max": f"{s.max:.2f}",
                    "p95": f"{s.p95:.2f}",
                    "p99": f"{s.p99:.2f}",
                    "handshake_count": str(s.handshake_count),
                    "handshake_avg": f"{s.handshake_avg:.2f}",
                    "handshake_p95": f"{s.handshake_p95:.2f}",
                    "handshake_p99": f"{s.handshake_p99:.2f}",
                    "message_count": str(s.message_count),
                    "message_avg": f"{s.message_avg:.2f}",
                    "message_p95": f"{s.message_p95:.2f}",
                    "message_p99": f"{s.message_p99:.2f}",
                }
            )
        return result

    @rx.var
    def is_websocket_run(self) -> bool:
        if self.run_data is not None and self.run_data.kind.lower() == "websocket":
            return True
        return any((s.type or "").upper() == "WS" for s in (self.request_stats or []))

    @rx.var
    def has_websocket_stats(self) -> bool:
        """True when any filtered route stat is a WebSocket route."""
        return any((s.type or "").upper() == "WS" for s in self.filtered_request_stats)

    @rx.var
    def response_time_metric_mode_effective(self) -> str:
        if not self.is_websocket_run:
            return "auto"
        return self.response_time_metric_mode

    @rx.var
    def response_time_metric_label(self) -> str:
        mode = self.response_time_metric_mode_effective
        if mode == "message":
            return "Message latency"
        if mode == "handshake":
            return "Handshake latency"
        if self.is_websocket_run:
            return "Auto latency (message first, then handshake)"
        return "Latency"

    @rx.var
    def run_id(self) -> str:
        """Computed run_id that tries multiple sources to get the value."""
        # First try run_data (preferred)
        if self.run_data is not None:
            return self.run_data.run_id

        # Fallback to query parameter
        qid = self.query_run_id
        if qid:
            return qid

        # Last resort: use the stored current_run_id if we loaded something
        if self._current_run_id:
            return self._current_run_id

        return ""

    @rx.var
    def run_name(self) -> str:
        """Get the test run name from loaded run data."""
        if self.run_data is not None:
            return self.run_data.name
        return ""

    @rx.var
    def total_requests(self) -> int:
        if self.run_data is not None:
            return self.run_data.total_requests

        return sum(s.requests for s in (self.request_stats or []))

    @rx.var
    def failures(self) -> int:
        if self.run_data is not None:
            return self.run_data.failures

        return sum(s.failures for s in (self.request_stats or []))

    @rx.var
    def median_time(self) -> float:
        if self.run_data is not None:
            return self.run_data.median_time

        # weighted average of medians by requests
        total = self.total_requests
        if total <= 0:
            return 0.0
        weighted_sum = sum(s.median * s.requests for s in (self.request_stats or []))
        return weighted_sum / total if total > 0 else 0.0

    @rx.var
    def avg_time(self) -> float:
        if self.run_data is not None:
            return self.run_data.avg_time

        total = self.total_requests
        if total <= 0:
            return 0.0
        weighted_sum = sum(s.avg * s.requests for s in (self.request_stats or []))
        return weighted_sum / total if total > 0 else 0.0

    @rx.var
    def min_time(self) -> float:
        if self.run_data is not None:
            return self.run_data.min_time

        values = [s.min for s in (self.request_stats or [])]
        return min(values) if values else 0.0

    @rx.var
    def max_time(self) -> float:
        if self.run_data is not None:
            return self.run_data.max_time

        values = [s.max for s in (self.request_stats or [])]
        return max(values) if values else 0.0

    @rx.var
    def loading(self) -> bool:
        return self._loading

    @rx.var
    def has_errors(self) -> bool:
        """Check if there are any failed requests."""
        return self.failures > 0

    @rx.var
    def error_status_breakdown(self) -> dict[int, int]:
        """Count errors by HTTP status code, scaled to total failure count."""
        breakdown: dict[int, int] = {}
        for event in self.error_events or []:
            code = event.get("status_code", 0) if isinstance(event, dict) else 0
            if code:
                breakdown[code] = breakdown.get(code, 0) + 1

        # Scale sample counts to real total using run_data.failures (accurate) or error_events_total
        loaded = len(self.error_events or [])
        total = self.failures  # run_data.failures is the ground truth
        if loaded > 0 and total > loaded:
            scale = total / loaded
            breakdown = {code: round(count * scale) for code, count in breakdown.items()}

        return breakdown

    @rx.var
    def error_status_items(self) -> list[tuple[int, int]]:
        """Error status breakdown as list of tuples for iteration."""
        return list(self.error_status_breakdown.items())

    @rx.var
    def aggregated_errors(self) -> list[AggregatedErrorItem]:
        """Aggregate errors by method, path, and status code (not timestamp).

        Counts are scaled to the real total failure count using the sample ratio.
        Request headers and body are sampled from the first matching error event.
        """
        agg = {}
        for evt in self.error_events or []:
            if isinstance(evt, dict):
                timestamp = int(evt.get("timestamp", 0))
                method = evt.get("route_method", "")
                path = evt.get("route_path", "")
                status_code = evt.get("status_code", 0)
                response_time = evt.get("response_time_ms", 0)
                headers = evt.get("request_headers", {})
                params = evt.get("query_params", {})
                body = evt.get("request_body", "")
            else:
                timestamp = int(evt.timestamp) if hasattr(evt, "timestamp") else 0
                method = evt.route_method if hasattr(evt, "route_method") else ""
                path = evt.route_path if hasattr(evt, "route_path") else ""
                status_code = evt.status_code if hasattr(evt, "status_code") else 0
                response_time = evt.response_time_ms if hasattr(evt, "response_time_ms") else 0
                headers = evt.request_headers if hasattr(evt, "request_headers") else {}
                params = evt.query_params if hasattr(evt, "query_params") else {}
                body = evt.request_body if hasattr(evt, "request_body") else ""

            # Aggregate by (method, path, status_code) only — removes per-second noise
            key = (method, path, status_code)
            if key not in agg:
                agg[key] = {
                    "timestamp": timestamp,
                    "method": method,
                    "path": path,
                    "status_code": status_code,
                    "count": 0,
                    "total_time": 0.0,
                    "request_headers": headers,
                    "query_params": params,
                    "request_body": body,
                }
            agg[key]["count"] += 1
            agg[key]["total_time"] += response_time

        # Scale sample counts to real total failures
        loaded = len(self.error_events or [])
        total = self.failures
        if loaded > 0 and total > loaded:
            scale = total / loaded
            for v in agg.values():
                v["count"] = round(v["count"] * scale)
                v["total_time"] = v["total_time"] * scale

        # Convert to AggregatedErrorItem objects and sort by count desc
        result = [
            AggregatedErrorItem(
                timestamp=v["timestamp"],
                count=v["count"],
                method=v["method"],
                path=v["path"],
                status_code=v["status_code"],
                avg_response_time_ms=v["total_time"] / v["count"] if v["count"] > 0 else 0,
                request_headers=v["request_headers"],
                query_params=v["query_params"],
                request_body=v["request_body"],
            )
            for v in agg.values()
        ]
        result.sort(key=lambda x: x.count, reverse=True)
        return result

    @rx.var
    def paginated_aggregated_errors(self) -> list[AggregatedErrorItem]:
        """Return paginated aggregated errors (25 per page) for efficient rendering."""
        errors = self.aggregated_errors
        page_size = 25
        start = self.error_logs_page * page_size
        end = start + page_size
        return errors[start:end]

    def set_error_logs_page(self, page: int) -> None:
        """Set current page for error logs pagination."""
        self.error_logs_page = max(0, page)

    @rx.var
    def error_logs_page_count(self) -> int:
        """Get total number of pages for error logs."""
        errors = self.aggregated_errors
        page_size = 25
        return (len(errors) + page_size - 1) // page_size if errors else 0

    @rx.var
    def error_page_count(self) -> int:
        """Total pages derived from the server-side total — pre-calculated, not from buffer size."""
        return max(1, (self.error_events_total + 24) // 25)

    @rx.var
    def has_prev_error_page(self) -> bool:
        return self.error_page > 0

    @rx.var
    def has_next_error_page(self) -> bool:
        return self.error_page < self.error_page_count - 1

    def next_error_page(self) -> None:
        if self.has_next_error_page:
            self._fetch_error_page(self.error_page + 1)

    def prev_error_page(self) -> None:
        if self.has_prev_error_page:
            self._fetch_error_page(self.error_page - 1)

    @rx.var
    def median_time_formatted(self) -> str:
        """Return median time formatted to 2 decimal places."""
        return f"{self.median_time:.2f}"

    @rx.var
    def avg_time_formatted(self) -> str:
        """Return average time formatted to 2 decimal places."""
        return f"{self.avg_time:.2f}"

    @rx.var
    def min_time_formatted(self) -> str:
        """Return min time formatted to 2 decimal places."""
        return f"{self.min_time:.2f}"

    @rx.var
    def max_time_formatted(self) -> str:
        """Return max time formatted to 2 decimal places."""
        return f"{self.max_time:.2f}"

    @rx.var
    def planned_payload_json(self) -> str:
        """Return config_json formatted as pretty-printed JSON."""
        if self.run_data is None or not self.run_data.config_json:
            return ""
        return format_json(self.run_data.config_json)

    def copy_planned_payload(self):
        if self.run_data and self.run_data.config_json:
            yield rx.set_clipboard(self.run_data.config_json)
            yield rx.toast.success("Payload copied to clipboard", duration=3000)
        else:
            yield rx.toast.error("No payload available to copy", duration=3000)

    def navigate_to_repeat_test(self):
        """Navigate to /create-test with repeat_run_id query param."""
        return rx.redirect(f"/create-test?repeat_run_id={self._current_run_id}")

    def refresh_progress(self):
        """Refresh live run progress. Can be called via manual refresh button."""
        data = AnalyticsAPIClient.get_run_progress(self._current_run_id)

        if data is not None:
            status = data.status or "running"
            # A manual refresh reloads the shard rows too, so the table cannot
            # report a stale "running" shard the user just watched finish.
            self._load_shards(self._current_run_id)

            raw_history = getattr(data, "history", [])
            if raw_history:
                self.analytics_chart_data = get_analytics_chart_data(raw_history)

            if self.run_data is not None:
                new_total = getattr(data, "total_requests", self.run_data.total_requests)
                new_failures = getattr(data, "total_failures", self.run_data.failures)
                # Only reconstruct if values changed.
                if (
                    new_total != self.run_data.total_requests
                    or new_failures != self.run_data.failures
                    or status != self.run_data.status
                ):
                    self.run_data = RunEntity(
                        **{
                            **self.run_data.model_dump(),
                            "total_requests": new_total,
                            "failures": new_failures,
                            "status": status,
                        }
                    )

            if status in TERMINAL_STATUSES:
                self.load_run_data(self._current_run_id)
            yield rx.toast("Progress updated", duration=2000)
        else:
            yield rx.toast("No progress data available", duration=2000)

    def cancel_run(self):
        """Cancel the running test."""
        result = AnalyticsAPIClient.cancel_run(self._current_run_id)
        if result.ok:
            self._is_polling = False
            self.load_run_data(self._current_run_id)
            yield rx.toast("Test stop requested", duration=3000)
        else:
            yield rx.toast("Failed to stop test", duration=3000)

    def delete_run(self):
        """Delete the run."""
        result = AnalyticsAPIClient.delete_run(self._current_run_id)
        if result.ok:
            yield rx.toast.success("Run deleted", duration=3000)
            yield rx.redirect(self.back_url)
        else:
            yield rx.toast.error("Failed to delete run", duration=3000)

    def toggle_series(self, series_name: str) -> None:
        """Toggle visibility of a series in the performance chart."""
        if series_name in self.performance_series:
            self.performance_series[series_name] = not self.performance_series[series_name]

    def toggle_response_time_series(self, series_name: str) -> None:
        """Toggle visibility of a series in the response time chart."""
        if series_name in self.response_time_series:
            self.response_time_series[series_name] = not self.response_time_series[series_name]

    def set_chart_type(self, chart_type: str) -> None:
        """Set the performance chart interpolation type."""
        _map = {"Smooth": "basis", "Step": "step", "basis": "basis", "step": "step"}
        if chart_type in _map:
            self.chart_type = _map[chart_type]

    def set_response_time_chart_type(self, chart_type: str) -> None:
        """Set the response time chart interpolation type."""
        _map = {"Smooth": "basis", "Step": "step", "basis": "basis", "step": "step"}
        if chart_type in _map:
            self.response_time_chart_type = _map[chart_type]

    @rx.var
    def chart_type_label(self) -> str:
        """Display label for the performance chart type radio group."""
        return "Smooth" if self.chart_type == "basis" else "Step"

    @rx.var
    def response_time_chart_type_label(self) -> str:
        """Display label for the response time chart type radio group."""
        return "Smooth" if self.response_time_chart_type == "basis" else "Step"

    def set_selected_route(self, route: str) -> None:
        self.selected_route = route

    def toggle_live_updates(self) -> None:
        """Toggle automatic live updates. Restarts polling when re-enabled."""
        self.live_updates_enabled = not self.live_updates_enabled
        if (
            self.live_updates_enabled
            and self._current_run_id
            and self.run_data is not None
            and self.run_data.status not in TERMINAL_STATUSES
            and self.run_data.status != ""
        ):
            self._is_polling = True
            self._poll_generation += 1
            return type(self).poll_progress(self._current_run_id, self._poll_generation)

    def set_poll_interval(self, value: str) -> None:
        """Set live-update poll interval. 'Off' disables live updates; '5s' etc. sets the interval."""
        if value.lower() == "off":
            self.live_updates_enabled = False
            return

        try:
            seconds = int(value.rstrip("s"))
        except (ValueError, TypeError):
            return

        self.poll_interval_seconds = seconds
        was_disabled = not self.live_updates_enabled
        self.live_updates_enabled = True

        if (
            was_disabled
            and self._current_run_id
            and self.run_data is not None
            and self.run_data.status not in TERMINAL_STATUSES
            and self.run_data.status != ""
        ):
            self._is_polling = True
            self._poll_generation += 1
            return type(self).poll_progress(self._current_run_id, self._poll_generation)

    @rx.var
    def poll_interval_value(self) -> str:
        """Current poll interval as string for the select widget ('Off' or 'Ns')."""
        if not self.live_updates_enabled:
            return "Off"
        return f"{self.poll_interval_seconds}s"

    @rx.var
    def route_names(self) -> list[str]:
        seen: set[str] = set()
        names: list[str] = []
        for stat in self.filtered_request_stats:
            if stat.name in seen:
                continue
            seen.add(stat.name)
            names.append(stat.name)
        return names

    @rx.var
    def chart_display_data(self) -> list[dict]:
        """Return chart data with optional route filter and result filter applied.

        sla_p99: flat SLA threshold line embedded in chart data (adjusts per selected route).
        No route + filter=all: raw time-series global data.
        No route + filter=passed/failed: global weighted-average pass/fail percentiles (flat).
        Route selected: time-series scaled by route traffic share; percentiles from route stats.
        """
        if not self.analytics_chart_data:
            return []

        sla = float(self.p99_threshold)
        metric_mode = self.response_time_metric_mode_effective
        result_filter = self.response_time_result_filter

        # --- No route selected ---
        if not self.selected_route:
            p50_key = _percentile_key(metric_mode, result_filter, "p50")
            p75_key = _percentile_key(metric_mode, result_filter, "p75")
            p95_key = _percentile_key(metric_mode, result_filter, "p95")
            p99_key = _percentile_key(metric_mode, result_filter, "p99")
            return [
                {
                    **d,
                    "p50": round(d.get(p50_key, 0.0), 2),
                    "p75": round(d.get(p75_key, 0.0), 2),
                    "p95": round(d.get(p95_key, 0.0), 2),
                    "p99": round(d.get(p99_key, 0.0), 2),
                    "sla_p99": sla,
                }
                for d in self.analytics_chart_data
            ]

        # --- Route selected ---
        # The backend history endpoint returns global (cross-route) percentile time-series only.
        # Per-route breakdown exists only as aggregate stats in RequestStatEntity (not per-second).
        # Using aggregate stats for every time point produces a flat horizontal line — that's the bug.
        # Fix: use the global time-series percentiles (which vary per second) for the chart,
        # and scale requests/failures by the route's traffic share. The SLA line is route-specific.
        stat = next(
            (s for s in self.filtered_request_stats if s.name == self.selected_route),
            None,
        )
        if not stat:
            return [{**d, "sla_p99": sla} for d in self.analytics_chart_data]

        total_reqs = total_fails = 0
        for s in self.filtered_request_stats:
            total_reqs += s.requests
            total_fails += s.failures
        total_reqs = total_reqs or 1
        req_fraction = stat.requests / total_reqs
        fail_fraction = (stat.failures / total_fails) if (total_fails > 0 and stat.failures > 0) else 0.0

        p50_key = _percentile_key(metric_mode, result_filter, "p50")
        p75_key = _percentile_key(metric_mode, result_filter, "p75")
        p95_key = _percentile_key(metric_mode, result_filter, "p95")
        p99_key = _percentile_key(metric_mode, result_filter, "p99")

        return [
            {
                "name": d["name"],
                "requests": round(d.get("requests", 0) * req_fraction, 2),
                "failures": round(d.get("failures", 0) * fail_fraction, 2),
                "p50": round(d.get(p50_key, 0.0), 2),
                "p75": round(d.get(p75_key, 0.0), 2),
                "p95": round(d.get(p95_key, 0.0), 2),
                "p99": round(d.get(p99_key, 0.0), 2),
                "sla_p99": sla,
            }
            for d in self.analytics_chart_data
        ]

    @rx.var
    def p99_threshold(self) -> int:
        """P99 SLA threshold (ms) from test settings, shown on the Response Time chart.

        When a route is selected: that route's exact p99_latency_ms threshold.
        When viewing all routes: the minimum threshold across all routes (strictest SLA).
        Returns 0 when config is unavailable or no thresholds are set.
        """
        if self.response_time_metric_mode_effective == "handshake":
            return 0
        if self.run_data is None or not self.run_data.config_json:
            return 0
        try:
            config = json.loads(self.run_data.config_json)
            all_routes = list(config.get("routes", []))
            for scenario in config.get("scenarios", []):
                all_routes.extend(scenario.get("routes", []))
            if not all_routes:
                return 0
            if self.selected_route:
                for route in all_routes:
                    if route.get("path", "") == self.selected_route:
                        return int(route.get("success_criteria", {}).get("p99_latency_ms") or 0)
                return 0
            # No route selected: show the strictest (minimum) threshold across all routes
            thresholds = [int(r.get("success_criteria", {}).get("p99_latency_ms") or 0) for r in all_routes]
            valid = [t for t in thresholds if t > 0]
            return min(valid) if valid else 0
        except Exception:
            return 0

    @rx.var
    def p99_label(self) -> str:
        """Formatted label for the P99 reference line."""
        t = self.p99_threshold
        if t <= 0:
            return ""
        if self.selected_route:
            return f"SLA p99: {t}ms"
        return f"min SLA p99: {t}ms"

    def _extract_back_url(self) -> str:
        """Extract back_url from URL query params, default to /analytics."""
        try:
            url = getattr(self.router, "url", None)
            if url and isinstance(url, str) and "back_url=" in url:
                qs = url.split("?", 1)[1] if "?" in url else ""
                for part in qs.split("&"):
                    if part.startswith("back_url="):
                        # URL decode the back_url (reverse of custom encoding)
                        encoded = part.split("=", 1)[1]
                        decoded = (
                            encoded.replace("%3F", "?").replace("%26", "&").replace("%2F", "/").replace("%3D", "=")
                        )
                        return decoded
        except Exception:
            pass
        return "/analytics"

    def on_mount(self):
        # Kill any ghost background task from a previous page visit.
        self._is_polling = False
        self._poll_generation += 1

        self.run_data = None
        self.request_stats = []
        self.error_events = []
        self.analytics_chart_data = []
        self.error_events_total = 0
        self.error_page = 0
        self.error_logs_page = 0
        self.selected_route = ""
        self.scenario_role_filter = ""
        self.response_time_result_filter = "all"
        self.response_time_metric_mode = "auto"

        self.back_url = self._extract_back_url()

        run_id = self.query_run_id
        if run_id:
            self.load_run_data(run_id)
            if (
                self.run_data is not None
                and self.run_data.status not in TERMINAL_STATUSES
                and self.run_data.status != ""
            ):
                self._is_polling = True
                self._poll_generation += 1
                # Capture generation at task start to avoid TOCTOU race on concurrent on_mount calls.
                generation = self._poll_generation
                return type(self).poll_progress(run_id, generation)
