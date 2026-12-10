import { timingSafeEqual } from "node:crypto";
import { compose } from "./compose";
import { complete, type ExecutionOptions, flush, outcome } from "./execution";
import { createMemoryStore, type TaskStore } from "./persistence/tasks";
import {
	type Awaitable,
	type ChannelAdapter,
	type ChatReply,
	type ChatRequest,
	DeferredResult,
	type ErrorContext,
	type ExternalReference,
	type Handler,
	type Job,
	type JsonValue,
	type Outcome,
	type Plugin,
	type RequestContext,
	type RequestMiddleware,
	type ResponseMiddleware,
	type ResultMiddleware,
} from "./types";
import { encode, validateRequest } from "./validation";

export interface ChatWebhookOptions<Result extends JsonValue> {
	handler: Handler<Result>;
	adapter: ChannelAdapter;
	store?: TaskStore;
	leaseMs?: number;
	format?: (
		result: NoInfer<Result>,
		request: ChatRequest,
	) => Awaitable<ChatReply | ChatReply[]>;
	onError?: (error: unknown, context: ErrorContext) => Awaitable<void>;
}

export class ChatWebhook<Result extends JsonValue = JsonValue> {
	private readonly requests: RequestMiddleware[] = [];
	private readonly execution: ExecutionOptions<Result>;
	private hasStarted = false;

	constructor(private readonly options: ChatWebhookOptions<Result>) {
		const leaseMs = options.leaseMs ?? 60_000;
		if (!Number.isFinite(leaseMs) || leaseMs < 100 || leaseMs > 3_600_000)
			throw new Error("Invalid lease duration");
		this.execution = {
			store: options.store ?? createMemoryStore(),
			adapter: options.adapter,
			leaseMs,
			format:
				options.format ??
				((result) => ({
					text: typeof result === "string" ? result : encode(result),
				})),
			results: [],
			responses: [],
		};
	}

	use(...plugins: Plugin<Result>[]): this {
		for (const plugin of plugins) {
			if (!plugin.name) throw new Error("Plugins need a name");
			if (plugin.request) this.useRequest(plugin.request);
			if (plugin.result) this.useResult(plugin.result);
			if (plugin.response) this.useResponse(plugin.response);
		}
		return this;
	}

	useRequest(...middleware: RequestMiddleware[]): this {
		this.assertConfigurable();
		this.requests.push(...middleware);
		return this;
	}

	useResult(...middleware: ResultMiddleware<Result>[]): this {
		this.assertConfigurable();
		this.execution.results.push(...middleware);
		return this;
	}

	useResponse(...middleware: ResponseMiddleware[]): this {
		this.assertConfigurable();
		this.execution.responses.push(...middleware);
		return this;
	}

	private assertConfigurable(): void {
		if (this.hasStarted)
			throw new Error("Register middleware before processing requests");
	}

	private async report(error: unknown, context: ErrorContext): Promise<never> {
		await this.options.onError?.(error, context);
		throw error;
	}

	async handle(input: ChatRequest): Promise<Outcome> {
		this.hasStarted = true;
		const request = validateRequest(input);
		const origin = {
			id: request.id,
			channel: request.channel,
			chatId: request.chatId,
		};
		const context: RequestContext = {
			queued: false,
			ignore(reason) {
				this.outcome = { status: "ignored", reason };
			},
			isGenerated: (candidate) => this.execution.store.isGenerated(candidate),
		};
		try {
			await compose(this.requests, request, context, async () => {
				if (context.outcome) return;
				const normalized = validateRequest({ ...request, ...origin });
				const accepted = this.execution.store.accept(
					normalized,
					context.dedupeKey,
				);
				if (!accepted.created) {
					context.outcome = {
						status: "duplicate",
						jobId: accepted.job.id,
						...(accepted.job.reference
							? { reference: accepted.job.reference }
							: {}),
					};
					return;
				}
				if (context.queued) {
					context.outcome = { status: "accepted", jobId: accepted.job.id };
					return;
				}
				context.outcome = await this.dispatch(accepted.job.id);
			});
			return (
				context.outcome ?? {
					status: "ignored",
					reason: "Middleware stopped the request",
				}
			);
		} catch (error) {
			return this.report(error, { request });
		}
	}

	private async dispatch(id?: string, shouldReport = false): Promise<Outcome> {
		const job = this.execution.store.claim(id, this.execution.leaseMs);
		if (!job?.lease) {
			if (!id) return { status: "ignored", reason: "No queued jobs" };
			const current = this.execution.store.get(id);
			if (!current) throw new Error("Unknown job");
			return outcome(current);
		}
		const token = job.lease.token;
		try {
			const result = await this.options.handler(structuredClone(job.request), {
				jobId: job.id,
				callbackToken: job.callbackToken,
				...(job.reference ? { reference: job.reference } : {}),
				heartbeat: () =>
					this.execution.store.heartbeat(job.id, token, this.execution.leaseMs),
			});
			if (result instanceof DeferredResult) {
				this.execution.store.wait(job.id, token, result.reference);
				const current = this.execution.store.get(job.id);
				if (!current) throw new Error("Unknown job");
				return outcome(current);
			}
			return await complete(this.execution, job.id, result, token);
		} catch (error) {
			this.execution.store.fail(job.id, error, token);
			if (shouldReport)
				return this.report(error, { request: job.request, jobId: job.id });
			throw error;
		}
	}

	async runNext(): Promise<Outcome> {
		this.hasStarted = true;
		const recovery = this.execution.store.recoverable();
		if (recovery?.result !== undefined)
			return this.complete(recovery.id, recovery.result as Result);
		return this.dispatch(undefined, true);
	}

	async complete(id: string, result: Result): Promise<Outcome> {
		this.hasStarted = true;
		const job = this.execution.store.get(id);
		if (!job) throw new Error("Unknown job");
		try {
			return await complete(this.execution, id, result);
		} catch (error) {
			return this.report(error, { request: job.request, jobId: id });
		}
	}

	async reconcile(id: string): Promise<Outcome> {
		const job = this.execution.store.get(id);
		if (!job) throw new Error("Unknown job");
		for (const delivery of job.deliveries ?? []) {
			if (delivery.status !== "uncertain" && delivery.status !== "delivering")
				continue;
			const receipt = await this.options.adapter.reconcile?.(
				structuredClone(delivery),
			);
			if (receipt) this.execution.store.acknowledge(id, delivery.id, receipt);
		}
		return flush(this.execution, id);
	}

	verifyCallback(id: string, token: string): boolean {
		const job = this.execution.store.get(id);
		if (!job) return false;
		const actual = Buffer.from(token);
		const expected = Buffer.from(job.callbackToken);
		return (
			actual.length === expected.length && timingSafeEqual(actual, expected)
		);
	}

	get(id: string): Job | undefined {
		return this.execution.store.get(id);
	}
	bind(id: string, reference: ExternalReference): void {
		this.execution.store.bind(id, reference);
	}
	retry(id: string): void {
		this.execution.store.retry(id);
	}
}

export function createChatWebhook<Result extends JsonValue>(
	options: ChatWebhookOptions<Result>,
): ChatWebhook<Result> {
	return new ChatWebhook(options);
}
