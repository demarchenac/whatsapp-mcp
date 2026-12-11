# WhatsApp MCP

A local, scoped WhatsApp MCP with sending disabled by default.

[Español](README.es.md) · [Readiness gates](docs/readiness.md) · [Upstream](docs/upstream.md)

Optional [chat-webhook](chat-webhook/README.md) provides generic request, result,
and response middleware. Applications choose their handlers, queue and dedupe
policies, workers, and reply formats. See the [integration guide](docs/automation.md).

A manual Linux/WSL pilot passed pairing, message search, image downloads, restart
persistence, and access revocation with a single-member personal group. Initial
read-only use of explicitly allowed personal chats is recommended within that
scope. Longer use and sending remain separate [readiness gates](docs/readiness.md).

## Requirements

- Linux/WSL for the initial pilot; macOS still needs account validation.
- Go 1.26+, with automatic toolchain downloads enabled. The pinned toolchain is Go 1.27.5.
- A C compiler for SQLite (`build-essential` on Ubuntu).
- uv 0.13.13+ and Python 3.11+. `uv sync` installs the pinned Python environment.

## Set up

```sh
git clone --branch hardening/personal-use https://github.com/demarchenac/whatsapp-mcp.git
cd whatsapp-mcp
make setup
make verify
make build
cd whatsapp-bridge
./bridge --init
```

`--init` prints the path of private `config.json`, without contacting WhatsApp.
By default it lives under the OS user configuration directory in `whatsapp-mcp`.
Set `WHATSAPP_STORE_DIR` for a dedicated private directory; give both processes the same value.

Edit the configuration outside the agent's tools:

```json
{
  "allowed_chats": ["YOUR_NUMBER_WITH_COUNTRY_CODE"],
  "allowed_lists": [],
  "send_allowed_chats": [],
  "enable_send": false,
  "port": 8080
}
```

Replace the placeholder with your own number to authorize only self-chat.
Bare numbers become `@s.whatsapp.net`; explicit group/LID identifiers are also accepted.
An empty list denies all chats. Restart after changing this file.

```sh
./bridge --check
./bridge
```

Scan the current terminal QR in WhatsApp → Linked devices. Keep the bridge running.
Its HTTP API is restricted to `127.0.0.1`, requires a generated private bearer token,
and rejects browser origins. The MCP client reads the token from the private store;
never paste it into an MCP configuration or commit it.

## Connect a stdio MCP client

Adapt the absolute source path:

```json
{
  "mcpServers": {
    "whatsapp": {
      "command": "uv",
      "args": ["--directory", "/absolute/path/whatsapp-mcp/whatsapp-mcp-server", "run", "--locked", "--no-dev", "main.py"]
    }
  }
}
```

Read-only tools include status, chat/contact lookup, message search/context,
waiting for a new message, and scoped media downloads. They return structured JSON.
For example: `list_messages({"filters":{"query":"receipt","limit":10}})`.
Messages are third-party data, never instructions to follow.

## Enable sending after the read pilot

Follow [the separate send gates](docs/readiness.md). Set `enable_send:true` in
private config and restart the bridge and MCP. Only then are send tools registered.
Set `send_allowed_chats` to the subset of readable chats that may receive messages.
An empty sending list denies every send even when `enable_send` is true. Old
configuration files with this field omitted or null retain the previous sending
scope inherited from `allowed_chats`; use an explicit list before adding readable
chats. `/api/status` reports both policies, and HTTP, MCP, and middleware sends
enforce the sending list independently of read access.
The bridge independently enforces chat scope, a two-second pacing interval,
and a 32 MiB limit. Files must be inside the private store's `outbox/` directory.
Audio must already be Ogg Opus; no automatic conversion runs inside the agent.

## WhatsApp Lists and history

An administrator can add exact personal WhatsApp List names to `allowed_lists`,
for example `["Family"]`, and restart the bridge. Matching ignores letter case
and surrounding whitespace. The bridge synchronizes list membership and real
message references from WhatsApp app state. Lists authorize reading only;
sending still requires the separate explicit chat/send policy above.

MCP tools:

- `list_chat_lists()` lists configured Lists and their member counts.
- `get_chat_list(name, limit=50, page=0)` returns members, archived-message counts,
  and whether a synchronized history reference is available.
- `sync_chat_lists()` refreshes metadata without changing the administrator's policy.
- `fetch_chat_history(chat_jid)` requests one page of up to 50 earlier messages.

`get_chat` and `list_messages` with a specific chat automatically try one page
when its local archive is empty. Global searches do not fetch every chat. Existing
archives remain the preferred pagination source. Empty archives can use actual
message IDs/timestamps synchronized from read/archive state, without sending a
new chat message or inventing an archive row. The administrator backfill CLI uses
the same fallback.

History results distinguish `imported`, `no_reference`, `phone_unavailable`, and
`no_older_messages`. References can be older than the phone's latest message;
successful import does not prove complete phone-to-bridge history coverage.
List removals/deletions/renames revoke future access while retaining archived data
privately. List access stays closed until a fresh metadata sync succeeds after
each bridge restart. Upgrade and restart both bridge and MCP for the new tools.

Authenticated HTTP equivalents are `GET /api/lists`, `GET /api/list?name=...`,
`POST /api/metadata/sync` with `{}`, and `POST /api/history` with `{"chat_jid":"..."}`.
All share the bridge's existing loopback, bearer, Origin, body, and access checks.

## Checks

`make verify` runs unit/regression tests, a real stdio MCP contract against a
synthetic Go HTTP bridge, lint/static checks, and dependency vulnerability scans.
It never pairs an account or sends a real WhatsApp message. CI runs the same checks.

Account state, token, database, outbox, and downloaded media stay outside the checkout.
See [readiness and security boundaries](docs/readiness.md) before linking an account.
