import { requestJson } from "./network";
import { deferred, type Handler, type JsonValue } from "./types";

interface WebhookOptions<Decoder extends (value: unknown) => JsonValue> {
	url: string;
	decodeResult: Decoder;
	callbackBaseUrl?: string;
	token?: string;
	timeoutMs?: number;
}

export function webhookHandler<Decoder extends (value: unknown) => JsonValue>(
	options: WebhookOptions<Decoder>,
): Handler<ReturnType<Decoder>>;
export function webhookHandler(
	options: WebhookOptions<(value: unknown) => JsonValue>,
): Handler<JsonValue> {
	return async (request, context) => {
		const callback = options.callbackBaseUrl
			? {
					url: `${options.callbackBaseUrl.replace(/\/$/, "")}/${context.jobId}`,
					token: context.callbackToken,
				}
			: null;
		const response = await requestJson({
			url: options.url,
			body: {
				jobId: context.jobId,
				request,
				callback,
				reference: context.reference ?? null,
			},
			headers: {
				"Idempotency-Key": context.jobId,
				...(options.token ? { Authorization: `Bearer ${options.token}` } : {}),
			},
			...(options.timeoutMs ? { timeoutMs: options.timeoutMs } : {}),
		});
		if (response.status !== 202) return options.decodeResult(response.data);
		if (!callback)
			throw new Error("Asynchronous workers require a callback endpoint");
		const value = response.data;
		if (value === null) return deferred();
		if (
			typeof value !== "object" ||
			!("reference" in value) ||
			value.reference === null
		)
			return deferred();
		const reference = value.reference;
		if (
			typeof reference !== "object" ||
			!("id" in reference) ||
			typeof reference.id !== "string"
		)
			throw new Error("Invalid worker reference");
		if ("url" in reference && typeof reference.url !== "string")
			throw new Error("Invalid worker reference URL");
		return deferred({
			id: reference.id,
			...("url" in reference ? { url: reference.url as string } : {}),
		});
	};
}
