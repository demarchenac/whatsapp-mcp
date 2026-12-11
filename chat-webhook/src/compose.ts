import type { Awaitable, ChatRequest, Middleware } from "./types";

export async function compose<Context>(
	middleware: readonly Middleware<Context>[],
	request: ChatRequest,
	context: Context,
	terminal: () => Awaitable<void>,
): Promise<void> {
	let lastPosition = -1;
	async function dispatch(position: number): Promise<void> {
		if (position <= lastPosition)
			throw new Error("next() must be called at most once");
		lastPosition = position;
		const current = middleware[position];
		if (!current) {
			await terminal();
			return;
		}
		await current(request, context, () => dispatch(position + 1));
	}
	await dispatch(0);
}
