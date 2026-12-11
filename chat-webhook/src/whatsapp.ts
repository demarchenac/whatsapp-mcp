import {
	closeSync,
	constants,
	fstatSync,
	lstatSync,
	openSync,
	readFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { requestJson } from "./network";
import type { ChannelAdapter, ChatRequest, Delivery, Receipt } from "./types";

function privateFile(path: string): string {
	const descriptor = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW);
	try {
		const info = fstatSync(descriptor);
		if (!info.isFile() || (info.mode & 0o077) !== 0 || info.size > 65536)
			throw new Error("Private regular file with permissions 0600 required");
		return readFileSync(descriptor, "utf8");
	} finally {
		closeSync(descriptor);
	}
}

interface BridgeStatus {
	success: true;
	connected: boolean;
	read_only: boolean;
	allowed_chats: string[];
	send_allowed_chats: string[];
}

export class WhatsAppAdapter implements ChannelAdapter {
	private readonly directory: string;
	constructor(options: { storeDir: string }) {
		this.directory = resolve(options.storeDir);
		if (lstatSync(this.directory).isSymbolicLink())
			throw new Error("Bridge directory must not be a symlink");
	}

	private async request(
		endpoint: string,
		body?: unknown,
	): Promise<Record<string, unknown>> {
		const config = JSON.parse(
			privateFile(join(this.directory, "config.json")),
		) as { port?: unknown };
		const port = config.port;
		if (
			typeof port !== "number" ||
			!Number.isInteger(port) ||
			port < 1024 ||
			port > 65535
		)
			throw new Error("Invalid bridge port");
		const token = privateFile(join(this.directory, "api_token")).trim();
		if (!/^[A-Za-z0-9_-]{43}$/.test(token))
			throw new Error("Invalid bridge token");
		const response = await requestJson({
			url: `http://127.0.0.1:${port}/api/${endpoint}`,
			headers: { Authorization: `Bearer ${token}` },
			...(body === undefined ? {} : { body }),
		});
		if (
			!response.data ||
			typeof response.data !== "object" ||
			!("success" in response.data) ||
			response.data.success !== true
		)
			throw new Error("Bridge operation failed");
		return response.data as Record<string, unknown>;
	}

	async status(): Promise<BridgeStatus> {
		const status = await this.request("status");
		if (
			!Array.isArray(status.allowed_chats) ||
			status.allowed_chats.some((chat) => typeof chat !== "string") ||
			typeof status.connected !== "boolean" ||
			typeof status.read_only !== "boolean"
		)
			throw new Error("Invalid bridge policy");
		const allowedChats = status.allowed_chats;
		const sendingChats =
			status.send_allowed_chats === undefined
				? status.allowed_chats
				: status.send_allowed_chats;
		if (
			!Array.isArray(sendingChats) ||
			sendingChats.some(
				(chat) => typeof chat !== "string" || !allowedChats.includes(chat),
			)
		)
			throw new Error("Invalid bridge send policy");
		return {
			...status,
			send_allowed_chats: sendingChats,
		} as unknown as BridgeStatus;
	}

	private archive(): DatabaseSync {
		const path = join(this.directory, "messages.db");
		if (lstatSync(path).isSymbolicLink())
			throw new Error("Archive must not be a symlink");
		return new DatabaseSync(path, { readOnly: true });
	}

	async poll(options: {
		chatId: string;
		cursor?: number;
		limit?: number;
	}): Promise<{ requests: ChatRequest[]; cursor: number }> {
		const status = await this.status();
		if (!status.allowed_chats.includes(options.chatId))
			throw new Error("Chat is not allowed");
		const cursor = options.cursor ?? 0;
		const limit = options.limit ?? 100;
		if (
			!Number.isSafeInteger(cursor) ||
			cursor < 0 ||
			!Number.isInteger(limit) ||
			limit < 1 ||
			limit > 100
		)
			throw new Error("Invalid poll bounds");
		const database = this.archive();
		try {
			const hasReplies = database
				.prepare("PRAGMA table_info(messages)")
				.all()
				.some((column) => column.name === "reply_to_id");
			const rows = database
				.prepare(
					`SELECT rowid,id,content,timestamp,is_from_me,sender,${hasReplies ? "reply_to_id" : "'' AS reply_to_id"} FROM messages WHERE chat_jid=? AND rowid>? ORDER BY rowid LIMIT ?`,
				)
				.all(options.chatId, cursor, limit) as Array<{
				rowid: number;
				id: string;
				content: string | null;
				timestamp: string;
				is_from_me: number;
				sender: string;
				reply_to_id: string;
			}>;
			return {
				cursor: rows.at(-1)?.rowid ?? cursor,
				requests: rows.map((row) => ({
					id: row.id,
					channel: "whatsapp",
					chatId: options.chatId,
					text: row.content ?? "",
					occurredAt: new Date(row.timestamp).toISOString(),
					metadata: { fromMe: Boolean(row.is_from_me), sender: row.sender },
					...(row.reply_to_id ? { replyTo: row.reply_to_id } : {}),
				})),
			};
		} finally {
			database.close();
		}
	}

	async send(delivery: Delivery): Promise<Receipt> {
		const status = await this.status();
		if (
			delivery.channel !== "whatsapp" ||
			!status.allowed_chats.includes(delivery.chatId) ||
			!status.send_allowed_chats.includes(delivery.chatId) ||
			status.read_only ||
			!status.connected
		)
			throw new Error("Sending is not allowed");
		const response = await this.request("send", {
			recipient: delivery.chatId,
			message: delivery.text,
			message_id: delivery.id,
			...(delivery.replyTo ? { reply_to_id: delivery.replyTo } : {}),
		});
		if (response.message_id !== delivery.id)
			throw new Error("Unexpected delivery acknowledgment");
		return { id: delivery.id };
	}

	async reconcile(delivery: Delivery): Promise<Receipt | undefined> {
		const status = await this.status();
		if (
			delivery.channel !== "whatsapp" ||
			!status.allowed_chats.includes(delivery.chatId)
		)
			throw new Error("Chat is not allowed");
		const database = this.archive();
		try {
			const hasReplies = database
				.prepare("PRAGMA table_info(messages)")
				.all()
				.some((column) => column.name === "reply_to_id");
			const row = database
				.prepare(
					`SELECT content,is_from_me,${hasReplies ? "reply_to_id" : "'' AS reply_to_id"} FROM messages WHERE id=? AND chat_jid=?`,
				)
				.get(delivery.id, delivery.chatId) as
				| { content: string; is_from_me: number; reply_to_id: string }
				| undefined;
			if (
				row?.is_from_me &&
				row.content === delivery.text &&
				(!delivery.replyTo || row.reply_to_id === delivery.replyTo)
			)
				return { id: delivery.id };
			return undefined;
		} finally {
			database.close();
		}
	}
}
