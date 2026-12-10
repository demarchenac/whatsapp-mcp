import { createServer, type IncomingMessage } from "node:http";
import { expect, it, vi } from "vitest";
import { createCallbackHandler } from "../src/http";
import {
	createChatWebhook,
	deferred,
	queue,
	webhookHandler,
} from "../src/index";
import { channel, event, listen } from "./helpers";

function decode(value: unknown): { text: string } {
	if (
		!value ||
		typeof value !== "object" ||
		!("text" in value) ||
		typeof value.text !== "string"
	)
		throw new Error("Expected text result");
	return { text: value.text };
}

async function body(
	request: IncomingMessage,
): Promise<Record<string, unknown>> {
	const chunks = [];
	for await (const chunk of request) chunks.push(Buffer.from(chunk));
	return JSON.parse(Buffer.concat(chunks).toString()) as Record<
		string,
		unknown
	>;
}

it("round-trips a queued webhook and authenticated callback through result and response plugins", async () => {
	let received: Record<string, unknown> = {};
	let identity: string | undefined;
	const worker = await listen(
		createServer(async (request, response) => {
			received = await body(request);
			identity = request.headers["idempotency-key"] as string;
			response.writeHead(202, { "Content-Type": "application/json" });
			response.end(
				JSON.stringify({
					reference: {
						id: "external-job",
						url: "https://worker.example/jobs/one",
					},
				}),
			);
		}),
	);
	const workerOptions = {
		url: worker,
		callbackBaseUrl: "http://placeholder/callbacks",
		decodeResult: decode,
	};
	const adapter = channel();
	const app = createChatWebhook<{ text: string }>({
		adapter,
		handler: webhookHandler(workerOptions),
		format: (result) => ({ text: result.text }),
	}).use(queue());
	app.useResult(async (_request, result, next) => {
		result.result.text += "!";
		await next();
	});
	app.useResponse(async (_request, result, next) => {
		result.messages[0] = { text: result.messages[0]?.text.toUpperCase() ?? "" };
		await next();
	});
	const callbackServer = await listen(
		createServer(createCallbackHandler({ app, decodeResult: decode })),
	);
	workerOptions.callbackBaseUrl = `${callbackServer}/callbacks`;
	const accepted = await app.handle(event());
	if (!("jobId" in accepted)) throw new Error("Expected job");
	expect((await app.runNext()).status).toBe("waiting");
	expect(identity).toBe(accepted.jobId);
	const callback = received.callback as { url: string; token: string };
	expect(callback.url).toBe(`${callbackServer}/callbacks/${accepted.jobId}`);
	const request = (token: string, payload: object) =>
		fetch(callback.url, {
			method: "POST",
			headers: {
				Authorization: `Bearer ${token}`,
				"Content-Type": "application/json",
			},
			body: JSON.stringify(payload),
		});
	expect((await request("wrong", { result: { text: "done" } })).status).toBe(
		401,
	);
	expect(
		(
			await request(callback.token, {
				result: { text: "done" },
				chatId: "other-chat",
			})
		).status,
	).toBe(400);
	expect(
		(await request(callback.token, { result: { text: "done" } })).status,
	).toBe(200);
	expect(
		(await request(callback.token, { result: { text: "done" } })).status,
	).toBe(200);
	expect(adapter.sent).toHaveLength(1);
	expect(adapter.sent[0]?.text).toBe("DONE!");
	expect(adapter.sent[0]?.chatId).toBe("chat-one");
	expect(app.get(accepted.jobId)?.reference?.id).toBe("external-job");
});

it("accepts a result arriving before the worker's 202 acknowledgment", async () => {
	const adapter = channel();
	const worker = await listen(
		createServer(async (request, response) => {
			const value = await body(request);
			const callback = value.callback as { url: string; token: string };
			const result = await fetch(callback.url, {
				method: "POST",
				headers: {
					Authorization: `Bearer ${callback.token}`,
					"Content-Type": "application/json",
				},
				body: JSON.stringify({ result: { text: "fast result" } }),
			});
			expect(result.status).toBe(200);
			response.writeHead(202, { "Content-Type": "application/json" });
			response.end(JSON.stringify({ reference: { id: "fast-job" } }));
		}),
	);
	const options = {
		url: worker,
		callbackBaseUrl: "http://placeholder/callbacks",
		decodeResult: decode,
	};
	const app = createChatWebhook<{ text: string }>({
		adapter,
		handler: webhookHandler(options),
		format: (result) => ({ text: result.text }),
	});
	const server = await listen(
		createServer(createCallbackHandler({ app, decodeResult: decode })),
	);
	options.callbackBaseUrl = `${server}/callbacks`;
	const result = await app.handle(event());
	expect(result.status).toBe("completed");
	expect(adapter.sent).toHaveLength(1);
	if (!("jobId" in result)) throw new Error("Expected job");
	expect(app.get(result.jobId)?.reference?.id).toBe("fast-job");
});

it("does not forward credentials on worker redirects", async () => {
	const forwarded = vi.fn();
	const worker = await listen(
		createServer((request, response) => {
			if (request.url === "/target") forwarded();
			response.writeHead(302, { Location: "/target" });
			response.end();
		}),
	);
	const app = createChatWebhook({
		adapter: channel(),
		handler: webhookHandler({
			url: worker,
			token: "synthetic-secret",
			decodeResult: decode,
		}),
	});
	await expect(app.handle(event())).rejects.toThrow("302");
	expect(forwarded).not.toHaveBeenCalled();
});

it("retains asynchronous jobs when result formatting fails and permits a corrected retry", async () => {
	let isReady = false;
	const adapter = channel();
	const app = createChatWebhook<string>({
		adapter,
		handler: () => deferred(),
		format: (result: string) => {
			if (!isReady) throw new Error("formatter not ready");
			return { text: result };
		},
	});
	const accepted = await app.handle(event());
	if (!("jobId" in accepted)) throw new Error("Expected job");
	await expect(app.complete(accepted.jobId, "result")).rejects.toThrow(
		"formatter",
	);
	isReady = true;
	expect((await app.complete(accepted.jobId, "result")).status).toBe(
		"completed",
	);
	expect(adapter.sent).toHaveLength(1);
});
