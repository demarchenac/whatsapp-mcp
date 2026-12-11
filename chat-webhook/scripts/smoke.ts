import assert from "node:assert/strict";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createChatWebhook, deferred } from "chat-webhook";
import { createCallbackHandler } from "chat-webhook/http";
import { createSqliteStore } from "chat-webhook/sqlite";
import { WhatsAppAdapter } from "chat-webhook/whatsapp";

const directory = mkdtempSync(join(tmpdir(), "chat-webhook-build-"));
const store = createSqliteStore(join(directory, "state.db"));
try {
	const app = createChatWebhook<string>({
		store,
		adapter: { send: async (delivery) => ({ id: delivery.id }) },
		handler: () => deferred(),
	});
	assert.equal(
		typeof createCallbackHandler({ app, decodeResult: String }),
		"function",
	);
	assert.equal(typeof WhatsAppAdapter, "function");
	const accepted = await app.handle({
		id: "build",
		channel: "fake",
		chatId: "fake",
		text: "synthetic",
		occurredAt: "2026-12-10T12:00:00Z",
	});
	assert.ok("jobId" in accepted);
	assert.equal(
		(await app.complete(accepted.jobId, "packaged exports work")).status,
		"completed",
	);
	console.log("Built runtime exports and NodeNext declarations passed");
} finally {
	store.close();
	rmSync(directory, { recursive: true, force: true });
}
