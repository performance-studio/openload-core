# Composite Runs & Sub-Runs

A **composite run** orchestrates several independent load tests — the **sub-runs** —
as a single test. Each sub-run is a full test in its own right (its own protocol,
target, routes, load profile, and per-VU scenarios), and they execute **together**
under one run ID, sharing one set of global hooks and one merged result.

Use a composite run when a realistic scenario is really *several* concurrent
workloads at once, e.g.:

- WebSocket **receivers** holding connections open **while** an HTTP **sender**
  publishes messages to them.
- A steady HTTP **baseline** with a **spike** sub-run that starts a minute later.
- Mixed protocols hitting the same system (gRPC writes + HTTP reads) in one run so
  the graphs line up on a single timeline.

> The single-source-of-truth for what will be sent is the **Composite Payload
> Preview** card on the Create Test page. Everything below shows up there.

---

## Enabling composite mode

Toggle **Composite** at the top of the Create Test page. When you turn it **on**,
your current form is captured as **Sub-run 1**, and a sub-run tab bar + timeline
appears. Turning it **off** restores a single-scenario run from the active sub-run.

The protocol tabs (HTTP / gRPC / WebSocket) now edit **the active sub-run**. Switch
sub-runs with the sub-run pills; the form re-loads that sub-run's configuration.

---

## Anatomy of a sub-run

Each sub-run carries its **own** copy of everything a normal run has:

| Field | Notes |
|---|---|
| **Name** | Label used to disambiguate merged metrics (see [Merged results](#merged-results)). Keep names unique. |
| **Kind** | `http`, `websocket`, or `grpc` — set by which protocol tab you edit. Sub-runs may mix protocols. |
| **Target URL** | Independent per sub-run. |
| **Load mode / value** | `workers` or `rps`, with its own value. WebSocket is always `workers`. |
| **Max Concurrency** | RPS only — in-flight ceiling; see [RPS concurrency & autoscaling](#rps-concurrency--autoscaling). |
| **Ramp-Up / Duration** | Independent per sub-run. |
| **Warmup** | Independent per sub-run. |
| **Start after** | Delay (seconds) from composite start before this sub-run begins — see [Staggered starts](#staggered-starts). |
| **Routes** | Full route list, edited in the protocol tab. |
| **Scenarios** | Per-VU pre/post scenarios, edited as usual. |

What sub-runs **share** (set once, at the composite level, not per sub-run):

- **Global pre/post hooks** — run once for the *entire composite*, before the first
  sub-run starts and after the last one finishes. See [Shared global hooks](#shared-global-hooks).
- **Dataset** — the attached dataset rows are handed to every sub-run; each sub-run's
  VU-N gets `rows[N % len]` independently.

---

## Staggered starts

**Start after** (`start_after_seconds`) delays a sub-run relative to the composite
start. The timeline strip visualises each sub-run's offset, duration, and warmup so
you can see the overlap at a glance.

```
t=0s   ├─ receivers (ws, workers=500, 300s) ─────────────────────────────┤
t=30s          ├─ sender (http, rps=200, 240s) ──────────────────────────┤
        ▲ receivers connect and settle first, then the sender starts publishing
```

- A sub-run with **Start after = 0** begins immediately.
- Delayed sub-runs wait on the composite context, so cancelling/stopping the run
  also cancels a not-yet-started sub-run cleanly.
- The composite's reported **duration** is the furthest `start_after + warmup +
  duration` across all sub-runs — the whole test runs until the last arm finishes.

---

## Reordering & managing sub-runs

On each sub-run pill:

- **◀ / ▶** move the sub-run earlier/later in the list (disabled at the ends). The
  active tab follows the sub-run you moved, so you keep editing the same arm.
- **✕** removes the sub-run (disabled when only one remains).
- **+ Add sub-run** appends a fresh sub-run and switches to it.

Order is presentational (it drives tab/legend/merge ordering); actual timing is
governed by **Start after**, not list position.

---

## Shared global hooks

Global **pre**/**post** hooks belong to the composite as a whole, not to any one
sub-run:

| Hook | When | Failure |
|---|---|---|
| **Global Pre-Hook** | Once, before *any* sub-run starts | Aborts the entire composite (if *Abort on failure* is set) |
| **Global Post-Hook** | Once, after *all* sub-runs finish | Non-fatal (logged as a warning) |

Variables the pre-hook **extracts** are available to **every** sub-run — both as
`{{var}}` template values and via `from: "pre_hook"` references in path params,
body, headers, and query params. A classic pattern: the pre-hook seeds topology
(create chats, capture their IDs as an array), then a WebSocket sub-run distributes
those IDs round-robin across its VUs while an HTTP sub-run posts to them.

> Round-robin selection of a pre-hook array is **isolated per run**: each composite
> run (and each concurrent run elsewhere) starts its distribution at the first
> element, so two runs never perturb each other's spread.

The post-hook runs on a **detached context**, so cleanup still executes even if the
run was stopped early. See the full hook mechanics in
[scenarios-and-variables.md](scenarios-and-variables.md#global-prepost-hooks-one-shot-setupteardown).

---

## RPS concurrency & autoscaling

For an `rps` sub-run (or a plain non-composite HTTP RPS run), **Target RPS** is the
rate you want and **Max Concurrency** is the *ceiling* on in-flight requests used to
reach it.

RPS mode is closed-loop: a pool of workers each wait on the rate limiter, then issue
a blocking request. The target is only reachable while `latency < workers / RPS`
seconds — too few workers and the run silently lands under target. So the pool is
sized to Max Concurrency (blank ⇒ one worker per unit of Target RPS, a 1s latency
budget).

That ceiling is **adaptive**. Rather than pinning a huge pool that can exhaust the
load generator itself, the backend seeks the requested ceiling but **backs off**
when the *generator* is under memory/CPU pressure, then **probes back up** once
pressure clears (an AIMD controller). Concretely:

- Under pressure the live worker count is halved toward a floor (~10% of the
  ceiling), so the generator stops thrashing instead of OOM-ing.
- After a short cooldown, it steps back up toward your Max Concurrency while
  headroom allows.
- Parked workers are not torn down — they resume with their per-VU state intact — so
  scaling down and back up does not reset variables or datasets.

The upshot: set Max Concurrency to the ceiling you *want*; the run chases it when it
can and self-throttles when it can't, keeping measurements trustworthy. If a run
lands under target, the generator lacked the headroom — give it more resources or a
lower target, don't just raise the ceiling.

---

## Merged results

The composite produces **one** result. To keep sub-runs distinguishable, route
paths and error events are **prefixed with the sub-run name**:

```
receivers::/ws/subscribe
sender::/v1/messages
```

- **Routes / SLA** — each sub-run's routes appear under its prefix; SLA pass/fail
  counts are summed across sub-runs.
- **History timeline** — per-second points are merged by timestamp: request/failure
  counts and user counts add up; latency samples are pooled. This is why a shared
  timeline is the point of a composite run.
- **Live progress** — the run detail page shows a single merged snapshot while the
  test is in flight; completed sub-runs are folded in as they finish.
- **Status** — the composite is `FAILED` if any sub-run errored or failed its SLA;
  otherwise `COMPLETED`.

Because names drive the prefixes, **give every sub-run a distinct name** — two
sub-runs sharing a name will have their metrics merged together.

---

## Validation & submitting

- **All** sub-runs are validated on submit (not just the active one); errors are
  reported per sub-run (`Sub-run 'sender': …`).
- The **Composite Payload Preview** card shows the full JSON — every sub-run plus
  the shared global hooks — exactly as it will be submitted.
- Composite runs can be **single** or **scheduled** like any other run.

### Scheduled composite runs

Scheduled composite runs store the full `sub_runs` configuration as JSON alongside
the cron expression. When the scheduler ticks, it rehydrates the sub-runs and
dispatches them through the same composite runner pipeline.

> **Migration note:** The `SubRun` struct fields are serialised as JSON. If new
> fields are added to `SubRunRequest` in a future release, existing scheduled
> composite runs will use zero-value defaults for those fields on the next tick
> (Go's `json.Unmarshal` default). No data loss occurs, but re-saving a scheduled
> run created before the field was added will preserve only the fields known at
> save time. Plan explicit migration if a new field is required rather than
> optional.

---

## Troubleshooting

- **A sub-run's metrics are missing or lumped in with another.** Two sub-runs share
  a name — names become the `name::path` prefix and identical names merge. Rename.
- **A delayed sub-run never ran.** Its **Start after** exceeded the composite
  window, or the run was stopped before it began. Check the timeline strip.
- **An RPS sub-run under-shot its Target RPS.** The generator hit its resource
  ceiling and the autoscaler throttled to protect the run — raise generator
  resources or lower the target, not just Max Concurrency. See
  [RPS concurrency & autoscaling](#rps-concurrency--autoscaling).
- **A `from: "pre_hook"` value is empty in a sub-run.** The pre-hook extractor
  didn't capture it, or the variable name doesn't match. Pre-hook vars are shared to
  all sub-runs, so fix it once in the global pre-hook. See
  [scenarios-and-variables.md](scenarios-and-variables.md#dynamic-path-params-from-pre-hook).
