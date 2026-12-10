import type {
	Awaitable,
	ChatRequest,
	RequestPlugin,
	ResponsePlugin,
} from "./types";

export function queue(): RequestPlugin {
	return {
		name: "queue",
		request: async (_request, context, next) => {
			context.queued = true;
			await next();
		},
	};
}

export function dedupe(
	key: (request: ChatRequest) => Awaitable<string | undefined>,
): RequestPlugin {
	return {
		name: "dedupe",
		request: async (request, context, next) => {
			const identity = await key(request);
			if (identity !== undefined) {
				if (!identity || identity.length > 2048)
					throw new Error("Dedupe keys must contain 1–2048 characters");
				context.dedupeKey = identity;
			}
			await next();
		},
	};
}

export function ignoreReplies(): RequestPlugin {
	return {
		name: "ignore-replies",
		request: async (request, context, next) => {
			if (context.isGenerated(request)) {
				context.ignore("Generated reply");
				return;
			}
			await next();
		},
	};
}

export function chunkReplies(maxCharacters = 4000): ResponsePlugin {
	if (
		!Number.isInteger(maxCharacters) ||
		maxCharacters < 1 ||
		maxCharacters > 16000
	)
		throw new Error("Invalid chunk size");
	return {
		name: "chunk-replies",
		response: async (_request, context, next) => {
			context.messages = context.messages.flatMap((message) => {
				const characters = Array.from(message.text);
				const chunks = [];
				for (
					let offset = 0;
					offset < characters.length;
					offset += maxCharacters
				) {
					chunks.push({
						...message,
						text: characters.slice(offset, offset + maxCharacters).join(""),
					});
				}
				return chunks;
			});
			await next();
		},
	};
}
