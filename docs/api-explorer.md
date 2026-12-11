# API Explorer

The API explorer is a hidden dev/debug tool for discovering MCP servers, inspecting their tools, and making raw MCP calls. It's not shown in `a365 --help` but is always available.

## Commands

| Command | Description |
|---------|-------------|
| `a365 api servers` | List all configured MCP servers |
| `a365 api servers --probe` | Connect to each server and show tool counts |
| `a365 api discover` | Query the live server catalog from the agent365 gateway |
| `a365 api tools <service> [tool]` | List tools with required params, or print one tool's full input schema |
| `a365 api call <service> <tool> '<json>'` | Call any MCP tool with raw JSON arguments |
| `a365 api coverage [services...]` | Diff live tool schemas against `testdata/mcp-tools.json` |

`<service>` is a configured alias from `api servers` or a raw gateway server name from `api discover` (for example `mcp_JiraServer`), so servers can be explored before they are added to config.

## Usage

### Discover servers

```bash
# List configured servers (offline, fast)
a365 api servers

# Probe all servers live (connects to each one)
a365 api servers --probe

# Query the gateway catalog (may include servers not yet in config). The
# SERVICE column shows the alias of servers that are already configured.
a365 api discover

# Include the per-tenant OOB_* Dataverse custom servers (often thousands)
a365 api discover --all
```

Servers missing from the catalog can still work (`me`, `sharepoint`, and `sp-lists` are not listed but respond), so probe before concluding a server is gone.

### Inspect tools

```bash
# See all tools a service exposes, with required params
a365 api tools teams
a365 api tools mail
a365 api tools calendar

# Full input schema for one tool
a365 api tools sharepoint getFolderChildren

# A server that is not in config yet
a365 api tools mcp_JiraServer

# JSON output for scripting
a365 api tools me -o json
```

### Raw tool calls

```bash
# Call any tool with raw JSON arguments
a365 api call me GetMyDetails '{}'
a365 api call teams ListTeams '{"userId":"alice@contoso.com"}'
a365 api call mail SearchMessagesQueryParameters '{"queryParameters":"?$top=5"}'

# JSON output
a365 api call me GetMyDetails '{}' -o json

# Validate arguments against the server schema without calling the tool
a365 api call teams SendMessageToUser '{"userIdOrUpn":"alice@contoso.com","content":"hi"}' --dry-run
```

`--dry-run` validates the arguments and never calls the tool. Tools whose names start with `delete` or `remove` ask for confirmation (or require `--force` with `--no-input`), like the regular commands.

### Schema snapshot and coverage

`testdata/mcp-tools.json` records the input schemas the servers publish. `TestToolCallsMatchSnapshotSchemas` checks every command call site against it offline: the tool must exist, required arguments must be sent, and undeclared arguments must not be. Run it with `-v` to list published tools that no command wraps yet.

```bash
# Report tools added, removed, or changed since the snapshot (exits non-zero on drift)
a365 api coverage

# Refresh the snapshot from the live servers, then fix whatever the test flags
a365 api coverage --write
go test ./internal/commands -run TestToolCallsMatchSnapshotSchemas -v
```

Run both from the repository root. Services that cannot be reached keep their previous snapshot entry.

## When to use it

- **Before implementing a new command** — check the tool name, required params, and response shape
- **Debugging a 403 or error** — call the tool directly with `--verbose` to see the raw request/response
- **Finding new servers** — `api discover` queries the gateway and may return servers not yet wired into the CLI
- **Verifying coverage** — `api coverage` for server drift, then the contract test for call sites and unwrapped tools

## Adding a newly discovered server

If `api discover` shows a server not in the CLI:

1. Add it to `config.go`: `"myservice": "mcp_MyServer"`
2. Probe it: `a365 api tools myservice`
3. Add its schemas to the snapshot: `a365 api coverage --write myservice`
4. If it has tools, add a command package modelled on an existing service; `make check` flags missing registration, docs, safety guards, or arguments that do not match the snapshot
