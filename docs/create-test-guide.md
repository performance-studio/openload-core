# Create Test — Full Walkthrough

This is the top-to-bottom tour of the Create Test page. For deep dives on specific
features, follow the cross-links to the other guides.

## 1. Pick a protocol

The tab bar selects the protocol for the run:

- **HTTP** — REST/HTTP routes (the most common).
- **WebSocket** — long-lived connections and message exchange. See [websocket.md](websocket.md).
- **gRPC** — unary gRPC calls (see [gRPC](#grpc) below).

## 2. Scenario config — target URL & test name

- **Main URL** — the base host for the scenario, e.g. `https://api.example.com`.
  Route paths are appended to it.
- **Test Name** — the human-readable label for the run (main scenario only).
- **Project / Service** — required on the main scenario; the run is filed under them.

Each **scenario** (main, and any pre/post) has its own URL, so a `pre` login step can
target a different host than the main load. See
[scenarios-and-variables.md](scenarios-and-variables.md).

### Global Pre/Post Hooks (one-shot)

In addition to per-VU pre/post scenarios, you can enable **global hooks** — HTTP
calls that run exactly **once** for the entire test (not per-VU). Toggle them in
the scenario bar when the **Main** scenario is selected.

| Hook | When | Failure behaviour |
|---|---|---|
| **Global Pre-Hook** | Before any VU starts | Aborts the entire test |
| **Global Post-Hook** | After all VUs finish | Non-fatal (warning only) |

Each hook has its own **target URL**, **timeout**, and one or more **HTTP routes**
with extractors. Variables extracted in the pre-hook are available to all VUs — use
them in main routes as `{{var}}` or with `from: "pre_hook"` in path params.

See the full guide: [scenarios-and-variables.md#global-prepost-hooks-one-shot-setupteardown](scenarios-and-variables.md#global-prepost-hooks-one-shot-setupteardown).

## 3. Dataset source (optional)

Attach a completed **dataset** so each VU starts with a unique data row; reference
columns as `{{column_name}}` in any route. See
[scenarios-and-variables.md](scenarios-and-variables.md#datasets--one-unique-row-per-vu).

## 4. Routes

A **route** is one request template. Add as many as you like; each VU executes them
according to their **Weight**.

Per-route options:

| Field | Meaning |
|---|---|
| **Path** | Path below the Main URL, e.g. `/v1/health`. May contain `{placeholders}`. |
| **Path Parameters** | Test values for `{placeholders}`; supports multi-value lists. |
| **Method** | HTTP verb. |
| **Protocol / HTTP Version** | Override the scheme / HTTP version for this route (default: inherit). |
| **Weight** | Relative execution share. A route with weight `300` runs ~3× as often as one with `100`. |
| **Expected Status** | The status that counts as success (e.g. `200`). |
| **P99 Max RT (ms)** | SLA: the route passes if its p99 latency stays under this. |
| **Request Timeout (ms)** | Per-request timeout. `0` = default (10s). |
| **Query Params / Headers** | Key/value pairs; support `{{...}}` and multi-value lists. |
| **Body** | Request body — see [request-body.md](request-body.md). |
| **Extract / Inject / Validate** | Capture and reuse values, assert content — see [scenarios-and-variables.md](scenarios-and-variables.md). |

Dynamic data: use [`{{...}}` templates](template-variables.md) for random values,
multi-value params or [`$body_params`](request-body.md) for fixed lists, and
[extractors/injections](scenarios-and-variables.md) to chain requests.

## 5. Load configuration

Shared across all scenarios.

- **Load Profile** — a preset that fills in load/ramp/duration. Presets:

  | Profile | Load value | Ramp-up | Duration |
  |---|---|---|---|
  | `smoke` | 10 | 10s | 60s |
  | `baseline` | 50 | 60s | 300s |
  | `load` | 100 | 120s | 900s |
  | `stress` | 200 | 180s | 1200s |
  | `spike` | 300 | 15s | 180s |
  | `soak` | 50 | 300s | 7200s |
  | `custom` | *(you set everything)* | | |

- **Load Mode**
  - `workers` — N concurrent virtual users, each looping the routes.
  - `rps` — target a fixed requests-per-second rate (HTTP only; WebSocket uses workers).
- **Workers / Target RPS** — the value for the chosen mode.
- **Max Concurrency** (`rps` only) — the in-flight request ceiling used to reach the
  target rate. Blank = one worker per unit of Target RPS (a 1s per-request latency
  budget). This ceiling is **adaptive**: the backend seeks it but automatically backs
  off when the load generator is under memory/CPU pressure and probes back up when it
  clears, so a big value can't exhaust the generator. If a run lands under its target
  RPS, the generator lacked headroom — add resources or lower the target rather than
  just raising this. See [composite-runs.md](composite-runs.md#rps-concurrency--autoscaling).
- **Ramp-Up Seconds** — time budget to reach full load. Workers start staggered across
  this window (the first worker starts immediately, so there is no dead time at the
  start). `0` = all at once.
- **Duration Seconds** — how long the main routes loop.

## 6. Warmup (optional)

Enable **Warmup** to run requests at a low rate *before* metrics start, so connection
pools and TLS sessions are established and the measured window isn't skewed by
cold-start latency.

- **Warmup Duration (seconds)** — length of the warmup phase.
- **Warmup RPS / Workers** — rate during warmup (leave blank for auto: roughly the
  greater of 2 or 10% of the main load).

## 7. Composite runs (optional)

Toggle **Composite** at the top of the page to run **several sub-runs together** on
one timeline — mixed protocols, independent load, optional staggered starts, shared
global hooks, and merged results. Each protocol tab then edits the **active
sub-run**. This is the full guide: [composite-runs.md](composite-runs.md).

## 8. Run type — single or scheduled

- **single** — runs once, immediately (creates a run draft you then start).
- **scheduled** — runs on a **cron** schedule. Provide a standard 5-field cron
  expression, e.g. `0 0 * * *` (daily at midnight). The field validates as you type.

## 9. Planned Payload & importing

- The **Planned Payload** card shows the exact JSON sent to the create-run endpoint —
  the source of truth for everything configured above. Read it to confirm a body,
  template, or injection landed the way you expect.
- **Import payload from clipboard** — paste a Planned Payload (copied from any run's
  detail page) to pre-fill the whole form. Great for cloning or tweaking a past run.

## 10. Submit

- **Create Run Draft** (or **Save Changes** when editing a scheduled run) validates the
  form and creates the run. The response appears below the button.

---

## gRPC

gRPC routes call a single method per route.

| Field | Meaning |
|---|---|
| **Path** | Fully-qualified method, `/package.Service/Method`. |
| **Encoding** | `json` (grpc-gateway / Envoy / JSON codec) or `protobuf` (native gRPC via server reflection). |
| **Body Payload** | The request message as JSON. |
| **Headers** | gRPC metadata. |
| **P99 Max RT / Timeout** | SLA latency target and per-call timeout. |

Extractors and injections work the same as HTTP, letting you chain gRPC calls.

---

## Troubleshooting

- **My body isn't being sent the way I typed it.** Confirm the **Body Content-Type**
  matches your intent — `json` is parsed as JSON, `text`/`raw` are sent verbatim,
  `form-data`/`urlencoded` use the **Fields** editor (not the text area). See
  [request-body.md](request-body.md).
- **An injected/extracted variable is empty.** Check ordering (`pre → main → post`),
  that the variable names match exactly (no spaces), and that the extractor rule
  actually matches the response. See [scenarios-and-variables.md](scenarios-and-variables.md).
- **`{{...}}` shows up literally in the request.** It is either misspelled, contains a
  space, or is an undefined variable name. See [template-variables.md](template-variables.md#gotchas).
- **WebSocket shows no activity / reconnect storms.** Review Read Timeout and whether
  the route should be passive. See [websocket.md](websocket.md).
