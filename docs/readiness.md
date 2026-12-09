# Readiness / Estado de validación

This is a personal fork of quauhtlimtz/whatsapp-mcp, originally based on
Luke Harries's whatsapp-mcp. Its current scope is a controlled, read-only pilot
on Linux/WSL. Passing local checks does not prove that current WhatsApp servers
accept pairing, sync, downloads, or outbound messages.

Es un fork personal de quauhtlimtz/whatsapp-mcp, basado originalmente en
whatsapp-mcp de Luke Harries. El alcance inicial es un piloto controlado de
solo lectura en Linux/WSL. Las pruebas locales no sustituyen la validación
con una cuenta real.

## Offline gates / Comprobaciones sin cuenta

- [x] Locked install, lint, formatting, build, and static analysis pass.
- [x] Unit and regression suites pass, including malformed Ogg pages and signed media URLs.
- [x] Authentication, Host/Origin isolation, body limits, and send pacing pass.
- [x] Empty/invalid chat policies deny access, including old stored messages.
- [x] Sending is absent from read-only MCP tools and denied by direct bridge calls.
- [x] Outbox traversal, escaping symlinks, and oversized files are rejected.
- [x] Go HTTP + real MCP stdio integration passes with synthetic data.
- [x] Python and reachable Go dependency scans report no known vulnerabilities.
- [ ] GitHub CI passes on the proposed commit.

## Real account gates / Validación con cuenta real

Start with only the user's self-chat in `allowed_chats`, with `enable_send:false`.
Leave sending disabled until the read pilot has passed.

Empezar únicamente con el chat del usuario consigo mismo y `enable_send:false`.

- [ ] The user scans a current QR and confirms the correct linked device.
- [ ] `get_status` reports authenticated connection and read-only mode.
- [ ] A new message placed manually in self-chat syncs and appears through MCP.
- [ ] A message in a different chat stays unavailable through search, context, and media tools.
- [ ] Self-chat LID/phone identity resolution works on this account.
- [ ] Restarting preserves the session and access policy.
- [ ] A self-chat photo/document downloads and opens correctly.
- [ ] A read-only use period completes without duplicated or silently missing messages.

Only after those gates should the fork be recommended for routine reading.
Sending has a separate opt-in pilot: allow only self-chat, explicitly set
`enable_send:true`, restart both processes, and verify text, files, and Ogg
voice notes. Verify that each send appears in the local archive with its remote
message ID before retrying any failed request. Group chats and interactive
replies need their own account tests.

Solo después de estas comprobaciones se recomienda la lectura habitual.
Los envíos, grupos y respuestas interactivas requieren validación adicional.

## Boundaries / Límites

- This is an unofficial WhatsApp Web client. Protocol changes can break it.
- The allowlist limits this application's archive and MCP access. The linked device
  still holds an account session and receives WhatsApp protocol events beyond those chats.
- Local data is plaintext, protected by private filesystem permissions; it is not an encrypted archive.
- Processes running as the same OS user can read the files and token. This is not a sandbox
  against another agent with shell access as that user.
- Existing data from removed chats is hidden by access policy, not automatically deleted.
- Configuration changes require restarting the bridge; send-tool visibility also requires restarting MCP.
- Media is capped at 32 MiB. Voice notes must already be Ogg Opus; automatic ffmpeg conversion was removed.
- HTTP timeouts do not prove that a remote send failed. Inspect the chat before retrying a timed-out send.
- Native Windows has not been validated. Use WSL for the initial pilot.
