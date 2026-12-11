# Upstream

- Original project: https://github.com/lharries/whatsapp-mcp
- Starting fork: https://github.com/quauhtlimtz/whatsapp-mcp
- Starting commit: `bed0c6edb00575a22c6535aa5459941e713908e2`
- License: MIT; original attribution is preserved in `LICENSE`.

The full `whatsmeow-patched` copy was removed. The module now uses an explicit
upstream pseudo-version, recorded with checksums in `go.mod` and `go.sum`.
The current upstream `getButtonTypeFromMessage` no longer classifies list/button
responses as business messages, so the previous local patch is unnecessary.

The MCP API now returns structured message/chat objects and requires a chat
identifier for message context. The mutable `monitor_chat`/`unmonitor_chat`
tools were removed: access is configured outside MCP. Search uses a bounded
filters object. `wait_for_message` uses literal text matching rather than
unbounded regular expressions.

To update dependencies, change the upstream module version, run `go mod tidy`
and `uv lock --upgrade`, then run `make verify`. Do not restore an untracked
local module replacement to work around a protocol failure.
