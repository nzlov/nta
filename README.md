# nta

`nta` is a small Go MCP server that exposes one tool, `desktop_notify`, for
sending desktop notifications with `notify-send`.

## Build

```sh
go build ./...
```

## Local MCP mode

Local mode uses stdio, which is the common transport for a locally launched MCP
server:

```sh
go run . -mode local
```

Example MCP client config:

```json
{
  "mcpServers": {
    "nta": {
      "command": "go",
      "args": ["run", "/home/nzlov/workspaces/go/nta", "-mode", "local"]
    }
  }
}
```

## Remote MCP mode

Remote mode starts a Streamable HTTP MCP endpoint. By default it listens on
`:8080` at `/mcp`.

```sh
NTA_AUTH_TOKEN=change-me go run . -mode remote -addr :8080 -path /mcp
```

Use `-dry-run` to validate tool calls without invoking `notify-send`:

```sh
NTA_AUTH_TOKEN=change-me go run . -mode remote -addr :8080 -path /mcp -dry-run
```

Remote mode requires bearer token authentication. Set `NTA_AUTH_TOKEN` or pass
`-auth-token`; clients must send `Authorization: Bearer <token>`.

## Tool

`desktop_notify` accepts:

- `title` required notification title
- `body` optional notification body
- `app_name` optional application name, default `nta`
- `urgency` one of `low`, `normal`, or `critical`
- `icon` optional icon name or path
- `timeout` optional timeout in milliseconds
- `dry_run` optional per-call dry-run switch

The notification is shown on the machine running the MCP server, so remote mode
notifies the server host, not the client host.
