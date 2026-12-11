# Readiness / Estado de validación

This is a personal fork of quauhtlimtz/whatsapp-mcp, originally based on
Luke Harries's whatsapp-mcp. A manual real-account pilot on Linux/WSL passed
the read checks below with a single-member personal group. Initial read-only
personal use is recommended within this tested scope. Automated checks remain
synthetic; they never pair an account or send real WhatsApp messages.

Es un fork personal de quauhtlimtz/whatsapp-mcp, basado originalmente en
whatsapp-mcp de Luke Harries. El piloto manual con una cuenta real pasó las
comprobaciones de lectura descritas abajo, usando un grupo personal de un único
participante en Linux/WSL. Se recomienda el uso inicial de solo lectura dentro
de ese alcance; el uso prolongado y los envíos siguen pendientes.

## Offline gates / Comprobaciones sin cuenta

- [x] Locked install, lint, formatting, build, and static analysis pass.
- [x] Unit and regression suites pass, including malformed Ogg pages and signed media URLs.
- [x] Authentication, Host/Origin isolation, body limits, and send pacing pass.
- [x] Empty/invalid chat policies deny access, including old stored messages.
- [x] Sending is absent from read-only MCP tools and denied by direct bridge calls.
- [x] Outbox traversal, escaping symlinks, and oversized files are rejected.
- [x] Go HTTP + real MCP stdio integration passes with synthetic data.
- [x] Python and reachable Go dependency scans report no known vulnerabilities.
- [x] GitHub CI passes on read-only baseline `63023831602ffd2d4dd7e8ff24deac4d60dacb26`.

The [implementation CI run](https://github.com/demarchenac/whatsapp-mcp/actions/runs/48425131120)
passed. The current pull request records CI for subsequent automation changes;
their local and live checks are described below.

## Real account gates / Validación con cuenta real

Start with only the user's self-chat in `allowed_chats`, with `enable_send:false`.
A single-member personal group can also be used after checking its identity and
membership. The manual pilot initially used the self-chat, then added one such
group at the user's request. Sending remained disabled throughout.

Empezar con el chat del usuario consigo mismo y `enable_send:false`. También se
puede usar un grupo personal después de verificar que solo participa el usuario.

- [x] The user scans a current QR; the linked account matches the configured self-chat.
- [x] `get_status` reports authenticated connection and read-only mode through actual MCP stdio.
- [x] A manually placed personal-group message syncs and appears exactly once through MCP search and context.
- [x] Revoking a direct chat hides its existing history from listing, context, and media tools.
- [x] The linked account's LID/phone mapping matches the configured self-chat.
- [x] Restarting preserves the session, group message, cached attachment, and access policy.
- [x] A personal-group photo downloads, matches its stored SHA-256 and length, and decodes as JPEG.
- [x] The short read pilot receives the expected text and photo without duplicate records.
- [ ] Longer read-only use checks message coverage beyond the two controlled incoming messages.

## Manual pilot evidence / Evidencia del piloto manual

On 2026-12-09, implementation `6302383` was checked with a real account. The
application authenticated through the QR, enforced loopback bearer access, and
exposed no sending tools. Direct HTTP sends were rejected in read-only mode.
The personal group's sole participant matched the linked account. One text and
one image were then placed manually in that group; both were accessible through
the actual Python MCP client and authenticated Go bridge.

An isolation check temporarily reduced the allowlist to the group. Existing
direct-chat history remained in SQLite but became unavailable through MCP;
global listing, context, and media respected the reduced policy. The original
two-chat policy was restored and verified afterward. Multiple restarts preserved
the session without another QR and preserved the test records and attachment.
The observation extended beyond the initial three-minute pairing timeout.
Account identifiers, chat names, message contents, and attachment files remain
outside this repository.

This clears an initial read-only personal pilot. Broader routine use still needs
the longer observation above; other accounts, multi-member groups, and document,
video, or audio downloads have not received live validation.

Sending has a separate opt-in pilot: allow only self-chat, explicitly set
`enable_send:true`, restart both processes, and verify text, files, and Ogg
voice notes. Verify that each send appears in the local archive with its remote
message ID before retrying any failed request. Group chats and interactive
replies need their own account tests.

Se recomienda empezar con la lectura en el grupo personal comprobado. La lectura
habitual más amplia necesita observación adicional. Los envíos, grupos con otros
participantes y respuestas interactivas requieren su propia validación.

## Boundaries / Límites

The subsequent opt-in research automation pilot recovered the personal group's
history through the primary device and fed its source links into a durable local
queue. It reused an existing T3 research thread, delivered a real text summary to
the same single-member group, and verified the acknowledged remote ID and local
archive content. Replaying the archived input created no additional URL jobs or
summary for that research. For this opt-in phase, the bridge's sole allowed chat
was the group and sending was explicitly enabled. See [automation](automation.md).
Outbound files, audio, multi-member groups, and sustained operation remain outside
that validation.

The reusable `chat-webhook` middleware is separately tested with synthetic channels,
workers, callbacks, and SQLite stores. The live automation above used an external
consumer application; its business code and prompts are not part of this package.

Quoted text replies now have synthetic coverage for archive migration, incoming
quote preservation, author context, allowed-chat isolation, adapter propagation,
and receipt reconciliation including the quoted message ID. Actual quote
rendering on a phone remains a separate real-account check; the earlier text-send
pilot does not establish it.

Las citas de texto cuentan con pruebas sintéticas de migración, conservación del
contexto, aislamiento por chat y reconciliación. Su presentación en WhatsApp móvil
requiere una comprobación real independiente del piloto anterior.

On 2026-12-11, an external private consumer recovered three pending commands and
verified their acknowledged IDs and quote targets in the personal-group archive.
The bridge exposed two readable chats and only the group in `send_allowed_chats`.
MCP permission checks preserved the extra chat's read access and denied sending
to it without attempting a test send. User-service stop/start and restart checks
recovered the consumer automatically and preserved the linked session, research
associations, and existing receipts. Phone rendering and broader account/media
coverage remain separate checks.

La recuperación se comprobó con tres comandos pendientes del grupo personal.
La lectura adicional quedó habilitada y los envíos restringidos al grupo. Los
reinicios recuperaron el consumidor sin volver a vincular el dispositivo.

The native List/history integration adds synthetic coverage for list-only read
access, membership removal/deletion/rename, cold-cache denial, synchronized
references for empty archives, unavailable phones, concurrent history requests,
and the authenticated HTTP and real stdio MCP boundary. Tests never send to a
real account. List membership alone cannot enable sending.

On 2026-12-11 the installed bridge and an actual MCP stdio client exposed the
configured personal List's 11 contacts and 5 available references, read previously
recovered history, denied an unapproved List, and returned `no_reference` for an
empty chat. A real automatic request for another empty chat used `sync_metadata`
and returned `phone_unavailable` without sending a chat message. The earlier
diagnostic had recovered 97 messages from two contacts. These observations prove
the tested read paths and outcomes; they do not establish complete phone history.

La consulta de listas y la recuperación ya pasan por el bridge instalado y el MCP
real. La prueba distinguió falta de referencia y teléfono sin respuesta, mantuvo
los envíos limitados al grupo y no envió mensajes a los contactos de la lista.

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
