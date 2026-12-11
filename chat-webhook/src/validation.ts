import { createHash } from "node:crypto";
import type { ChatReply, ChatRequest, JsonValue } from "./types";

export function digest(value: string): string {
	return createHash("sha256").update(value).digest("hex");
}

export function encode(value: unknown): string {
	const ancestors = new Set<object>();
	function normalize(current: unknown, depth: number): JsonValue {
		if (depth > 32) throw new Error("JSON value is too deeply nested");
		if (
			current === null ||
			typeof current === "string" ||
			typeof current === "boolean"
		)
			return current;
		if (typeof current === "number" && Number.isFinite(current)) return current;
		if (typeof current !== "object" || ancestors.has(current))
			throw new Error("A JSON value is required");
		ancestors.add(current);
		let normalized: JsonValue;
		if (Array.isArray(current))
			normalized = current.map((item) => normalize(item, depth + 1));
		else {
			if (
				Object.getPrototypeOf(current) !== Object.prototype &&
				Object.getPrototypeOf(current) !== null
			) {
				throw new Error("A plain JSON object is required");
			}
			normalized = Object.fromEntries(
				Object.entries(current)
					.sort(([left], [right]) => left.localeCompare(right))
					.map(([key, item]) => [key, normalize(item, depth + 1)]),
			);
		}
		ancestors.delete(current);
		return normalized;
	}
	const encoded = JSON.stringify(normalize(value, 0));
	if (Buffer.byteLength(encoded) > 128 * 1024)
		throw new Error("JSON value exceeds 128 KiB");
	return encoded;
}

export function validateRequest(request: ChatRequest): ChatRequest {
	validateReplyTarget(request.replyTo);
	for (const value of [request.id, request.channel, request.chatId]) {
		if (typeof value !== "string" || value.length < 1 || value.length > 256)
			throw new Error("Invalid request identity");
	}
	if (
		typeof request.text !== "string" ||
		request.text.length > 65536 ||
		!Number.isFinite(Date.parse(request.occurredAt))
	) {
		throw new Error("Invalid chat request");
	}
	return JSON.parse(encode(request)) as ChatRequest;
}

export function validateReplies(messages: ChatReply[]): ChatReply[] {
	if (messages.length > 20)
		throw new Error("A response can contain at most 20 messages");
	for (const message of messages) {
		validateReplyTarget(message.replyTo);
		if (
			typeof message.text !== "string" ||
			message.text.length < 1 ||
			message.text.length > 16000
		) {
			throw new Error("Response messages must contain 1–16000 characters");
		}
	}
	return JSON.parse(encode(messages)) as ChatReply[];
}

function validateReplyTarget(id: string | undefined): void {
	if (
		id !== undefined &&
		(typeof id !== "string" || !id || id.length > 256 || /\s|\p{Cc}/u.test(id))
	)
		throw new Error("Invalid reply target");
}
