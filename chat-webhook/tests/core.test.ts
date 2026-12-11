import { describe, expect, it, vi } from "vitest";
import { chunkReplies, createChatWebhook, queue } from "../src/index";
import { channel, event } from "./helpers";

describe("Express-style lifecycle", () => {
	it("composes request, handler, result, formatter, and response in order", async () => {
		const order: string[] = [];
		const adapter = channel();
		const app = createChatWebhook({
			adapter,
			handler: async (request) => {
				order.push("handler");
				return { message: request.text };
			},
			format: (result) => {
				order.push("format");
				return { text: result.message };
			},
		});
		app.useRequest(async (request, _response, next) => {
			order.push("request-before");
			request.text = "hello";
			await next();
			order.push("request-after");
		});
		app.useResult(async (_request, result, next) => {
			order.push("result");
			result.result.message += " world";
			await next();
		});
		app.useResponse(async (_request, response, next) => {
			order.push("response");
			response.messages = response.messages.map((message) => ({
				text: message.text.toUpperCase(),
			}));
			await next();
		});
		expect((await app.handle(event())).status).toBe("completed");
		expect(order).toEqual([
			"request-before",
			"handler",
			"result",
			"format",
			"response",
			"request-after",
		]);
		expect(adapter.sent.map((message) => message.text)).toEqual([
			"HELLO WORLD",
		]);
		expect(() => app.use(queue())).toThrow("before processing");
	});

	it("allows request and result handlers to short circuit independently", async () => {
		const handler = vi.fn(async () => "worker");
		const adapter = channel();
		const ignored = createChatWebhook({ adapter, handler });
		ignored.useRequest((_request, response) => response.ignore("not relevant"));
		expect(await ignored.handle(event())).toEqual({
			status: "ignored",
			reason: "not relevant",
		});
		expect(handler).not.toHaveBeenCalled();
		const formatter = vi.fn(() => ({ text: "formatter" }));
		const app = createChatWebhook({ adapter, handler, format: formatter });
		app.useResult((_request, result) => {
			result.messages = [{ text: "custom result handler" }];
		});
		await app.handle(event());
		expect(formatter).not.toHaveBeenCalled();
		expect(adapter.sent[0]?.text).toBe("custom result handler");
	});

	it("rejects double next without delivering a second reply", async () => {
		const adapter = channel();
		const onError = vi.fn();
		const app = createChatWebhook({ adapter, handler: () => "reply", onError });
		app.useRequest(async (_request, _response, next) => {
			await next();
			await next();
		});
		await expect(app.handle(event())).rejects.toThrow("at most once");
		expect(adapter.sent).toHaveLength(1);
		expect(onError).toHaveBeenCalledOnce();
	});

	it("pins the reply destination even when request middleware mutates routing fields", async () => {
		const adapter = channel();
		const app = createChatWebhook({ adapter, handler: () => "reply" });
		app.useRequest(async (request, _response, next) => {
			Object.assign(request, {
				chatId: "someone-else",
				channel: "another-channel",
			});
			await next();
		});
		await app.handle(event());
		expect(adapter.sent[0]?.chatId).toBe("chat-one");
		expect(adapter.sent[0]?.channel).toBe("fake");
	});

	it("formats arbitrary business results and splits Unicode responses", async () => {
		const adapter = channel();
		const app = createChatWebhook({
			adapter,
			handler: () => ({ ticket: 42 }),
			format: () => ({ text: "🙂🙂🙂" }),
		});
		app.use(chunkReplies(2));
		await app.handle(event());
		expect(adapter.sent.map((message) => message.text)).toEqual(["🙂🙂", "🙂"]);
		expect(new Set(adapter.sent.map((message) => message.id)).size).toBe(2);
	});

	it("reports the actual queued request and keeps a failed task retryable", async () => {
		const adapter = channel();
		const onError = vi.fn();
		let shouldFail = true;
		const app = createChatWebhook({
			adapter,
			onError,
			handler: () => {
				if (shouldFail) throw new Error("synthetic failure");
				return "recovered";
			},
		});
		app.use(queue());
		const accepted = await app.handle(event());
		if (!("jobId" in accepted)) throw new Error("Expected job");
		await expect(app.runNext()).rejects.toThrow("synthetic failure");
		expect(onError.mock.calls[0]?.[1].request.id).toBe("one");
		shouldFail = false;
		app.retry(accepted.jobId);
		await app.runNext();
		expect(adapter.sent[0]?.text).toBe("recovered");
	});
});
