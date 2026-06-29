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
