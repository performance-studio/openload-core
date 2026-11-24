# OpenLoad — Create Test Guide

[English](README.md) | [Русский](ru/README.md)

This directory explains how to get the most out of the **Create Test** page: every
request option, dynamic data generation, multi-step scenarios with variable
passing, token rotation, and protocol-specific settings (HTTP, WebSocket, gRPC).

## Contents

| Guide | What it covers |
|---|---|
| [create-test-guide.md](create-test-guide.md) | The full walkthrough — target URL, routes, load configuration, warmup, scheduling, and how the Planned Payload maps to the backend. |
| [template-variables.md](template-variables.md) | The `{{...}}` generators (`{{uuid}}`, `{{random_int:1:100}}`, `{{random_string:8}}`, time templates, …). Where you can use them and the gotchas. |
| [request-body.md](request-body.md) | Body content-types — `json`, `text`, `raw`, `binary`, `form-data`, `urlencoded` — and `$body_params` round-robin substitution. |
| [scenarios-and-variables.md](scenarios-and-variables.md) | Pre / main / post scenarios, **global pre/post hooks**, **extractors** (capture from responses), **injections** (reuse them), `from: "pre_hook"` dynamic path params, datasets, validators, and chaining requests. |
| [composite-runs.md](composite-runs.md) | **Composite runs** — orchestrate several **sub-runs** (mixed protocols) on one timeline with staggered starts, shared global hooks, adaptive RPS concurrency, and merged results. |
| [websocket.md](websocket.md) | WebSocket routes: message payloads, intervals, read timeouts, **token rotation on reconnect**, close frames, and passive (subscribe-only) routes. |

## The 60-second mental model

A test run is a set of **routes** (request templates) that virtual users (VUs)
hammer for a fixed duration. Around the **main** routes you can attach **pre** and
**post** scenarios that run once per VU for setup and teardown (login, create a
resource, delete it). For one-time setup (seed a database, publish topology), use
**global pre/post hooks** — they run once per *entire test*, not per VU. Any value
you **extract** from a response becomes a variable you can **inject** into later
requests — that is how you chain a real workflow.

```
global pre-hook (1×) → pre-scenario(s) → main routes (looped) → post-scenario(s) → global post-hook (1×)
   (seed topology)       (login, seed)    (the load you measure)    (cleanup)          (teardown topology)
        └── extract chat_ids ─────────────────► inject into path ────────────────────► (optionally) use
```

Need **several** workloads at once — e.g. WebSocket receivers holding connections
while an HTTP sender publishes to them, or a baseline plus a delayed spike? Turn on
**Composite** mode and add a **sub-run** per workload. They run together on one
timeline (with optional staggered starts), share the global hooks, and merge into a
single result. See [composite-runs.md](composite-runs.md).

Dynamic data comes from three places, lowest to highest setup cost:

1. **`{{...}}` templates** — generated fresh per request (UUIDs, random ints, timestamps). See [template-variables.md](template-variables.md).
2. **Multi-value params / `$body_params`** — a fixed list cycled round-robin or picked at random. See [request-body.md](request-body.md).
3. **Datasets / extracted variables** — real rows or values captured at runtime. See [scenarios-and-variables.md](scenarios-and-variables.md).
4. **Pre-hook extracted arrays** — seed once, distribute across VUs via `from: "pre_hook"` path params. See [scenarios-and-variables.md](#dynamic-path-params-from-pre-hook).

> **Tip:** the **Planned Payload** card on the Create Test page always shows the
> exact JSON that will be sent to the create-run endpoint. When in doubt, read it —
> everything in these guides shows up there.
