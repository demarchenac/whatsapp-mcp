import { compose } from "./compose";
import type { TaskStore } from "./persistence/tasks";
import type {
	Awaitable,
	ChannelAdapter,
	ChatReply,
	ChatRequest,
	Job,
	JsonValue,
	Outcome,
	ResponseContext,
	ResponseMiddleware,
	ResultContext,
	ResultMiddleware,
} from "./types";
import { validateReplies } from "./validation";

export interface ExecutionOptions<Result extends JsonValue> {
	store: TaskStore;
	adapter: ChannelAdapter;
	leaseMs: number;
	format: (
		result: Result,
		request: ChatRequest,
	) => Awaitable<ChatReply | ChatReply[]>;
	results: ResultMiddleware<Result>[];
	responses: ResponseMiddleware[];
}

export function outcome(job: Job): Outcome {
	return {
		status: job.status,
		jobId: job.id,
		...(job.reference ? { reference: job.reference } : {}),
	};
}

export async function flush<Result extends JsonValue>(
	options: ExecutionOptions<Result>,
	id: string,
): Promise<Outcome> {
	while (true) {
		const delivery = options.store.nextDelivery(id, options.leaseMs);
		if (!delivery?.lease) break;
		const token = delivery.lease.token;
		try {
			const receipt = await options.adapter.send(structuredClone(delivery));
			options.store.acknowledge(id, delivery.id, receipt, token);
		} catch {
			options.store.uncertain(id, delivery.id, token);
			throw new Error(
				"Delivery is uncertain; reconcile its identity before retrying",
			);
		}
	}
	const job = options.store.get(id);
	if (!job) throw new Error("Unknown job");
	return outcome(job);
}

export async function complete<Result extends JsonValue>(
	options: ExecutionOptions<Result>,
	id: string,
	result: Result,
	workerToken?: string,
): Promise<Outcome> {
	const reservation = options.store.beginResult(
		id,
		result,
		options.leaseMs,
		workerToken,
	);
	if (reservation.token) {
		try {
			const resultContext: ResultContext<Result> = {
				jobId: id,
				result: structuredClone(result),
			};
			await compose(
				options.results,
				structuredClone(reservation.job.request),
				resultContext,
				async () => {
					const formatted = await options.format(
						resultContext.result,
						structuredClone(reservation.job.request),
					);
					resultContext.messages = Array.isArray(formatted)
						? formatted
						: [formatted];
				},
			);
			const responseContext: ResponseContext = {
				jobId: id,
				messages: resultContext.messages ?? [],
			};
			await compose(
				options.responses,
				structuredClone(reservation.job.request),
				responseContext,
				() => {},
			);
			options.store.prepareReplies(
				id,
				reservation.token,
				validateReplies(responseContext.messages),
			);
		} catch (error) {
			options.store.fail(id, error, reservation.token);
			throw error;
		}
	}
	return flush(options, id);
}
