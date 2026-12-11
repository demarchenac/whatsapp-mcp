import { mkdtempSync, rmSync } from "node:fs";
import type { Server } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach } from "vitest";
import type { ChatRequest, Delivery, Receipt } from "../src/types";

const cleanup: Array<() => unknown> = [];
afterEach(() => {
	for (const handle of cleanup.splice(0).reverse()) handle();
});

export function directory(): string {
	const path = mkdtempSync(join(tmpdir(), "chat-webhook-"));
	cleanup.push(() => rmSync(path, { recursive: true, force: true }));
	return path;
}

export function track<Value extends { close(): void }>(value: Value): Value {
	cleanup.push(() => value.close());
	return value;
}

export async function listen(server: Server): Promise<string> {
	await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
	cleanup.push(() => {
		server.closeAllConnections();
		server.close();
	});
	const address = server.address();
	if (!address || typeof address === "string")
		throw new Error("Expected TCP fixture");
	return `http://127.0.0.1:${address.port}`;
}

export function event(id = "one", chatId = "chat-one"): ChatRequest {
	return {
		id,
		channel: "fake",
		chatId,
		text: "https://example.com/source",
		occurredAt: "2026-12-10T12:00:00Z",
	};
}

export function channel() {
	const sent: Delivery[] = [];
	return {
		sent,
		async send(delivery: Delivery): Promise<Receipt> {
			sent.push(delivery);
			return { id: delivery.id };
		},
	};
}
