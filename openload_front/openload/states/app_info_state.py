"""App info state — health metrics and runtime diagnostics."""

import asyncio
import logging

from datetime import datetime, timezone

import reflex as rx

from ..core.api.app_info_client import AppInfoAPIClient

logger = logging.getLogger(__name__)

_REFRESH_INTERVAL_SEC = 1

# Worker lifecycle → badge colour. "lost" is red rather than orange on purpose:
# a lost worker means a shard is not being generated, which invalidates the run.
_WORKER_STATUS_COLORS = {
    "idle": "gray",
    "busy": "green",
    "lost": "red",
}


def _fmt_dt(iso: str) -> str:
    """Format an ISO 8601 timestamp to 'DD-Mon-YYYY HH:MM:SS'. Returns '' on empty."""
    if not iso:
        return ""
    try:
        # Go marshals time.Time as RFC3339Nano (e.g. "2024-01-15T10:30:00.123456789Z").
        # Python < 3.11 fromisoformat only handles up to microseconds, so strip any
        # fractional-second digits before the timezone offset.
        s = iso
        dot = s.find(".")
        if dot != -1:
            tz_start = dot + 1
            while tz_start < len(s) and s[tz_start].isdigit():
                tz_start += 1
            s = s[:dot] + s[tz_start:]
        dt = datetime.fromisoformat(s.replace("Z", "+00:00"))
        return dt.astimezone(timezone.utc).strftime("%d-%b-%Y %H:%M:%S")
    except Exception:
        return iso


class AppInfoState(rx.State):
    """Holds the latest snapshot from GET /api/v1/app-info."""

    # Service health list: [{name, status, latency_ms, detail}, ...]
    services: list[dict] = []

    # Run statistics
    total_runs: int = 0
    running_runs: int = 0
    queued_runs: int = 0
    active_scheduled: int = 0
    total_scheduled: int = 0
    projects_count: int = 0
    services_count: int = 0

    # API activity last 7 days: [{day, successes, errors_4xx, errors_5xx}, ...]
    api_history: list[dict] = []
    # Top HTTP error codes last 7 days: [{code, count, color}, ...]
    api_error_codes: list[dict] = []

    # Scheduler / retention (runtime state)
    scheduler_last_retention: str = ""
    scheduler_last_purge: str = ""

    # App configuration (source of truth for enabled/days)
    cfg_host: str = ""
    cfg_port: str = ""
    cfg_s3_enabled: bool = False
    cfg_s3_endpoint: str = ""
    cfg_s3_bucket: str = ""
    cfg_retention_enabled: bool = False
    cfg_retention_days: int = 0
    cfg_max_retention_enabled: bool = False
    cfg_max_retention_days: int = 0

    # Process / resource metrics
    proc_heap_alloc_mb: float = 0.0
    proc_heap_in_use_mb: float = 0.0
    proc_sys_mb: float = 0.0
    proc_heap_pct: float = 0.0
    proc_goroutines: int = 0
    proc_num_gc: int = 0
    proc_uptime_sec: int = 0
    proc_pg_open: int = 0
    proc_pg_in_use: int = 0
    proc_pg_idle: int = 0
    proc_pg_max_open: int = 0
    proc_ch_open: int = 0
    proc_ch_in_use: int = 0
    proc_ch_idle: int = 0
    proc_ch_max_open: int = 0
    proc_s3_active: bool = False
    proc_s3_latency_ms: int = 0

    # Worker fleet (distributed load generation).
    # fleet_enabled distinguishes "coordinating a fleet with no workers yet"
    # from "not a distributed deployment" — identical if you only count workers.
    fleet_enabled: bool = False
    fleet_role: str = ""
    fleet_live_workers: int = 0
    fleet_busy_workers: int = 0
    fleet_master_pressure: float = 0.0
    fleet_master_share: float = 0.0
    fleet_active_runs: list[str] = []
    # [{id, hostname, status, run_id, shard_index, vu_count, requests, failures,
    #   pressure, heartbeat_age_sec, color, heartbeat_label}, ...]
    fleet_workers: list[dict] = []

    # Auto-refresh: on by default; user can pause it
    auto_refresh: bool = True
    # Backend-only generation counter — stops stale loops when re-enabled
    _ar_gen: int = 0

    # UI state
    is_loading: bool = True
    error: str = ""

    # ── Computed vars ────────────────────────────────────────────────────────

    @rx.var
    def proc_uptime_human(self) -> str:
        s = self.proc_uptime_sec
        if s < 60:
            return f"{s}s"
        if s < 3600:
            return f"{s // 60}m {s % 60}s"
        if s < 86400:
            h = s // 3600
            m = (s % 3600) // 60
            return f"{h}h {m}m"
        d = s // 86400
        h = (s % 86400) // 3600
        return f"{d}d {h}h"

    @rx.var
    def fleet_master_pressure_label(self) -> str:
        return f"{self.fleet_master_pressure * 100:.0f}%"

    @rx.var
    def fleet_master_share_label(self) -> str:
        # 0 means the master coordinates only — worth spelling out, because
        # "0%" next to a busy fleet otherwise looks like a misconfiguration.
        if self.fleet_master_share <= 0:
            return "coord. only"
        return f"{self.fleet_master_share * 100:.0f}%"

    @rx.var
    def proc_pg_max_open_display(self) -> str:
        return "∞" if self.proc_pg_max_open == 0 else str(self.proc_pg_max_open)

    @rx.var
    def proc_ch_max_open_display(self) -> str:
        return "∞" if self.proc_ch_max_open == 0 else str(self.proc_ch_max_open)

    # ── Internal helpers ─────────────────────────────────────────────────────

    def _apply(self, data: dict) -> None:
        """Unpack a /app-info JSON payload into state vars."""
        stats = data.get("run_stats", {})
        self.total_runs = stats.get("total", 0)
        self.running_runs = stats.get("running", 0)
        self.queued_runs = stats.get("queued", 0)
        self.active_scheduled = stats.get("active_scheduled", 0)
        self.total_scheduled = stats.get("total_scheduled", 0)
        self.projects_count = stats.get("projects", 0)
        self.services_count = stats.get("services", 0)

        raw_history = data.get("api_history") or []
        self.api_history = raw_history if isinstance(raw_history, list) else []
        # Pre-compute badge color so the template doesn't need a Var comparison
        raw_codes = data.get("api_error_codes") or []
        self.api_error_codes = (
            [{**e, "color": "red" if e.get("code", 0) >= 500 else "orange"} for e in raw_codes if isinstance(e, dict)]
            if isinstance(raw_codes, list)
            else []
        )

        sched = data.get("scheduler", {})
        self.scheduler_last_retention = _fmt_dt(sched.get("last_retention") or "")
        self.scheduler_last_purge = _fmt_dt(sched.get("last_purge") or "")

        cfg = data.get("config", {})
        self.cfg_host = cfg.get("host", "")
        self.cfg_port = cfg.get("port", "")
        self.cfg_s3_enabled = cfg.get("s3_enabled", False)
        self.cfg_s3_endpoint = cfg.get("s3_endpoint", "")
        self.cfg_s3_bucket = cfg.get("s3_bucket", "")
        self.cfg_retention_enabled = cfg.get("retention_enabled", False)
        self.cfg_retention_days = cfg.get("retention_days", 0)
        self.cfg_max_retention_enabled = cfg.get("max_retention_enabled", False)
        self.cfg_max_retention_days = cfg.get("max_retention_days", 0)

        proc = data.get("process", {})
        self.proc_heap_alloc_mb = float(proc.get("heap_alloc_mb", 0))
        self.proc_heap_in_use_mb = float(proc.get("heap_in_use_mb", 0))
        self.proc_sys_mb = float(proc.get("sys_mb", 0))
        self.proc_heap_pct = float(proc.get("heap_pct", 0))
        self.proc_goroutines = int(proc.get("goroutines", 0))
        self.proc_num_gc = int(proc.get("num_gc", 0))
        self.proc_uptime_sec = int(proc.get("uptime_sec", 0))
        self.proc_pg_open = int(proc.get("pg_open", 0))
        self.proc_pg_in_use = int(proc.get("pg_in_use", 0))
        self.proc_pg_idle = int(proc.get("pg_idle", 0))
        self.proc_pg_max_open = int(proc.get("pg_max_open", 0))
        self.proc_ch_open = int(proc.get("ch_open", 0))
        self.proc_ch_in_use = int(proc.get("ch_in_use", 0))
        self.proc_ch_idle = int(proc.get("ch_idle", 0))
        self.proc_ch_max_open = int(proc.get("ch_max_open", 0))
        self.proc_s3_active = bool(proc.get("s3_active", False))
        self.proc_s3_latency_ms = int(proc.get("s3_latency_ms", 0))

        self.services = data.get("services", [])
        self._apply_fleet(data.get("fleet") or {})

    def _apply_fleet(self, fleet: dict) -> None:
        """Unpack the worker-fleet section."""
        self.fleet_enabled = bool(fleet.get("enabled", False))
        self.fleet_role = fleet.get("role", "")
        self.fleet_live_workers = int(fleet.get("live_workers", 0))
        self.fleet_busy_workers = int(fleet.get("busy_workers", 0))
        self.fleet_master_pressure = float(fleet.get("master_pressure", 0))
        self.fleet_master_share = float(fleet.get("master_load_share", 0))

        active = fleet.get("active_runs") or []
        self.fleet_active_runs = [str(r) for r in active] if isinstance(active, list) else []

        raw = fleet.get("workers") or []
        if not isinstance(raw, list):
            self.fleet_workers = []
            return

        # Badge colour and the heartbeat label are computed here rather than in
        # the template: Reflex Vars cannot do arithmetic comparisons inline, and
        # a stale worker is exactly what an operator scans this table for.
        workers: list[dict] = []
        for w in raw:
            if not isinstance(w, dict):
                continue
            status = str(w.get("status", ""))
            age = float(w.get("heartbeat_age_sec", 0))
            failures = int(w.get("failures", 0))
            run_id = str(w.get("run_id", "") or "")
            # Comparisons resolved here, not in the template: foreach items of a
            # list[dict] are untyped Vars and `var > 0` raises TypeError at
            # compile time, taking the whole frontend down with it.
            workers.append(
                {
                    **w,
                    "color": _WORKER_STATUS_COLORS.get(status, "gray"),
                    "failures_color": "red" if failures > 0 else "gray",
                    "run_label": run_id or "—",
                    "heartbeat_label": f"{age:.0f}s ago",
                    "pressure_label": f"{float(w.get('pressure', 0)) * 100:.0f}%",
                }
            )
        self.fleet_workers = workers

    # ── Public events ────────────────────────────────────────────────────────

    def load(self):
        """On page mount: do an immediate fetch then start the auto-refresh loop."""
        self.is_loading = True
        self.error = ""
        yield  # push is_loading = True to frontend immediately

        try:
            data = AppInfoAPIClient.get_app_info()
            if not data:
                self.error = "Could not reach backend — is the service running?"
            else:
                self.error = ""
                self._apply(data)
        except Exception as exc:
            logger.error("app-info load error: %s", exc, exc_info=True)
            self.error = "Failed to load app info."
        self.is_loading = False

        # Always start the auto-refresh loop on mount (auto_refresh defaults True)
        if self.auto_refresh:
            self._ar_gen += 1
            yield AppInfoState.run_auto_refresh()

    def refresh(self):
        """Manual one-shot refresh — never disabled."""
        self.is_loading = True
        yield
        try:
            data = AppInfoAPIClient.get_app_info()
            if not data:
                self.error = "Could not reach backend."
            else:
                self.error = ""
                self._apply(data)
        except Exception as exc:
            logger.error("app-info refresh error: %s", exc, exc_info=True)
            self.error = "Failed to refresh."
        self.is_loading = False

    def toggle_auto_refresh(self):
        """Toggle the 1-second auto-refresh loop on/off."""
        self.auto_refresh = not self.auto_refresh
        if self.auto_refresh:
            self._ar_gen += 1
            yield AppInfoState.run_auto_refresh()

    @rx.event(background=True)
    async def run_auto_refresh(self):
        """
        Background loop: fetch /app-info every _REFRESH_INTERVAL_SEC seconds.

        Usehread so the blocking httpx call never touches the
        async event loop — withs asyncio.to_tout this the loop silently stalls.
        """
        # Capture generation so we can detect re-enable and exit stale loops
        async with self:
            gen = self._ar_gen

        while True:
            await asyncio.sleep(_REFRESH_INTERVAL_SEC)

            # Early-exit check (cancellation or re-enable)
            async with self:
                if not self.auto_refresh or self._ar_gen != gen:
                    return

            # Run the blocking httpx call off the event loop
            try:
                data = await asyncio.to_thread(AppInfoAPIClient.get_app_info)
            except Exception as exc:
                logger.error("auto-refresh fetch error: %s", exc)
                data = {}

            # Apply result under the state lock
            async with self:
                if not self.auto_refresh or self._ar_gen != gen:
                    return
                if data:
                    self.error = ""
                    self._apply(data)
