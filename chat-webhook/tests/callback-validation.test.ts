import { createServer, request } from "node:http";
import { expect, it } from "vitest";
import { createCallbackHandler } from "../src/http";
import { createChatWebhook, deferred } from "../src/index";
import { channel, event, listen } from "./helpers";

it("rejects malformed callback requests and keeps serving valid callbacks", async () => {
	const adapter = channel();
	const app = createChatWebhook<string>({
		adapter,
		handler: () => deferred(),
	});
	const accepted = await app.handle(event());
	if (!("jobId" in accepted)) throw new Error("Expected job");
	const server = await listen(
		createServer(
			createCallbackHandler({
				app,
				decodeResult(value) {
					if (typeof value !== "string") throw new Error("Expected string");
					return value;
				},
			}),
		),
	);
	const malformedStatus = await new Promise<number>((resolve, reject) => {
		const malformed = request(server, { path: "http://[" }, (response) => {
			response.resume();
			response.on("end", () => resolve(response.statusCode ?? 0));
		});
		malformed.on("error", reject);
		malformed.end();
	});
	expect(malformedStatus).toBe(400);
	const token = app.get(accepted.jobId)?.callbackToken;
	const callback = `${server}/callbacks/${accepted.jobId}`;
	const headers = {
		Authorization: `Bearer ${token}`,
		"Content-Type": "application/json",
	};
	const post = (body: string, extraHeaders: Record<string, string> = {}) =>
		fetch(callback, {
			method: "POST",
			headers: { ...headers, ...extraHeaders },
			body,
		});
	expect((await post("{")).status).toBe(400);
	expect((await post('{"result":42}')).status).toBe(400);
	expect((await post("{}", { "Content-Type": "text/plain" })).status).toBe(415);
	expect((await post("{}", { Origin: "https://example.com" })).status).toBe(
		403,
	);
	expect((await fetch(callback, { headers })).status).toBe(405);
	expect((await post(" ".repeat(128 * 1024 + 1))).status).toBe(413);
	expect(adapter.sent).toHaveLength(0);
	expect((await post('{"result":"safe reply"}')).status).toBe(200);
	expect(adapter.sent.map((delivery) => delivery.text)).toEqual(["safe reply"]);
});
