"""Exercise a real backend and UI release pair through Docker Compose."""

import json
import os
from pathlib import Path
import socket
import subprocess
import time
from urllib.error import HTTPError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
PROJECT = f"openload-integration-{os.getpid()}"


def free_port() -> int:
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


BACKEND_PORT = int(os.getenv("INTEGRATION_BACKEND_PORT", free_port()))
FRONTEND_PORT = int(os.getenv("INTEGRATION_FRONTEND_PORT", free_port()))
BACKEND = f"http://127.0.0.1:{BACKEND_PORT}"
MCP_PORT = int(os.getenv("INTEGRATION_MCP_PORT", free_port()))
MCP = f"http://127.0.0.1:{MCP_PORT}/mcp"


def compose(*args: str, check: bool = True) -> subprocess.CompletedProcess:
    return subprocess.run(
        ["docker", "compose", "--project-name", PROJECT, "-f", "docker-compose.yaml", "-f", "deployment/fleet.yaml", *args],
        cwd=ROOT,
        check=check,
        text=True,
        capture_output=True,
    )


def api(path: str, method: str = "GET", payload=None, timeout: int = 30, authenticated: bool = True):
    body = None if payload is None else json.dumps(payload).encode()
    headers = {"Content-Type": "application/json"}
    if authenticated:
        headers["Authorization"] = "Bearer integration-api-token"
    request = Request(
        BACKEND + path,
        data=body,
        method=method,
        headers=headers,
    )
    try:
        with urlopen(request, timeout=timeout) as response:
            content = response.read()
    except HTTPError as error:
        raise RuntimeError(f"{method} {path}: {error.code} {error.read().decode()}") from error
    return json.loads(content) if content else None


def wait_for(check, description: str, timeout: int = 90):
    deadline = time.monotonic() + timeout
    last_error = None
    while time.monotonic() < deadline:
        try:
            result = check()
            if result:
                return result
        except Exception as error:  # Readiness checks expect temporary connection failures.
            last_error = error
        time.sleep(2)
    raise RuntimeError(f"Timed out waiting for {description}: {last_error}")


def ready() -> bool:
    api("/health")
    with urlopen(f"http://127.0.0.1:{FRONTEND_PORT}/", timeout=5) as response:
        return b"OpenLoad" in response.read()


def run() -> None:
    environment = os.environ.copy()
    environment.update(
        COMPOSE_PROFILES="local-storage",
        OPENLOAD_BACKEND_IMAGE=os.getenv("OPENLOAD_BACKEND_IMAGE", "openload-core"),
        OPENLOAD_UI_IMAGE=os.getenv("OPENLOAD_UI_IMAGE", "openload-ui-reflex"),
        OPENLOAD_RELEASE_TAG=os.getenv("OPENLOAD_RELEASE_TAG", "integration"),
        OPENLOAD_API_TOKEN="integration-api-token",
        BACKEND_API_TOKEN="integration-api-token",
        OPENLOAD_FLEET_TOKEN="integration-fleet-token",
        OPENLOAD_MCP_ADDR=":8183",
        OPENLOAD_MCP_TOKEN="integration-mcp-token",
        OPENLOAD_MCP_READ_ONLY="false",
        MCP_PORT=str(MCP_PORT),
        BACKEND_PORT=str(BACKEND_PORT),
        FRONTEND_PORT=str(FRONTEND_PORT),
        FRONTEND_WS_PORT=str(free_port()),
    )
    os.environ.update(environment)
    compose("up", "-d", "--scale", "openload-worker=1")
    wait_for(ready, "backend and UI readiness")
    wait_for(
        lambda: api("/api/v1/app-info")["fleet"]["live_workers"] >= 1,
        "worker registration",
    )
    try:
        api("/api/v1/projects", authenticated=False)
    except RuntimeError as error:
        assert "401" in str(error), error
    else:
        raise AssertionError("Unauthenticated API request was accepted")

    suffix = str(time.time_ns())
    project_iid = f"integration-{suffix}"
    service_iid = "health"
    api(
        "/api/v1/projects",
        "POST",
        {"iid": project_iid, "name": "Integration", "description": "release check", "meta": {}},
    )
    api(
        f"/api/v1/projects/{project_iid}/services",
        "POST",
        {
            "iid": service_iid,
            "name": "Backend health",
            "protocol": "http",
            "http_base_url": "http://openload-backend:8182",
            "http_urls": [{"method": "GET", "path": "/health"}],
        },
    )
    mcp = subprocess.run(
        ["go", "run", "./integration/mcp_smoke.go", MCP, "integration-mcp-token", project_iid, service_iid],
        cwd=ROOT, check=True, text=True, capture_output=True,
    )
    print(mcp.stdout.strip())
    run = api(
        "/api/v1/runs",
        "POST",
        {
            "name": "Integration smoke run",
            "kind": "http",
            "target_url": "http://openload-backend:8182",
            "load_profile": "constant",
            "load_mode": "workers",
            "load_shape": {"load_value": 4, "ramp_up_seconds": 0, "duration_seconds": 2},
            "project_iid": project_iid,
            "service_iid": service_iid,
            "routes": [
                {
                    "method": "GET",
                    "path": "/health",
                    "weight": 1,
                    "success_criteria": {"expected_status_code": 200, "p99_latency_ms": 10000},
                }
            ],
        },
    )
    run_id = run["run_id"]

    def completed():
        current = api(f"/api/v1/runs/{run_id}")
        return current if current["status"] in {"COMPLETED", "COMPLETED_WITH_ERRORS", "FAILED", "STOPPED"} else None

    final = wait_for(completed, f"run {run_id} completion", timeout=120)
    shard_response = api(f"/api/v1/runs/{run_id}/shards")
    assert final["status"] == "COMPLETED", {"run": final, "shards": shard_response}
    assert final["total_requests"] > 0, final
    progress = api(f"/api/v1/runs/{run_id}/progress")
    assert progress["run_id"] == run_id
    stats = api(f"/api/v1/runs/{run_id}/request-stats")
    assert stats and stats[0]["requests"] > 0
    assert shard_response["distributed"] is True, shard_response
    assert shard_response["shards"], shard_response
    history = wait_for(
        lambda: api(f"/api/v1/runs/{run_id}/history"),
        f"run {run_id} history",
        timeout=30,
    )
    internal = compose(
        "exec",
        "-T",
        "openload-frontend",
        "curl",
        "-fsS",
        "http://openload-backend:8182/health",
    )
    assert '"healthy"' in internal.stdout
    print(
        f"Integration passed: run={run_id}, requests={final['total_requests']}, "
        f"stats={len(stats)}, history={len(history)}, shards={len(shard_response['shards'])}"
    )


def main() -> None:
    try:
        run()
    except Exception:
        logs = compose("logs", "--tail=200", check=False)
        print(logs.stdout)
        print(logs.stderr)
        raise
    finally:
        compose("down", "-v", "--remove-orphans", check=False)


if __name__ == "__main__":
    main()
