import { createServer } from "node:http";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { createCallbackHandler } from "../src/http";
import {
	chunkReplies,
	createChatWebhook,
	dedupe,
	encodeJson,
	ignoreReplies,
	type JsonValue,
	queue,
	webhookHandler,
} from "../src/index";
import { createSqliteStore } from "../src/sqlite";
import { WhatsAppAdapter } from "../src/whatsapp";

function required(name: string): string {
	const value = process.env[name];
	if (!value) throw new Error(`Configure ${name}`);
	return value;
}

const adapter = new WhatsAppAdapter({
	storeDir: required("WHATSAPP_STORE_DIR"),
});
const store = createSqliteStore(
	join(required("CHAT_WEBHOOK_STATE_DIR"), "jobs.db"),
);
const chatId = required("CHAT_ID");
const port = Number(process.env.CALLBACK_PORT ?? "8789");
if (!Number.isInteger(port) || port < 1024 || port > 65535)
	throw new Error("Invalid callback port");
const since = Date.parse(
	process.env.CHAT_WEBHOOK_SINCE ?? new Date().toISOString(),
);
if (!Number.isFinite(since)) throw new Error("Invalid CHAT_WEBHOOK_SINCE");

const app = createChatWebhook({
	store,
	adapter,
	handler: webhookHandler({
		url: required("WORKER_URL"),
		callbackBaseUrl:
			process.env.CALLBACK_BASE_URL ?? `http://127.0.0.1:${port}/callbacks`,
		decodeResult: (value): JsonValue =>
			JSON.parse(encodeJson(value)) as JsonValue,
	}),
	// Applications choose how domain results become chat messages.
	format: (result) => ({
		text: typeof result === "string" ? result : encodeJson(result),
	}),
});

app.use(
	ignoreReplies(),
	dedupe((request) => request.id),
	queue(),
	chunkReplies(),
);
// Add custom .useRequest(), .useResult(), and .useResponse() middleware here.
const server = createServer(
	createCallbackHandler({
		app,
		decodeResult: (value): JsonValue =>
			JSON.parse(encodeJson(value)) as JsonValue,
	}),
);
server.requestTimeout = 30_000;
server.headersTimeout = 10_000;
server.listen(port, "127.0.0.1");
const controller = new AbortController();
process.once("SIGTERM", () => controller.abort());
process.once("SIGINT", () => controller.abort());
let cursor = 0;
try {
	while (!controller.signal.aborted) {
		const batch = await adapter.poll({ chatId, cursor });
		for (const request of batch.requests) {
			if (Date.parse(request.occurredAt) >= since) await app.handle(request);
		}
		cursor = batch.cursor;
		await app.runNext();
		await sleep(1000, undefined, { signal: controller.signal }).catch(() => {});
	}
} finally {
	server.close();
	store.close();
}
