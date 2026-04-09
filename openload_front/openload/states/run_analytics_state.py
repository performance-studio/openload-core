import reflex as rx

from ..core.entities import (
    HistoryData,
    RequestStat,
    Run,
    ErrorEvent,
    AggregatedErrorItem,
)
from ..core.services.analytics_service import (
    get_analytics_chart_data,
    get_error_events,
    get_history_data,
    get_request_stats,
    get_run,
)
from ..shared.utils.formatting import format_datetime, format_json


class RunAnalyticsState(rx.State):
    _current_run_id: str = ""
    run_data: Run | None = None
    history_data: list[HistoryData] = []
    request_stats: list[RequestStat] = []
    error_events: list[ErrorEvent] = []
    analytics_chart_data: list[dict] = []
    _loading: bool = False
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

    @rx.var
    def query_run_id(self) -> str | None:
        """Extract run_id from URL query params."""
        # Try router.url (object with params dict)
        try:
            url = getattr(self.router, "url", None)
            if url and hasattr(url, "params"):
                params = getattr(url, "params")
                if isinstance(params, dict):
                    val = params.get("run_id")
                    if val:
                        if isinstance(val, list) and val:
                            val = val[0]
                        return str(val)
            # Also try parsing url as a string
            if url and isinstance(url, str) and "run_id=" in url:
                qs = url.split("?", 1)[1] if "?" in url else ""
                for part in qs.split("&"):
                    if part.startswith("run_id="):
                        return part.split("=", 1)[1]
        except Exception:
            pass

        # Next: router.query_params (some Reflex versions / client shapes)
        try:
            if hasattr(self.router, "query_params"):
                params = self.router.query_params
                if isinstance(params, dict):
                    val = params.get("run_id")
                    if val:
                        if isinstance(val, list) and val:
                            val = val[0]
                        if val:
                            return str(val)
        except Exception:
            pass

        # Fallback: parse raw pathname for query string
        try:
            if hasattr(self.router, "pathname"):
                pathname = self.router.pathname
                if "?" in str(pathname):
                    query_string = str(pathname).split("?", 1)[1]
                    for param in query_string.split("&"):
                        if "=" in param:
                            k, v = param.split("=", 1)
                            if k.strip() == "run_id" and v:
                                return v
        except Exception:
            pass

        return None

    def load_run_data(self, run_id: str) -> None:
        self._loading = True
        self._current_run_id = run_id
        self.selected_route = ""

        self.run_data = get_run(run_id)
        self.history_data = get_history_data(run_id)
        self.request_stats = get_request_stats(run_id)
        self.error_events = get_error_events(run_id)
        self.analytics_chart_data = get_analytics_chart_data(self.history_data)

        self._loading = False

    @rx.var
    def loaded_run_data(self) -> bool:
        """Check if we have run data from either run_data or request_stats."""
        # If we have explicit run_data, we're loaded
        if self.run_data is not None:
            return True
        # If we have request_stats, we can show data from there
        if self.request_stats and len(self.request_stats) > 0:
            return True
        return False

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
        weighted_sum = sum(
            s.median * s.requests for s in (self.request_stats or [])
        )
        return weighted_sum / total if total > 0 else 0.0

    @rx.var
    def avg_time(self) -> float:
        if self.run_data is not None:
            return self.run_data.avg_time

        total = self.total_requests
        if total <= 0:
            return 0.0
        weighted_sum = sum(
            s.avg * s.requests for s in (self.request_stats or [])
        )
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
        """Count errors by HTTP status code."""
        breakdown: dict[int, int] = {}
        for event in (self.error_events or []):
            code = event.status_code
            breakdown[code] = breakdown.get(code, 0) + 1
        return breakdown

    @rx.var
    def error_status_items(self) -> list[tuple[int, int]]:
        """Error status breakdown as list of tuples for iteration."""
        return list(self.error_status_breakdown.items())

    @rx.var
    def aggregated_errors(self) -> list[AggregatedErrorItem]:
        """Aggregate errors by timestamp, method, path, and status code."""
        agg = {}
        for evt in (self.error_events or []):
            key = (int(evt.timestamp), evt.route_method, evt.route_path, evt.status_code)
            if key not in agg:
                agg[key] = {
                    "timestamp": int(evt.timestamp),
                    "method": evt.route_method,
                    "path": evt.route_path,
                    "status_code": evt.status_code,
                    "count": 0,
                    "total_time": 0.0,
                }
            agg[key]["count"] += 1
            agg[key]["total_time"] += evt.response_time_ms

        # Convert to AggregatedErrorItem objects and sort by timestamp
        result = [
            AggregatedErrorItem(
                timestamp=v["timestamp"],
                count=v["count"],
                method=v["method"],
                path=v["path"],
                status_code=v["status_code"],
                avg_response_time_ms=v["total_time"] / v["count"],
            )
            for v in agg.values()
        ]
        result.sort(key=lambda x: x.timestamp)
        return result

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
    def created_at_formatted(self) -> str:
        """Return created_at formatted as 'HH:MM:SS DD mon YYYY'."""
        if (
            self.run_data is None
            or not self.run_data.created_at
        ):
            return ""
        try:
            from datetime import datetime
            dt = datetime.fromisoformat(
                self.run_data.created_at.replace("Z", "+00:00")
            )
            return dt.strftime("%H:%M:%S %-d %b %Y").lower()
        except Exception:
            return self.run_data.created_at

    @rx.var
    def started_at_formatted(self) -> str:
        """Return started_at formatted as 'HH:MM:SS DD mon YYYY', fallback to created_at."""
        if self.run_data is None:
            return ""
        # Prefer started_at if available, fallback to created_at
        timestamp = self.run_data.started_at or self.run_data.created_at
        return format_datetime(timestamp) if timestamp else ""

    @rx.var
    def ended_at_formatted(self) -> str:
        """Return ended_at formatted as 'HH:MM:SS DD mon YYYY'."""
        if self.run_data is None or not self.run_data.ended_at:
            return ""
        return format_datetime(self.run_data.ended_at)

    @rx.var
    def planned_payload_json(self) -> str:
        """Return config_json formatted as pretty-printed JSON."""
        if self.run_data is None or not self.run_data.config_json:
            return ""
        return format_json(self.run_data.config_json)

    def navigate_to_repeat_test(self):
        """Navigate to /create-test with repeat_run_id query param."""
        return rx.redirect(f"/create-test?repeat_run_id={self._current_run_id}")

    def cancel_run(self):
        """Cancel the running test."""
        from ..core.api import AnalyticsAPIClient
        result = AnalyticsAPIClient.cancel_run(self._current_run_id)
        if result:
            self.load_run_data(self._current_run_id)
            yield rx.toast("Test stop requested", duration=3)
        else:
            yield rx.toast("Failed to stop test", duration=3)

    def delete_run(self):
        """Delete the run."""
        from ..core.api import AnalyticsAPIClient
        result = AnalyticsAPIClient.delete_run(self._current_run_id)
        if result:
            yield rx.toast("Run deleted", duration=3)
            yield rx.redirect("/analytics")
        else:
            yield rx.toast("Failed to delete run", duration=3)

    def toggle_series(self, series_name: str) -> None:
        """Toggle visibility of a series in the performance chart."""
        if series_name in self.performance_series:
            self.performance_series[series_name] = (
                not self.performance_series[series_name]
            )

    def toggle_response_time_series(self, series_name: str) -> None:
        """Toggle visibility of a series in the response time chart."""
        if series_name in self.response_time_series:
            self.response_time_series[series_name] = (
                not self.response_time_series[series_name]
            )

    def set_chart_type(self, chart_type: str) -> None:
        """Set the performance chart interpolation type (basis or step)."""
        if chart_type in ["basis", "step"]:
            self.chart_type = chart_type

    def set_response_time_chart_type(self, chart_type: str) -> None:
        """Set the response time chart interpolation type (basis or step)."""
        if chart_type in ["basis", "step"]:
            self.response_time_chart_type = chart_type

    def set_selected_route(self, route: str) -> None:
        self.selected_route = route

    @rx.var
    def route_names(self) -> list[str]:
        return [s.name for s in (self.request_stats or [])]

    @rx.var
    def chart_display_data(self) -> list[dict]:
        """Return chart data: global time-series or flat route aggregate."""
        if not self.selected_route or not self.analytics_chart_data:
            return self.analytics_chart_data
        stat = next(
            (s for s in self.request_stats if s.name == self.selected_route),
            None,
        )
        if not stat:
            return self.analytics_chart_data
        n = len(self.analytics_chart_data)
        rps = stat.requests / n if n > 0 else 0
        fps = stat.failures / n if n > 0 else 0
        return [
            {
                "name": d["name"],
                "requests": round(rps, 2),
                "failures": round(fps, 2),
                "p50": round(stat.p50, 2),
                "p75": round(stat.p75, 2),
                "p95": round(stat.p95, 2),
                "p99": round(stat.p99, 2),
            }
            for d in self.analytics_chart_data
        ]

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
                        decoded = encoded.replace('%3F', '?').replace('%26', '&').replace('%2F', '/').replace('%3D', '=')
                        return decoded
        except Exception:
            pass
        return "/analytics"

    def on_mount(self):
        # Extract back_url from params
        self.back_url = self._extract_back_url()

        run_id = self.query_run_id
        if run_id:
            self.load_run_data(run_id)
