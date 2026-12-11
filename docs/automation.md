# Generic chat automation

[chat-webhook](../chat-webhook/README.md) is an optional TypeScript middleware
package alongside the Go/Python WhatsApp MCP. It handles the communication
lifecycle; applications supply their work and response handlers.

```text
authorized channel event
  → request middleware
  → handler / external worker
  → result middleware
  → application formatter
  → response middleware
  → original channel
```

Plugins use `await next()` to continue and can short circuit their stage. Queueing,
business deduplication, generated-reply filtering, and response splitting are
optional. Queue admission and the selected dedupe identity are persisted in one
transaction. Memory and private SQLite stores implement the same contract.

Workers can return a result immediately or acknowledge asynchronous work. Later
callbacks use a token limited to one job and cannot replace its recipient. Result
and response middleware run for both paths. External task references can be bound
once and reused for repeated source events.

The package ships a WhatsApp adapter, an authenticated callback HTTP handler,
a configurable worker-webhook handler, and a small example. The
[T3 recipe](adapters/t3.md) describes an optional consumer. Project selection,
prompts, business logic, and task output schemas belong in the consuming app.

## Configure a consumer

Node 24+ and pnpm are required for the optional middleware package:

```sh
make setup-comms
make test-comms
```

Build and pair the WhatsApp bridge first using its normal setup. Give it an
explicit chat policy. Sending stays disabled by default; enabling it is an
administrator action. The WhatsApp adapter checks that policy before each send
and each historical poll.

Use `allowed_chats` for readable chats and `send_allowed_chats` for the subset
that may receive replies. The authenticated status endpoint reports both lists.
An application can require sending only to its inbox while other chats remain
available for authorized reading. New generated configurations deny sending to
every chat until an explicit sending list and `enable_send:true` are configured.

Applications may embed the library or adapt
[the configurable example](../chat-webhook/examples/whatsapp.ts). Private queue
files, bridge tokens, webhook credentials, and channel configuration stay outside
the checkout. Incoming text, links, and worker results are untrusted data.

## Delivery guarantees

The bridge accepts an optional uppercase alphanumeric `message_id` (10–64
characters) and returns it as structured data. The middleware saves replies and
stable delivery IDs before sending. Repeated callbacks do not repeat completed
formatting or delivery. An uncertain send is retained until its remote identity
can be reconciled; it is not blindly resent.

Worker leases allow recovery after a crash. Dispatch is therefore at least once:
external workers must use the supplied idempotency key for their own side effects.
Transport acknowledgments do not provide a universal exactly-once guarantee.

## Administrator history recovery

The bridge preserves links in text and image/video/document captions. Stop its
normal process before requesting earlier history with the same private store:

```sh
./bridge --backfill-chat ALLOWED_CHAT_JID --backfill-since 2026-12-09T00:00:00-05:00
```

The existing linked session requests pages of 50 older messages from the primary
phone, starting from the oldest archived message or a synchronized message reference
when the archive is empty. The operation is chat-scoped,
bounded by timeout/page count, and independent of ordinary message sending.
Restart the bridge afterward. History availability depends on the phone.
Authorizing the chat by number is separate from recovering its past messages.
The paginator needs a real message ID and timestamp as its starting anchor.
Read/archive app-state metadata can provide these without an archived message.
Either an incoming or outgoing reference works. Missing references and a phone
that does not answer remain explicit outcomes, not permission changes or requests
to send a chat message. See [the MCP tools and HTTP routes](../README.md#whatsapp-lists-and-history).
