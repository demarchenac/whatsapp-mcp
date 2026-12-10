import { request as httpRequest } from "node:http";
import { request as httpsRequest } from "node:https";
import { encode } from "./validation";

export async function requestJson(options: {
	url: string;
	body?: unknown;
	headers?: Record<string, string>;
	timeoutMs?: number;
}): Promise<{ status: number; data: unknown }> {
	const url = new URL(options.url);
	if (
		!["http:", "https:"].includes(url.protocol) ||
		url.username ||
		url.password
	)
		throw new Error("Invalid HTTP endpoint");
	const body = options.body === undefined ? undefined : encode(options.body);
	const request = (url.protocol === "https:" ? httpsRequest : httpRequest)(
		url,
		{
			method: body === undefined ? "GET" : "POST",
			signal: AbortSignal.timeout(options.timeoutMs ?? 30_000),
			headers: {
				"User-Agent": "chat-webhook/0.1",
				"Content-Type": "application/json",
				...options.headers,
			},
		},
	);
	return new Promise((resolve, reject) => {
		request.on("error", () => reject(new Error("HTTP operation unavailable")));
		request.on("response", async (response) => {
			try {
				const status = response.statusCode ?? 500;
				if (status < 200 || status >= 300) {
					response.resume();
					throw new Error(`HTTP operation rejected (${status})`);
				}
				const chunks: Buffer[] = [];
				let size = 0;
				for await (const chunk of response) {
					const buffer = Buffer.from(chunk);
					size += buffer.byteLength;
					if (size > 128 * 1024) {
						response.destroy();
						throw new Error("HTTP response too large");
					}
					chunks.push(buffer);
				}
				const text = Buffer.concat(chunks).toString("utf8");
				resolve({ status, data: text ? JSON.parse(text) : null });
			} catch (error) {
				reject(
					error instanceof Error ? error : new Error("Invalid HTTP response"),
				);
			}
		});
		request.end(body);
	});
}
