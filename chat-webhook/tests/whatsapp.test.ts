import { chmodSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { expect, it } from "vitest";
import { canonicalUrl } from "../src/index";
import type { Delivery } from "../src/types";
import { WhatsAppAdapter } from "../src/whatsapp";
import { directory, listen } from "./helpers";

it("uses the authenticated policy for historical polling and every outgoing send", async () => {
	const state = directory();
	const allowed = "120363000000000001@g.us";
	let chats = [allowed];
	let sendingChats: unknown;
	let sends = 0;
	const server = await listen(
		createServer((request, response) => {
			if (request.headers.authorization !== `Bearer ${"a".repeat(43)}`) {
				response.writeHead(401);
				response.end();
				return;
			}
			response.setHeader("Content-Type", "application/json");
			if (request.url === "/api/status") {
				response.end(
					JSON.stringify({
						success: true,
						connected: true,
						read_only: false,
						allowed_chats: chats,
						...(sendingChats === undefined
							? {}
							: { send_allowed_chats: sendingChats }),
					}),
				);
				return;
			}
			sends++;
			response.end(
				JSON.stringify({ success: true, message_id: "A".repeat(32) }),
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
		"CREATE TABLE messages(id TEXT,chat_jid TEXT,content TEXT,timestamp TEXT,is_from_me INTEGER,sender TEXT)",
	);
	const insert = database.prepare("INSERT INTO messages VALUES(?,?,?,?,?,?)");
	insert.run(
		"allowed",
		allowed,
		"synthetic allowed",
		"2026-12-10T12:00:00Z",
		1,
		"synthetic",
	);
	insert.run(
		"blocked",
		"another-chat",
		"must stay hidden",
		"2026-12-10T12:00:00Z",
		0,
		"synthetic",
	);
	database.close();
	const adapter = new WhatsAppAdapter({ storeDir: state });
	const result = await adapter.poll({ chatId: allowed });
	expect(result.requests.map((request) => request.id)).toEqual(["allowed"]);
	await expect(adapter.poll({ chatId: "another-chat" })).rejects.toThrow(
		"not allowed",
	);
	const delivery: Delivery = {
		id: "A".repeat(32),
		jobId: "fake",
		channel: "whatsapp",
		chatId: allowed,
		text: "outgoing",
		status: "pending",
	};
	await adapter.send(delivery);
	expect(sends).toBe(1);
	chats.push("another-chat");
	sendingChats = [allowed];
	expect(
		(await adapter.poll({ chatId: "another-chat" })).requests,
	).toHaveLength(1);
	await expect(
		adapter.send({ ...delivery, chatId: "another-chat" }),
	).rejects.toThrow("not allowed");
	await adapter.send(delivery);
	expect(sends).toBe(2);
	sendingChats = [];
	await expect(adapter.send(delivery)).rejects.toThrow("not allowed");
	for (const invalid of [null, true, [123], ["outside-policy"]]) {
		sendingChats = invalid;
		await expect(adapter.status()).rejects.toThrow("send policy");
	}
	sendingChats = undefined;
	chats = [];
	await expect(adapter.send(delivery)).rejects.toThrow("not allowed");
	expect(sends).toBe(2);
	chmodSync(join(state, "api_token"), 0o644);
	await expect(adapter.status()).rejects.toThrow("0600");
});

it("offers URL identity as an opt-in policy without changing the request", () => {
	expect(canonicalUrl("https://youtu.be/abcdefghijk?si=tracking&t=10")).toBe(
		canonicalUrl("https://www.youtube.com/watch?v=abcdefghijk"),
	);
	expect(canonicalUrl("https://instagram.com/reel/ABCDE/?jplx=tracking")).toBe(
		canonicalUrl("https://www.instagram.com/reel/ABCDE/"),
	);
	expect(canonicalUrl("https://example.com/story?id=1")).not.toBe(
		canonicalUrl("https://example.com/story?id=2"),
	);
	expect(canonicalUrl("https://example.com/#/one")).not.toBe(
		canonicalUrl("https://example.com/#/two"),
	);
});
