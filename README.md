# a365

A standalone, agent-friendly CLI for Microsoft 365 via [agent365](https://agent365.svc.cloud.microsoft) MCP servers.

## Features

- **20 M365 services** — Teams, Mail, Calendar, Planner, SharePoint, OneDrive, Word, Excel, Copilot, Admin, Triggers, WebSearch, and more
- **170+ MCP tools** — full API coverage with dynamic server discovery
- **Agent-friendly** — structured `--output=json` for LLM tool use, `--no-input` for non-interactive execution, `--dry-run` for safe exploration
- **Three output modes** — human tables (default), JSON for scripting, TSV for piping
- **Interactive browser auth** with PKCE, plus a `--no-browser` mode for headless machines — persistent silent re-auth on supported native-cache builds
- **Resilient** — automatic retries with backoff on 502/503/429, MCP session caching
- **Configurable** — `~/.a365/config.json` for persistent defaults, env vars, CLI flags
- **Shell completion** — bash, zsh, fish
- **API explorer** — discover and call any MCP tool directly with `a365 api`

## Quick Start

```bash
# Install
brew tap sozercan/repo && brew install a365

# Authenticate (native-cache builds persist tokens in the OS credential store)
a365 auth login

# Use it
a365 teams list                               # List your Teams
a365 mail search '?$top=5'                    # Recent emails
a365 cal list                                 # Upcoming meetings
a365 copilot chat "Summarize my week"         # Ask Copilot
a365 copilot agents                           # List available Copilot agents
a365 copilot chat                             # Interactive Copilot prompt
a365 me whoami                                # Your profile
a365 odr ls                                   # OneDrive files
a365 websearch search "MCP protocol" \
  https://modelcontextprotocol.io             # Web search
```

## Installation

### Homebrew (macOS/Linux)

```bash
brew tap sozercan/repo
brew install a365
```

The macOS Homebrew artifact is a CGO-enabled native build with
certificate-backed code signing. The release workflow accepts exactly one
**Developer ID Application** or **Apple Development** identity and reuses the
fixed `com.github.sozercan.a365` identifier so Keychain authorization remains
stable across versions signed by the same identity. Apple Development signing
does not provide Developer ID distribution trust or notarization. Homebrew on
Linux installs the portable CGO-disabled artifact, which does not persist the
OS-backed token cache between CLI processes.

### GitHub Releases

Pre-built binaries are available on the [Releases](https://github.com/sozercan/a365cli/releases) page:

| Platform | Release build | Persistent OS token cache |
|----------|---------------|---------------------------|
| macOS | Native, CGO enabled, certificate-backed | Yes, through Keychain |
| Linux | Portable, CGO disabled | No |
| Windows | Portable, CGO disabled | No |

Static/portable builds still authenticate, but a later interactive CLI process
may open the browser again because the non-CGO implementation does not persist
the refresh-token cache. `--no-input` always disables that fallback.

### go install

```bash
go install github.com/sozercan/a365cli@latest
```

`go install` uses the local Go toolchain's CGO setting and does not apply the
project's macOS certificate-signing policy. On macOS, do not use a raw
`go install` or `go build` result as the canonical `a365` on your PATH: replacing
a Keychain-enabled executable with differently signed builds can cause repeated
Keychain authorization prompts. Use the Makefile workflow below for source
builds.

### Build from source

On macOS, the canonical native build automatically selects the first valid
**Apple Development** codesigning identity, falling back to **Developer ID
Application** when needed:

```bash
make build
```

Override the detected identity with a certificate SHA-1 or exact identity name:

```bash
A365_CODESIGN_IDENTITY="<certificate SHA-1 or exact identity name>" make build
```

If no valid certificate-backed identity exists, the build fails with guidance
instead of silently producing an unstable canonical binary.

Use `make build-adhoc` only for a disposable development binary. It is
intentionally ad-hoc signed and may trigger a new Keychain authorization prompt
when it replaces another build. The first migration to the fixed canonical
identifier and certificate may also require one deliberate Keychain approval;
keep the identity and install path stable afterward. Use `make build-static` for
a portable pure-Go binary without persistent OS token caching. See
[CONTRIBUTING.md](CONTRIBUTING.md) for the complete build and release matrix.

## Authentication

a365 uses Entra ID interactive browser authentication with PKCE. On a supported native-cache build, the refresh-token cache is persisted in the OS credential store so later processes can refresh silently; ordinary commands fail with explicit login guidance instead of unexpectedly opening a browser when that cache is unavailable. Portable CGO-disabled builds have no durable token cache, so interactive commands may open the browser again to remain usable. `--no-input` is a hard no-browser mode on every build.

On headless machines (SSH sessions, containers, remote VMs), use `a365 auth login --no-browser`. It prints the sign-in URL instead of launching a browser. Open it in a browser on your own machine, which still satisfies Conditional Access. The redirect back goes to `http://localhost:8400` (change it with `--port`), so forward that port to the remote host first, for example `ssh -L 8400:localhost:8400 <host>`. VS Code Remote and similar tools may forward it automatically. On Linux, login switches to this mode automatically when no browser launcher (`xdg-open`, `x-www-browser`, `www-browser`) is found. `--device-code` is also available, but many organizations block it with Conditional Access (error 53003). Headless login needs a build with the persistent token cache, such as a CGO-enabled `make install` on Linux, so later commands can reuse the tokens. The portable Linux and Windows release binaries don't have that cache, so they refuse headless login with an explanation.

On Linux the token cache is an encrypted file under `~/.cache/.IdentityService`, and its encryption key lives in the kernel keyring. That key is lost on reboot and, on most systems, after 3 days without use (`kernel.keys.persistent_keyring_expiry`, default 259200 seconds), so `a365 auth login` is needed again after either. An administrator can raise that sysctl to keep sign-ins longer. `a365 auth logout` deletes the cache file and does not need libsecret. A build without the persistent cache cannot clear tokens that another build saved, and says so.

A built-in client ID is provided by default. If your tenant requires a custom app registration, set your own via `--client-id` or `A365_CLIENT_ID`.

```bash
# Login (uses the built-in client ID by default)
a365 auth login

# Login without a local browser (SSH / headless; forward port 8400 first)
a365 auth login --no-browser

# Work IQ uses the regular login; this is a fallback for tenants that consented
# only Microsoft's Work IQ CLI app (headless uses port 12798)
a365 auth login --workiq

# Check for cached account metadata (does not validate a live token)
a365 auth status

# View token details (scopes, expiry)
a365 auth token

# Logout
a365 auth logout
```

| Variable | Flag | Description |
|----------|------|-------------|
| `A365_CLIENT_ID` | `--client-id` | Entra app client ID (default: `aebc6443-996d-45c2-90f0-388ff96faa56`) |
| `A365_TENANT_ID` | `--tenant-id` | Entra tenant to sign in to: a GUID or a verified domain (optional, defaults to `organizations`). A domain must be the one used for `a365 auth login` |
| `A365_ENDPOINT` | — | Override the agent365 base URL |
| `A365_WORKIQ_CLIENT_ID` | — | Pin Work IQ to this client's `auth login --workiq` sign-in (default: try the regular login, then Microsoft's Work IQ CLI app) |
| `A365_WORKIQ_ENDPOINT` | — | Override the Work IQ MCP endpoint |
| `A365_MCP_RESPONSE_HEADER_TIMEOUT` | — | Override the MCP HTTP response-header timeout (for example `180s`, `5m`) |
| `A365_COPILOT_RESPONSE_HEADER_TIMEOUT` | — | Override the response-header timeout of Copilot and Work IQ (default: `5m`) |

## Configuration

Persist defaults in `~/.a365/config.json`:

```bash
a365 config set client-id your-client-id-here  # Override the default client ID
a365 config set output json                    # Set default output: table, json, or tsv
a365 config show                               # Show all settings
a365 config path                               # Show the config file path
```

CLI flags and env vars always take precedence over config file values.

## Services

| Service | Alias | Cmds | Documentation |
|---------|-------|------|---------------|
| [Teams](docs/teams.md) | — | 34 | Channels, chats, messages, members, search |
| [Mail](docs/mail.md) | `email` | 21 | Search, send, reply, forward, drafts, attachments, threading |
| [Calendar](docs/calendar.md) | `cal` | 16 | Events, RSVP, scheduling, rooms |
| [Planner](docs/planner.md) | — | 13 | Plans, tasks, goals |
| [SharePoint](docs/sharepoint.md) | `sp` | 17 | Files, folders, sites, sharing, labels |
| [SharePoint Lists](docs/sp-lists.md) | — | 16 | Lists, items, columns |
| [OneDrive](docs/onedrive-remote.md) | `odr` | 16 | Personal OneDrive file management |
| [Me](docs/me.md) | — | 5 | User profiles, org chart |
| [Copilot](docs/copilot.md) | — | 2 | Natural language M365 search with agent-aware chat |
| [Word](docs/word.md) | — | 4 | Documents, comments |
| [Excel](docs/excel.md) | — | 4 | Workbooks, comments |
| [Admin](docs/admin.md) | — | 3 | Users, licenses |
| [Admin365](docs/admin365.md) | — | 14 | Agent policies, Copilot settings |
| [Triggers](docs/triggers.md) | — | 9 | Event-driven automation |
| [WebSearch](docs/websearch.md) | — | 1 | Web search |
| [DASearch](docs/dasearch.md) | — | 1 | Low-level Copilot agent discovery (raw DASearch output) |
| [Knowledge](docs/knowledge.md) | — | 5 | Federated knowledge |
| [NLWeb](docs/nlweb.md) | — | 3 | Natural language search |
| [W365](docs/w365.md) | — | 3 | Windows 365 for Agents Cloud PC sessions |
| [Work IQ](docs/workiq.md) | — | 13 | Copilot answers, grounded retrieval, Graph entities and schemas |

Plus: `config` for settings, hidden `api` for MCP exploration.

## Output Formats

```bash
# Human table (default)
$ a365 teams channels list 00000000-0000-0000-0000-000000000000
DISPLAY NAME         ID                                     TYPE      CREATED
General              19:a1b2c3d4...@thread.tacv2           Standard  Jan 15
Engineering          19:e5f6a7b8...@thread.tacv2           Standard  Feb 20

# JSON (for scripting and agents)
$ a365 teams list -o json
{
  "teams": [
    {"id": "...", "displayName": "Project Alpha", ...}
  ]
}

# TSV (for piping)
$ a365 mail search '?$top=3' -o tsv | cut -f3
SUBJECT
Meeting tomorrow
Q4 Budget Review
```

`--json` and `--plain` still work as shorthand.

When a list goes on after the entries shown, table and TSV output say so on stderr, and JSON has `"more": true`, with the server's `nextLink` if it gave one for the entries that follow.

## Read-only batches

Run several reads in one process to share sign-in and service connections. Pipe
one JSON object per line to `a365 batch`. Each `args` array contains literal
command arguments, without `a365`. No shell is involved.

```bash
a365 batch <<'EOF'
{"args":["mail","search","budget","--max=10"]}
{"args":["calendar","list","--max=10"]}
{"args":["teams","chats","list","--max=10"]}
EOF
```

Commands run sequentially without prompts. Each stdout line has a 1-based
`line` and either `result` (the command's normal JSON value) or `error` (a
string). A failed command does not stop later lines, but makes the final exit
status nonzero. Input or output failures stop the batch. Keep each input line
under 1 MiB, excluding the LF or CRLF terminator.

Use command-specific options in `args`; put global options such as `--tenant-id`
on `a365 batch` itself. Output is always JSON Lines. The prototype accepts
read-only tool commands, `copilot agents`, `api tools` and `api discover`.
It rejects writes even with `--force` or `--dry-run`, raw `api call`, interactive
chat, local commands and nested batches. Only run input you trust: reads can
return private data.

## Safety

All write operations support `--dry-run` with schema validation — arguments are validated against the server's published JSON Schema without executing the tool. Destructive operations prompt for confirmation (skip with `--force`, fail with `--no-input`). Besides deletions, that covers canceling a meeting and removing a license or a sensitivity label.

An option given an empty value is not quietly ignored. Where empty is meaningful it is sent, so `mail update ID --subject ""` clears the subject. Where it is not, as for an ID, a URL, or an ETag, it is an error: `sp rm LIB ITEM --etag "$ETAG"` stops if `ETAG` is unset instead of deleting unconditionally.

```bash
# Preview without executing (validates args against server schema)
$ a365 teams chats send "19:abc@thread.v2" "Hello" --dry-run
Dry run: would send message to chat 19:abc@thread.v2

✓ Arguments valid against server schema

# JSON dry-run (for agents/CI)
$ a365 teams chats send "19:abc@thread.v2" "Hello" --dry-run -o json
{"action":"chats.send","argKeys":["chatId","content"],"chatId":"19:abc@thread.v2","contentLength":5,"dry_run":true,"tool":"SendMessageToChat","validation":{"valid":true,"errors":null}}
```

## Global Flags

| Flag | Env Var | Description |
|------|---------|-------------|
| `-o`, `--output` | `A365_OUTPUT` | Output format: `table`, `json`, or `tsv` |
| `--force` | | Skip confirmation prompts |
| `--no-input` | | Never prompt; fail instead (CI/agent mode) |
| `--dry-run` | | Preview write operations with schema validation |
| `-v`, `--verbose` | | Show MCP request/response for debugging |
| `--client-id` | `A365_CLIENT_ID` | Entra app client ID (has default) |
| `--tenant-id` | `A365_TENANT_ID` | Entra tenant ID |
| `-V`, `--version` | | Show version |

## API Explorer

Discover and call any MCP tool directly. See [docs/api-explorer.md](docs/api-explorer.md) for the full guide.

```bash
a365 api servers --probe              # List all servers with tool counts
a365 api discover                     # Live server catalog from gateway
a365 api tools teams                  # List tools and required params
a365 api call me GetMyDetails '{}'    # Raw MCP tool call
a365 api coverage                     # Diff live schemas against testdata/mcp-tools.json
```

## Shell Completion

```bash
# Bash
a365 completion bash > /etc/bash_completion.d/a365

# Zsh
a365 completion zsh > "${fpath[1]}/_a365"

# Fish
a365 completion fish > ~/.config/fish/completions/a365.fish
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for building, signing, and releases. `make check` runs the CI gate, including the tests that enforce command conventions.

## License

[MIT](LICENSE)
