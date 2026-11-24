# Model Context Protocol server

[English](mcp.md) | [Русский](ru/mcp.md)

The backend can expose Model Context Protocol (MCP) tools over Streamable HTTP.

The listener is disabled by default. It is separate from the public REST and fleet listeners.

## Configuration

```dotenv
OPENLOAD_MCP_ADDR=:8183
OPENLOAD_MCP_TOKEN=use-an-external-secret
OPENLOAD_MCP_READ_ONLY=true
OPENLOAD_MCP_SESSION_TIMEOUT_SECONDS=900
```

`OPENLOAD_MCP_TOKEN` is required when MCP is enabled.

Read-only mode is the default. Set `OPENLOAD_MCP_READ_ONLY=false` only for trusted agents allowed to start and cancel tests.

The endpoint is `/mcp`. Clients send the token as a bearer token.

## Tools

Read-only tools:

- `list_projects`
- `list_services`
- `list_runs`
- `get_run`
- `get_run_progress`
- `get_run_statistics`
- `get_run_shards`

Write-enabled mode adds `start_run` and `cancel_run`.

`start_run` requires a unique `request_id`. Repeating the identifier returns the original run without duplicate execution.

The REST run endpoint also accepts an optional `Idempotency-Key` header.

## Client example

```json
{
  "mcpServers": {
    "openload": {
      "url": "http://localhost:8183/mcp",
      "headers": {
        "Authorization": "Bearer ${OPENLOAD_MCP_TOKEN}"
      }
    }
  }
}
```

Client configuration formats differ. Consult the client documentation.

For Kubernetes access, use port forwarding:

```sh
kubectl -n sputnik-load-testing port-forward service/openload-mcp 8183:8183
```

The Kubernetes Service has no public router annotation. Do not expose it without an external authorization design.

## Audit and limits

The backend logs tool name, client name, session, run identifier, duration, and outcome. It does not log tokens or run configurations.

The listener limits request bodies and headers. Idle sessions expire after the configured timeout.

Raw error events are not MCP tools because they can contain sensitive request and response data.
