# Work IQ

[Work IQ MCP](https://learn.microsoft.com/en-us/microsoft-365/copilot/extensibility/work-iq/mcp/overview) is Microsoft's successor to the per-workload Microsoft 365 servers. It exposes a few generic tools that act on Microsoft Graph paths, plus Microsoft 365 Copilot and grounded retrieval.

## Sign-in

Work IQ is not behind the agent365 gateway: it has its own endpoint (`https://workiq.svc.cloud.microsoft/mcp`) and Entra resource. Your regular `a365 auth login` is used first: Work IQ commands request a separate token for its `WorkIQAgent.Ask` scope (the gateway token is never sent to Work IQ).

If your tenant has consented Work IQ only for Microsoft's public **Work IQ CLI** app (`ba081686-5d24-4bc6-a0d6-d034ecffed87`, the client Microsoft's own Work IQ plugins use), sign in with it once; Work IQ commands then fall back to that sign-in:

```bash
a365 auth login --workiq                # opens a browser
a365 auth login --workiq --no-browser   # headless: forward port 12798 to this host first
```

Microsoft's [admin instructions](https://github.com/microsoft/work-iq/blob/main/ADMIN-INSTRUCTIONS.md) describe granting that consent. To pin your organization's own app registration instead, set `A365_WORKIQ_CLIENT_ID` and sign in with `--workiq`; the regular sign-in is then not tried. `a365 auth status` shows both sign-ins and `a365 auth logout` clears both.

Tenant policy blocks create, update, delete, and action requests by default; administrators can enable them.

## Commands

| Command | Description | Key Arguments |
|---------|-------------|---------------|
| `workiq chat` | Chat with Microsoft 365 Copilot (or an agent), or start an interactive prompt | `[message]` `--conversation-id` `--agent` `--file-url` `--timezone` |
| `workiq retrieve` | Retrieve grounding content with citations | `<query>` `--agent` `--strategy` `--source` `--timezone` |
| `workiq agents` | List agents available to ask | _(none)_ |
| `workiq fetch` | Read one or more entities by Graph path | `<path>...` `--query` |
| `workiq download` | Download binary content by Graph path | `<path>` `--format` `--out` |
| `workiq create` | Create an entity in a collection | `<parent-path>` `<json>` |
| `workiq update` | Update an entity | `<path>` `<json>` `--etag` |
| `workiq delete` | Delete an entity | `<path>` `--etag` |
| `workiq action` | Run a side-effect action (send mail, copy, move) | `<path>` `[json]` |
| `workiq call` | Call a read function (calendarView, search, delta) | `<path>` `[json]` |
| `workiq paths` | Find API paths for a resource or task | `<query>` |
| `workiq schema` | Get the schema for an API path | `<path>` `--type` `--format` |
| `workiq discover` | Find agent skills, plugins, and MCP servers for a task | `<intent>` `--max` `--type` |

Paths are relative Microsoft Graph v1.0 paths. `--etag` sends `If-Match` with the entity's `@odata.etag` from your last read. `/me/`, `/users/`, and `/sites/` are allowed by default; tenant policy can change that. Collections default to 25 items (`$top` up to 100).

`workiq chat` sends one question when given a message and otherwise opens an interactive prompt that keeps the conversation going between questions. It prints only the answer, with citations linked inline; `-o json` returns the full response, including `conversationId`, the sensitivity label, and references. `--agent`, here and in `retrieve`, takes an agent name or ID from `workiq agents`, or a unique prefix of one. A question that fails with a server error is sent once more. `chat` and `retrieve` report times in this machine's time zone (from `$TZ` or `/etc/localtime`) unless `--timezone` says otherwise; when it cannot be determined, as on Windows, Work IQ uses UTC.

## Examples

```bash
# Copilot answers and grounded retrieval
a365 workiq chat "What did I commit to in yesterday's meetings?"
a365 workiq chat --agent "Writing Coach" "Tighten this paragraph: ..."
a365 workiq chat                               # interactive prompt; type exit or quit to leave
a365 workiq chat "Who was there?" --conversation-id CONVERSATION_ID   # follow up (ID from -o json)
a365 workiq retrieve "latest launch risks" --source Email --source TeamsMessages
a365 workiq agents

# Find a path and its schema, then read it
a365 workiq paths "reply to email"
a365 workiq schema /me/messages --type fetch --format jsonschema
a365 workiq fetch /me/messages /me/events
a365 workiq call "/me/calendarView?startDateTime=2026-06-01T00:00:00Z&endDateTime=2026-06-08T00:00:00Z"

# Find skills, plugins, or MCP servers for a task
a365 workiq discover "summarize my week"

# Download a file
a365 workiq download /me/drive/items/ITEM_ID/content --out report.docx

# Writes (blocked unless tenant policy allows them; preview with --dry-run)
a365 workiq create /me/messages '{"subject":"Draft"}' --dry-run
a365 workiq update /me/messages/MESSAGE_ID '{"subject":"Updated"}' --etag 'W/"CQAAABYAAAD..."'
a365 workiq action /me/messages/MESSAGE_ID/send
a365 workiq delete /me/messages/MESSAGE_ID
```
