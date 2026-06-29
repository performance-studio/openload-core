# Request Body & Content-Types

Each HTTP route has a **Body Content-Type** selector that controls how the body you
type is encoded and what `Content-Type` header is sent. Picking the right type
matters — the body is sent on the wire exactly as the type implies.

## The content-types

| Type | What is sent on the wire | `Content-Type` header set |
|---|---|---|
| `none` | No body | *(none)* |
| `json` | Your text, sent as a JSON document | `application/json` |
| `text` | Your text, verbatim | `text/plain; charset=utf-8` |
| `raw` | Your text, verbatim | `application/json` *(default — override with a header)* |
| `binary` | Your text, verbatim, as opaque bytes | `application/octet-stream` |
| `form-data` | Key/value **Fields** encoded as multipart | `multipart/form-data; boundary=…` |
| `urlencoded` | Key/value **Fields** as `a=1&b=2` | `application/x-www-form-urlencoded` |

For `json`, `text`, `raw`, and `binary` you get a free-form text area. For
`form-data` and `urlencoded` you get a **Fields** key/value editor instead.

> If you set your own `Content-Type` header on the route, it is respected and not
> overwritten — useful with `raw` when sending XML, NDJSON, etc.

### Which one do I want?

- Sending JSON to an API → **`json`**.
- Sending an exact string / non-JSON text → **`text`**.
- Sending a body that is already encoded, or a format we don't model (XML, protobuf
  blob) and you want to set the header yourself → **`raw`**.
- HTML form submission → **`urlencoded`** (simple fields) or **`form-data`** (multipart).

## `{{...}}` templates in bodies

All of `{{...}}` works inside `json` / `text` / `raw` / `binary` bodies and inside
`form-data` / `urlencoded` field values. Each request gets fresh values:

```json
{ "id": "{{uuid}}", "created_at": {{timestamp}} }
```

See [template-variables.md](template-variables.md).

## `$body_params` — cycle a fixed list of values

When you need the body to walk through a **known list** of values rather than random
ones, use **Body Params**. You write `$name` placeholders in the body and define the
value list separately; each VU iteration picks the next value round-robin.

**1. In the body text**, reference params with `$name`:

```json
{ "user": "$username", "plan": "$plan", "qty": $qty }
```

**2. Add Body Params** (the "Add / Edit Body Params" button → Import dialog).
In *multi* mode, one param per line:

```
username=alice,bob,carol
plan=free,pro
qty=1,2,3
```

### Substitution rules

- `"$name"` (quoted in the template) is replaced with a **JSON-encoded** value —
  strings stay quoted, so `"$username"` → `"alice"`.
- `$name` (unquoted) is replaced with the raw value, **type auto-detected** — numbers
  and booleans are left bare, everything else is JSON-quoted. So `"qty": $qty` →
  `"qty": 1`.
- Values are selected by **iteration count modulo list length** — i.e. round-robin.
  With `username=alice,bob,carol`, iteration 0→alice, 1→bob, 2→carol, 3→alice, …
- The rendered body must be **valid JSON** for `json` bodies.

> Under the hood `$body_params` are sent as a `body_template` + `body_params` list and
> substituted on the backend, so a partially-typed template never blocks submission.

## Multi-value params elsewhere (path / query / headers)

The same "cycle a list" idea is available for **Path Params, Query Params, and
Headers** via each editor's **Import** button. Choose a **Strategy**:

- `single` — one fixed value.
- `round-robin` — cycle the list in order (deterministic, good for even coverage).
- `random` — pick uniformly at random each request.

Example: import into Query Params with key `category` and values `books, toys, food`
using `round-robin` to spread requests evenly across categories.

## Quick reference — JSON number vs string

```json
{
  "name":  "{{random_string:6}}",   // string  → quote the template
  "count": {{random_int:1:10}},     // number  → leave unquoted
  "active": $active,                 // bool from body-param → unquoted
  "label": "$label"                  // string body-param   → quoted
}
```
