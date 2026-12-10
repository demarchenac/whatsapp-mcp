import type { IncomingMessage, ServerResponse } from "node:http";
import type { ChatWebhook } from "./app";
import type { JsonValue } from "./types";

export function createCallbackHandler<Result extends JsonValue>(options: {
	app: ChatWebhook<Result>;
	decodeResult: (value: unknown) => Result;
	path?: string;
}): (request: IncomingMessage, response: ServerResponse) => Promise<void> {
	const path = options.path ?? "/callbacks";
	return async (request, response) => {
		const send = (status: number, data: object) => {
			response.writeHead(status, {
				"Content-Type": "application/json",
				"Cache-Control": "no-store",
				"X-Content-Type-Options": "nosniff",
			});
			response.end(JSON.stringify(data));
		};
		const target = request.url ?? "/";
		if (!URL.canParse(target, "http://callback.invalid")) {
			send(400, { error: "Invalid callback URL" });
			return;
		}
		const url = new URL(target, "http://callback.invalid");
		const id = url.pathname.startsWith(`${path}/`)
			? url.pathname.slice(path.length + 1)
			: "";
		if (!/^[a-f0-9]{64}$/.test(id)) {
			send(404, { error: "Not found" });
			return;
		}
		if (request.method !== "POST") {
			send(405, { error: "POST required" });
			return;
		}
		if (request.headers.origin) {
			send(403, { error: "Browser origins are not accepted" });
			return;
		}
		const authorization = request.headers.authorization ?? "";
		const token = authorization.startsWith("Bearer ")
			? authorization.slice(7)
			: "";
		if (!options.app.verifyCallback(id, token)) {
			send(401, { error: "Invalid callback token" });
			return;
		}
		if (
			request.headers["content-type"]?.split(";")[0]?.trim() !==
			"application/json"
		) {
			send(415, { error: "JSON required" });
			return;
		}
		const chunks: Buffer[] = [];
		let size = 0;
		try {
			for await (const chunk of request) {
				const buffer = Buffer.from(chunk);
				size += buffer.byteLength;
				if (size > 128 * 1024) {
					send(413, { error: "Callback too large" });
					return;
				}
				chunks.push(buffer);
			}
			let value: unknown;
			try {
				value = JSON.parse(Buffer.concat(chunks).toString("utf8"));
			} catch {
				send(400, { error: "Invalid callback JSON" });
				return;
			}
			if (
				!value ||
				typeof value !== "object" ||
				!("result" in value) ||
				Object.keys(value).some((key) => key !== "result")
			) {
				send(400, { error: "Only a result is accepted" });
				return;
			}
			let result: Result;
			try {
				result = options.decodeResult(value.result);
			} catch {
				send(400, { error: "Invalid result" });
				return;
			}
			const outcome = await options.app.complete(id, result);
			send(200, outcome);
		} catch {
			send(500, { error: "Callback could not be completed" });
		}
	};
}
