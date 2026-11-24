# Standalone GitLab CI CLI

[English](cli.md) | [Русский](ru/cli.md)

`openloadctl` generates load directly on the current machine. It does not contact an OpenLoad backend.

One CLI process executes one plan. It needs no database, UI, Kubernetes cluster, or OpenLoad worker fleet.

## Build

```sh
go build -o bin/openloadctl ./cmd/openloadctl
./bin/openloadctl version
```

## Configuration

Copy `examples/cli/openload-run.json` and set `version` to `1`.

The run format uses the backend `CreateRunRequest` fields. It supports HTTP, gRPC, WebSocket, and composite plans.

Standalone mode rejects database-backed datasets and sequence plans. The sequence runner is not implemented.

Use `${VARIABLE_NAME}` for environment values. Missing variables fail validation.

```sh
export TARGET_URL="https://service.example.internal"
export TARGET_API_TOKEN="secret"
openloadctl validate --config openload-run.json
```

Do not commit target credentials. The default reports omit request headers and bodies.

## Execute

```sh
openloadctl run \
  --config openload-run.json \
  --thresholds thresholds.yaml \
  --output-dir artifacts
```

Progress goes to standard error. The final summary goes to standard output.

The command writes:

- `openload-report.json`: metrics, history, redacted errors, and generator warnings.
- `openload-junit.xml`: a GitLab JUnit report.
- `openload.env`: GitLab dotenv values.

Exit codes:

- `0`: execution and thresholds passed.
- `1`: execution, SLA, or thresholds failed.
- `2`: arguments or configuration are invalid.
- `3`: report creation failed.
- `4`: execution timed out or was interrupted.

## Thresholds

```yaml
version: 1
min_requests: 1000
max_failure_ratio: 0.01
max_p95_ms: 500
routes:
  /health:
    min_requests: 500
    max_failure_ratio: 0.005
    max_p95_ms: 400
```

A missing route or required metric fails evaluation.

## GitLab runner resources

The runner supplies all load-generation CPU, memory, network, and ephemeral ports.

Use a dedicated runner for measured results. Other jobs can distort throughput and latency.

Increase `load_value` only after checking runner pressure. `max_concurrency` caps the worker pool in RPS mode.

The JSON report records CPU count, `GOMAXPROCS`, resource pressure, and achieved load.

High generator pressure invalidates performance conclusions. Use a larger runner or reduce the plan.

The first release does not coordinate multiple GitLab runners. It does not use OpenLoad fleet workers.

See `examples/cli/.gitlab-ci.yml` for a complete job.
