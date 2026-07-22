# Scenarios, Variables & Chaining Requests

Real load tests are rarely a single endpoint. You log in, get a token, create a
resource, exercise it under load, then clean up. OpenLoad models this with
**scenarios** plus **extractors** and **injections** that pass values between
requests.

## Scenario roles: pre / main / post

A test has one **main** scenario (the routes you actually measure) and any number of
**pre** and **post** scenarios, managed from the scenario tab bar on the Create Test
page.

| Role | When it runs | Typical use |
|---|---|---|
| `pre` | Once per VU, **before** the main loop | Log in, fetch a token, seed a record |
| `main` | Looped for the **entire run duration** | The load you want to measure |
| `post` | Once per VU, **after** the main loop ends | Delete seeded records, log out |

Each scenario can have its **own target URL** (e.g. auth service vs API gateway) and
its own routes. Pre/post routes can be HTTP **or** WebSocket.

Execution order per VU:

```
pre routes (in order) → main routes (looped) → post routes (in order)
```

Variables captured anywhere upstream are visible downstream — `pre` → `main` → `post`.

## Extractors — capture a value from a response

An **extractor** pulls a value out of a response and stores it in a named variable.

| Field | Meaning |
|---|---|
| **Source** | `body` (JSONPath or regex on the JSON body), `header` (regex on one header), or `status` (the HTTP status code as a string) |
| **Rule** | The JSONPath or regex (see below) |
| **Variable name** | The name to store it under — letters, digits, underscores, no spaces |

**Rule examples**

| Source | Rule | Captures |
|---|---|---|
| `body` | `$.id` | top-level `id` field |
| `body` | `$.data.token` | nested `data.token` |
| `body` | `token=([^&]+)` | regex capture group 1 |
| `header` | `Bearer (.+)` | the token out of an `Authorization` header |
| `status` | *(rule ignored)* | the status code, e.g. `"200"` |

> **Pitfalls:** two extractors with the same variable name on one route — the last one
> wins. Spaces in variable names silently break injection. Pick unique, descriptive
> names like `pet_id`, not `id`.

## Injections — reuse a captured value

An **injection** inserts a previously-extracted variable into *this* request.

| Field | Meaning |
|---|---|
| **Into** | `path`, `query`, `header`, or `body` |
| **Key / placeholder** | where to put it (see below) |
| **Variable name** | which captured variable to read |

**Key semantics by target**

- `path` — the key is a `{placeholder}` name in the route path, **written without
  braces**. Key `id` fills `{id}` in `/pets/{id}`.
- `query` — appends `?key=value`.
- `header` — sets the header named by the key (e.g. `Authorization`).
- `body` — sets/overwrites that JSON field in the request body.

> Injections run in scenario order (`pre → main → post`). Injecting a variable before
> the extractor that produces it has run will inject nothing.

### You can also inject with `{{var}}`

Anywhere `{{...}}` templates are allowed, `{{myvar}}` resolves to an extracted
variable named `myvar` (falling back to literal text if undefined). This is often more
convenient than an explicit injection row — e.g. put `{{auth_token}}` directly in a
header value. Explicit injection rows are best when you need `into: path` placeholder
substitution or want the mapping to be visible/auditable.

## End-to-end example: login → create → use → delete

**Pre scenario** (auth service URL) — `POST /login`:

- Body (`json`): `{"user":"loadtest","pass":"secret"}`
- Extractor: source `body`, rule `$.access_token`, var `auth_token`

**Main scenario** (API URL):

- `POST /pets` — header injection: into `header`, key `Authorization`, var `auth_token`
  (or simply set header `Authorization: Bearer {{auth_token}}`).
  - Body: `{"name":"{{random_string:6}}"}`
  - Extractor: `body` `$.id` → `pet_id`
- `GET /pets/{id}` — injection: into `path`, key `id`, var `pet_id`; header
  `Authorization: Bearer {{auth_token}}`.

**Post scenario** — `DELETE /pets/{id}`:

- Injection: into `path`, key `id`, var `pet_id`; `Authorization: Bearer {{auth_token}}`.

## Datasets — one unique row per VU

When you need lots of **real, distinct** input (10k user accounts, product SKUs),
attach a **Dataset** (built on the Prepare Data page). Each VU is assigned a row at
startup and reads its values by **column name**.

- Reference a column anywhere with `{{column_name}}` — e.g. `{{user_id}}`.
- Or use **Dataset Inject** on a route to map a column into `path`/`query`/`header`/`body`
  explicitly.

Datasets differ from `$body_params` in scope: a dataset row is **per-VU and stable for
that VU's lifetime**, whereas `$body_params` cycle **per request iteration**.

## Validators — assert on the response body

A route can pass its status/latency SLA but still return wrong content. **Validators**
assert the response body and mark a request **failed** when it doesn't match —
regardless of status code.

| Type | Rule |
|---|---|
| `exact` | The body must equal this string exactly |
| `regex` | The body must match this regex |
| `jsonpath` | This JSONPath must resolve (e.g. `$.ok`) |

## Token rotation

Two distinct needs:

1. **A pool of tokens spread across VUs / requests** — put the tokens in a header
   with a multi-value list and `round-robin` or `random` strategy (see
   [request-body.md](request-body.md#multi-value-params-elsewhere-path--query--headers)),
   or in a dataset column injected into the `Authorization` header.
2. **Re-authenticating on every (re)connection for WebSockets** — use
   `rotate_on_reconnect`. See [websocket.md](websocket.md#token-rotation-on-reconnect).

---

## Global Pre/Post Hooks (one-shot setup/teardown)

Per-VU pre/post scenarios run **for each virtual user**. Sometimes you need a
**single** setup step before *any* VU starts — seed a database, publish to Kafka,
prepare topology. **Global hooks** solve this.

```
Global Pre-Hook (1 call)
    ↓
Main Run (N VUs, looped)
    ↓
Global Post-Hook (1 call)
```

### How to enable

On the **Create Test** page, when the **Main** scenario is selected, you'll see two
toggles in the scenario bar:

| Toggle | Purpose |
|---|---|
| **Pre-Hook** | One HTTP call before all VUs. If it fails, the entire test is **aborted**. |
| **Post-Hook** | One HTTP call after all VUs finish. Failure is **non-fatal** (warning only). |

Toggle either one **on** to reveal its editor card with:

- **Target URL** — the HTTP host to call (may differ from the main test target).
- **Timeout (seconds)** — max wait per route; 0 = default 30 s.
- **Abort on failure** — pre-hook only: whether a failed hook stops the test.

Each hook can have **multiple HTTP routes** executed in order. Add routes with the
**+ Route** button; each route has method, path, expected status, and a JSON body.

> **Note:** hooks only appear when the **Main** scenario is active. They are hidden
> while editing pre/post per-VU scenarios — hooks are global, not per-scenario.

### Extractors in hooks — bridge to main routes

Extractors on hook routes capture values just like per-VU extractors. The difference:
hook-extracted variables are available to **all** VUs (not just one). This enables
powerful patterns like seeding a set of chat IDs once, then distributing them across
VUs via path params.

A few guarantees worth knowing:

- **Shared across sub-runs.** In a [composite run](composite-runs.md) the global
  hooks run once for the *whole* composite, and their extracted variables reach every
  sub-run.
- **Isolated round-robin.** When a pre-hook array is distributed round-robin, the
  counter is scoped to the run — each run starts at the first element, so concurrent
  runs never skew each other's distribution.
- **Cleanup always runs.** The post-hook executes on a detached context, so teardown
  still happens even if the run was stopped early.

---

## Dynamic Path Params from Pre-Hook

When a global pre-hook extracts an **array** (e.g. a list of seeded chat IDs), you
can reference it directly in your main route's `path_params` without writing any
configuration file.

### How it works

1. **Pre-hook** extracts an array into a variable:
   ```json
   {
     "extractors": [
       {"source": "body", "rule": "$.chat_ids", "var_name": "chat_ids"}
     ]
   }
   ```

2. **Main route** references it as a path param source:
   ```json
   {
     "path_params": {
       "{chat_id}": {
         "from": "pre_hook",
         "var_name": "chat_ids",
         "strategy": "round-robin"
       }
     }
   }
   ```

The backend resolves `from: "pre_hook"` at test start — the extracted array is
converted to an inline value list with the chosen strategy (round-robin or random).

### Supported value types

| Pre-hook value | Behaviour |
|---|---|
| Array of strings | Each element becomes a path param value |
| Array of numbers | Each number is stringified |
| Single string/number | Used as the sole value (equivalent to `values: ["x"]`) |
| Missing variable | Configuration error — test fails to start |

### Comparison: pre-hook vs datasets vs inline values

| Source | Setup cost | Dynamic? | Use case |
|---|---|---|---|
| Inline `values: [...]` | None | Static list | Small, known sets |
| Dataset column | Prepare Data page | Pre-loaded, per-VU row | 10k+ real rows |
| Pre-hook `from: "pre_hook"` | Write a hook route | Generated at test start | Seed → use pattern (chat IDs, tokens) |

---

## Composite Runs (orchestrated multi-protocol tests)

A **composite run** bundles multiple sub-runs (e.g. HTTP + WebSocket, with staggered
starts) under one test configuration and merges them into a single result.

```
Composite Run
  ├─ Global Pre-Hook         (seed topology, 1 call)
  ├─ Sub-Run "ws-receivers"  (kind: websocket, start: 0s,  duration: 180s)
  ├─ Sub-Run "http-sender"   (kind: http,      start: 25s, duration: 155s)
  └─ Global Post-Hook        (cleanup, 1 call)
```

Each sub-run has its own `kind`, `target_url`, load config, `routes`, per-VU
scenarios, and `start_after_seconds` delay. The global pre/post hooks (and their
extracted variables) are shared across all sub-runs.

Enable it with the **Composite** toggle on the Create Test page: add a sub-run per
workload, reorder them with the ◀/▶ controls, and watch the timeline strip. The full
guide — staggered starts, adaptive RPS concurrency, and how the merged metrics are
prefixed by sub-run name — is in **[composite-runs.md](composite-runs.md)**.
