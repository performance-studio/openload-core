# WebSocket Load Tests

WebSocket routes hold a **long-lived connection** open for the whole run and exchange
messages, instead of the request/response cycle of HTTP. Each VU opens its own
connection (or pool of connections) and loops until the run ends.

WebSocket runs support **workers** load mode only (concurrent connections); RPS mode
does not apply.

## Route settings

| Setting | Meaning |
|---|---|
| **Path** | Appended to the target URL. The scheme is auto-converted: `http→ws`, `https→wss`. |
| **Message payload / Body** | The text frame sent each iteration. Supports `{{...}}` templates and injected variables. Leave empty for a **passive** (listen-only) route. |
| **Message Interval (ms)** | Delay between message iterations on a live connection. `0` = send as fast as responses come back. |
| **Read Timeout (ms)** | How long to wait for a server frame before treating the read as timed-out. Default `5000`. |
| **Rotate on Reconnect** | Re-resolve round-robin params (tokens, query values) on every reconnect. See below. |
| **Close Code / Reason** | The WebSocket close frame sent when the VU disconnects (default `1000` Normal Closure). |
| **Headers / Query Params** | Sent on the upgrade (handshake) request — this is where auth headers and connection tokens go. |

## Active vs passive routes

- **Active route** — has a message payload. The VU sends the message, waits for a
  reply (up to *Read Timeout*), records the round-trip, optionally sleeps *Message
  Interval*, and repeats.
- **Passive route** — no message payload. The VU connects and **listens** for
  server-pushed frames. Use this for subscriptions / pub-sub fan-out tests.

The successful **handshake** (connection establishment) is recorded as soon as the
connection opens, so connection metrics appear from the first second of the run — even
for passive routes or servers that are slow to push the first frame.

## Message payloads

The payload is a text frame. For JSON protocols, type JSON directly:

```json
{"action":"subscribe","channel":"prices","id":"{{uuid}}"}
```

`{{...}}` templates and injected variables (`$var` / `{{var}}`) are resolved per
message, so every iteration can carry a fresh id, timestamp, or extracted token.

## Extractors & validators

Extractors and validators work on **received frames** just like HTTP responses:

- Extract with `body` JSONPath/regex to capture a value from a pushed message into a
  variable (usable by later messages or post-scenarios).
- Validate received frames with `exact` / `regex` / `jsonpath`; a non-matching frame is
  counted as a failure.

## Token rotation on reconnect

WebSocket connections drop and get re-established during a long run. By default a route
resolves its URL/query/headers **once** and every reconnect reuses the same values —
so all reconnects carry the same token.

Enable **Rotate on Reconnect** when each connection must present a **different** token
from a list (e.g. a pool of single-use connection tickets):

1. Put the tokens in a **query param or header** as a multi-value list with strategy
   `round-robin` (see [request-body.md](request-body.md#multi-value-params-elsewhere-path--query--headers)).
2. Turn on **Rotate on Reconnect**.

Now every dial advances the round-robin counter, so reconnect #1 uses token A,
reconnect #2 uses token B, and so on. A single counter is advanced per reconnect, so
**all** params in that URL (e.g. `appInstanceId` *and* `token`) stay consistent with
each other rather than drifting out of sync across concurrent VUs.

## Reconnection behaviour

- A clean server close (`1000`/`1001`) or a network drop triggers a transparent
  reconnect with a short backoff — the run keeps generating load.
- An unexpected close code (e.g. `1008` Policy Violation) on an active route is
  recorded as a failure, then the VU reconnects.
- The run ends cleanly when the duration elapses; in-flight reads/writes interrupted by
  the run ending are **not** counted as failures.

## Pass/fail threshold

WebSocket runs use a **failure-percentage threshold** (default 5%). The run is marked
failed if the share of failed exchanges exceeds the threshold. Handshake failures,
read timeouts on active routes, and validator failures all count toward it.

## Minimal recipes

**Echo / ping-pong throughput**

- Path `/ws`, Body `{"type":"ping","t":{{timestamp}}}`, Message Interval `0`.

**Subscribe and listen (fan-out)**

- Path `/ws`, no Body (passive), Read Timeout `10000`. Optionally a `pre` HTTP route to
  obtain a token, injected into the upgrade headers.

**Per-connection auth ticket**

- Header `Authorization` = multi-value token list, strategy `round-robin`.
- Enable **Rotate on Reconnect**.
