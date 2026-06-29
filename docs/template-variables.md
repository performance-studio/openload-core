# Template Variables (`{{...}}`)

Template variables are placeholders written as `{{name}}` that are **replaced with a
freshly generated value on every single request**. They are the simplest way to make
each request unique (random IDs, timestamps, throwaway emails) without maintaining a
data list.

They are resolved by the backend at runtime, so they work the same for HTTP,
WebSocket, and gRPC routes.

## Where you can use them

`{{...}}` is expanded in:

- **Path** — `/users/{{uuid}}/profile`
- **Query params** — value field, e.g. `cache_bust = {{timestamp}}`
- **Headers** — value field, e.g. `X-Request-Id: {{uuid}}`
- **Request body** — anywhere in a `json`, `text`, `raw`, or `binary` body
- **WebSocket message payloads**

It is **not** expanded inside key/field *names* — only in values and in the body text.

## Generators

| Template | Produces | Example output |
|---|---|---|
| `{{uuid}}` | Random v4 UUID | `3f9a1c2e-7b40-4d8a-9f12-6c0b1e5a2d77` |
| `{{random_int:min:max}}` | Random integer in `[min, max]` (inclusive) | `{{random_int:1:100}}` → `57` |
| `{{random_string:n}}` | `n`-char lowercase alphanumeric string (max 256) | `{{random_string:8}}` → `k3p9zx1q` |
| `{{random_email}}` | Random 8-char local part + `@example.com` | `a8f2k0qd@example.com` |
| `{{timestamp}}` | Current Unix time, seconds | `1750000000` |
| `{{iso_date}}` | Current UTC date `YYYY-MM-DD` | `2026-06-28` |

### Defaults

- `{{random_int}}` with no range defaults to `0..100`.
- `{{random_string}}` with no length defaults to `8`.

## Time templates — `{{time:...}}`

A richer family for generating timestamps, either "now", a fixed date, or a random
point inside a range. The trailing segment selects the format:

- `unix` → Unix seconds (e.g. `1750000000`)
- `human` → RFC3339 (e.g. `2026-06-28T12:00:00Z`)

| Template | Meaning |
|---|---|
| `{{time:now:unix}}` | Current time as Unix seconds |
| `{{time:now:human}}` | Current time as RFC3339 |
| `{{time:12-12-2026:unix}}` | A specific date (`DD-MM-YYYY`) as Unix seconds |
| `{{time:12-12-2026:human}}` | A specific date as RFC3339 |
| `{{time:2026-01-01:2026-12-31:unix}}` | **Random** instant between the two dates, Unix |
| `{{time:2026-01-01:2026-12-31:human}}` | **Random** instant between the two dates, RFC3339 |

Dates accept either `DD-MM-YYYY` (`31-12-2026`) or ISO `YYYY-MM-DD` (`2026-12-31`).

## Worked examples

**Unique signup per request**

```json
{
  "email": "{{random_email}}",
  "username": "user_{{random_string:6}}",
  "signup_ts": {{timestamp}}
}
```

**Idempotency / tracing headers**

```
Idempotency-Key: {{uuid}}
X-Request-Id:    {{uuid}}
```

**Random pagination load**

```
/products?page={{random_int:1:50}}&limit=20
```

## Gotchas

- **No nesting.** `{{uuid:{{random_int:1:5}}}}` is not supported.
- **No spaces inside braces.** `{{random string}}` will not match — use
  `{{random_string}}`. Likewise `{{ uuid }}` will not match; write `{{uuid}}`.
- **An unknown name is left as-is** *unless* it matches a variable extracted by an
  earlier route (see [scenarios-and-variables.md](scenarios-and-variables.md)). That
  is deliberate: `{{token}}` first looks for an extracted variable named `token`, and
  only falls through to the literal text if none exists.
- **JSON validity.** If you put `{{random_int:1:9}}` where a JSON *number* is expected,
  leave it unquoted: `{"qty": {{random_int:1:9}}}`. For strings, quote it:
  `{"name": "{{random_string:6}}"}`.

## `{{...}}` vs `$body_params` vs datasets

- `{{...}}` — **random/derived** values, generated per request, no list to maintain.
- `$body_params` — a **fixed list** you supply, cycled deterministically (round-robin)
  or at random. Best when the values must be real/known. See
  [request-body.md](request-body.md).
- **Datasets** — large, pre-collected tables where **each VU** gets its own row. See
  [scenarios-and-variables.md](scenarios-and-variables.md).
