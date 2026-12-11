# chat-webhook

Generic, Express-inspired chat middleware. Applications provide the work handler
and the response formatter. The package has no production npm dependencies.

**Request middleware → handler → result middleware → formatter → response middleware → channel**

```ts
import { createChatWebhook, dedupe, queue, ignoreReplies } from "chat-webhook";
import { createSqliteStore } from "chat-webhook/sqlite";
import { WhatsAppAdapter } from "chat-webhook/whatsapp";

const app = createChatWebhook({
	store: createSqliteStore("/private/chat-webhook/jobs.db"),
	adapter: new WhatsAppAdapter({ storeDir: "/private/whatsapp" }),
	handler: async (request) => ({ answer: request.text }),
	format: (result) => ({ text: result.answer }),
});

app.use(
	ignoreReplies(),
	dedupe((request) => request.text),
	queue(),
);

app.useRequest(async (request, response, next) => {
	if (!request.text.trim()) {
		response.ignore("empty");
		return;
	}
	request.text = request.text.trim();
	await next();
});

app.useResult(async (_request, response, next) => {
	response.result.answer = response.result.answer.toUpperCase();
	await next();
});

app.useResponse(async (_request, response, next) => {
	response.messages = response.messages.map((message) => ({
		text: message.text.trim(),
	}));
	await next();
});
```

`await app.handle(event)` runs synchronously by default. The optional `queue()`
plugin accepts work without calling the handler; `await app.runNext()` claims a
job. Register plugins before processing starts. Middleware must `await next()` or
return it; omitting it stops that chain. Calling it twice is an error.

Result middleware can supply `response.messages` and stop to replace the formatter.
Response middleware can transform, split, or remove outgoing messages. All reply
destinations are pinned to the original request, and the channel rechecks access.

## Quoted messages

`ChatRequest.replyTo` identifies the message quoted by an incoming event. A formatter
or response middleware can return `{ text, replyTo: request.id }` to quote that
event. Quotes are optional; applications decide how a quoted message maps to an
existing conversation. Queueing and URL deduplication do not make that decision.

The WhatsApp adapter reads `reply_to_id` when the bridge archive supports it and
keeps older archives readable. Sending a quote requires the updated bridge, which
resolves the target inside the allowed destination chat. The HTTP field is
`reply_to_id`; the optional MCP `send_message` argument has the same name. Quoted
sends currently support text. Reconciliation checks the original quote identity
as well as the delivery ID and text before confirming an uncertain send.

## Optional policies

- `dedupe(key)` selects a business identity; keys are scoped by channel and chat.
  `canonicalUrl(url)` is an optional helper for URL identity. Applications decide
  how URLs are extracted or split into requests. It never fetches or rewrites input.
- `queue()` defers dispatch. Acceptance and deduplication are committed together.
- `ignoreReplies()` prevents the channel's echo of generated messages from creating work.
- `chunkReplies(limit)` splits responses without cutting Unicode code points.
- `createMemoryStore()` is the default. Use `createSqliteStore(path)` for restart
  persistence, private file permissions, and atomic claims across processes.

A repeated request ID is always the same transport event. Different messages
create different jobs unless a business dedupe policy says otherwise. Include an
edit revision in the event ID if an application wants edits treated as new events.

## Workers and callbacks

`webhookHandler({ url, decodeResult, callbackBaseUrl })` forwards a normalized event
with an `Idempotency-Key` equal to its stable job ID. A worker can return JSON
immediately, or `202` with an optional `{ "reference": { "id": "external-task" } }`.
An asynchronous worker posts `{ "result": ... }` to the supplied callback URL using
its per-job Bearer token. It cannot choose a reply recipient.

`createCallbackHandler({ app, decodeResult })` from `chat-webhook/http` is a Node
HTTP handler. The application owns its server, TLS/proxy, timeouts, and deployment.
The decoder validates the domain result; invalid callback tokens and extra routing
fields are rejected. Alternatively a trusted local consumer calls `app.complete()`.
`app.bind(jobId, reference)` preserves an external task/thread association and
rejects replacement with a different ID.

Callbacks with the same result do not rerun completed formatting or sending.
Conflicting results are rejected. Worker leases can expire, so dispatch is at least
once: external handlers must honor the idempotency key before performing effects.
Long synchronous handlers can call `context.heartbeat()` to renew their lease.

Prepared replies and stable delivery IDs are persisted before sending. Ambiguous
delivery errors are held as `uncertain`; they are never blindly resent. An adapter
can implement `reconcile()` to confirm the original receipt. Call `app.reconcile()`
to resume only the remaining unsent parts. `onError` observes failures; dispatch
failures can be explicitly retried with `app.retry(jobId)`.

## Run the example

Node 24+, pnpm 10.34.5, and the authenticated WhatsApp bridge are required for the
WhatsApp example. The core accepts any authorized channel adapter.

```sh
pnpm install --frozen-lockfile
pnpm verify
```

The package is distributed as repository source. After building, add its folder
to a consuming application with `pnpm add /absolute/path/to/whatsapp-mcp/chat-webhook`.
The built exports include runtime modules and NodeNext-compatible declarations.

Configure `WHATSAPP_STORE_DIR`, `CHAT_WEBHOOK_STATE_DIR`, `CHAT_ID`, and `WORKER_URL`.
Then run `pnpm example:whatsapp`. The example binds callbacks to loopback and only
processes archived messages since startup; set `CHAT_WEBHOOK_SINCE` explicitly to
replay older input. For a remote worker, expose an authenticated HTTPS callback
route and configure `CALLBACK_BASE_URL`. Keep state and credentials outside Git.

[Español](README.es.md) · [T3 adapter recipe](../docs/adapters/t3.md)
