import { writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { expect, it } from "vitest";
import type { Delivery } from "../src/types";
import { validateReplies, validateRequest } from "../src/validation";
import { WhatsAppAdapter } from "../src/whatsapp";
import { directory, listen } from "./helpers";

it("preserves quote identities on input, sends, and uncertain-send reconciliation", async () => {
	const state = directory();
	const chatId = "120363000000000001@g.us";
	let payload: Record<string, unknown> | undefined;
	const server = await listen(
		createServer(async (request, response) => {
			if (request.url === "/api/status") {
				response.end(
					JSON.stringify({
						success: true,
						connected: true,
						read_only: false,
						allowed_chats: [chatId],
					}),
				);
				return;
			}
			const chunks: Buffer[] = [];
			for await (const chunk of request) chunks.push(Buffer.from(chunk));
			payload = JSON.parse(Buffer.concat(chunks).toString());
			response.end(
				JSON.stringify({ success: true, message_id: payload?.message_id }),
			);
		}),
	);
	writeFileSync(
		join(state, "config.json"),
		JSON.stringify({ port: Number(new URL(server).port) }),
		{ mode: 0o600 },
	);
	writeFileSync(join(state, "api_token"), "a".repeat(43), { mode: 0o600 });
	const database = new DatabaseSync(join(state, "messages.db"));
	database.exec(
		"CREATE TABLE messages(id TEXT,chat_jid TEXT,content TEXT,timestamp TEXT,is_from_me INTEGER,sender TEXT,reply_to_id TEXT)",
	);
	database
		.prepare("INSERT INTO messages VALUES(?,?,?,?,?,?,?)")
		.run(
			"question",
			chatId,
			"A follow-up",
			"2026-12-10T12:00:00Z",
			1,
			"synthetic",
			"original",
		);
	const adapter = new WhatsAppAdapter({ storeDir: state });
	expect((await adapter.poll({ chatId })).requests[0]?.replyTo).toBe(
		"original",
	);
	const delivery: Delivery = {
		id: "A".repeat(32),
		jobId: "job",
		channel: "whatsapp",
		chatId,
		text: "Answer",
		replyTo: "question",
		status: "pending",
	};
	await adapter.send(delivery);
	expect(payload?.reply_to_id).toBe("question");
	const insert = database.prepare("INSERT INTO messages VALUES(?,?,?,?,?,?,?)");
	insert.run(
		delivery.id,
		chatId,
		delivery.text,
		"2026-12-10T12:00:01Z",
		1,
		"synthetic",
		"wrong-parent",
	);
	expect(await adapter.reconcile(delivery)).toBeUndefined();
	database
		.prepare("UPDATE messages SET reply_to_id=? WHERE id=?")
		.run("question", delivery.id);
	expect(await adapter.reconcile(delivery)).toEqual({ id: delivery.id });
	database.close();
});

it("rejects invalid quotes on both sides of the middleware", () => {
	for (const replyTo of [
		"",
		"x".repeat(257),
		"bad\nquote",
		"bad\u0000quote",
		"two words",
	]) {
		expect(() =>
			validateRequest({
				id: "id",
				channel: "synthetic",
				chatId: "chat",
				text: "question",
				occurredAt: "2026-12-10T12:00:00Z",
				replyTo,
			}),
		).toThrow("reply target");
		expect(() => validateReplies([{ text: "answer", replyTo }])).toThrow(
			"reply target",
		);
	}
});
