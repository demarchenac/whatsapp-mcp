import { randomBytes, randomUUID } from "node:crypto";
import type {
	ChatReply,
	ChatRequest,
	ExternalReference,
	Job,
	JsonValue,
} from "../types";
import { digest, encode } from "../validation";
import { acknowledge, markUncertain, takeDelivery } from "./deliveries";
import type { AtomicDriver, Records } from "./driver";
import { memoryDriver } from "./memory";

function required(records: Records, id: string): Job {
	const job = records.get(id);
	if (!job) throw new Error("Unknown job");
	return job;
}

function bindReference(job: Job, reference: ExternalReference): void {
	if (
		!reference.id ||
		reference.id.length > 512 ||
		(job.reference && job.reference.id !== reference.id)
	) {
		throw new Error("A job cannot be rebound to another external task");
	}
	encode(reference);
	job.reference = structuredClone(reference);
}

export class TaskStore {
	constructor(private readonly driver: AtomicDriver = memoryDriver()) {}

	get(id: string): Job | undefined {
		return this.driver.transaction((records) => records.get(id));
	}

	isGenerated(request: ChatRequest): boolean {
		return this.driver.transaction((records) => records.hasDelivery(request));
	}

	recoverable(): Job | undefined {
		return this.driver.transaction((records) => records.nextResult(Date.now()));
	}

	accept(request: ChatRequest, key?: string): { created: boolean; job: Job } {
		const id = digest(
			JSON.stringify([request.channel, request.chatId, request.id]),
		);
		const dedupeKey =
			key === undefined
				? undefined
				: JSON.stringify([request.channel, request.chatId, key]);
		return this.driver.transaction((records) => {
			const existing =
				records.get(id) ?? (dedupeKey ? records.findKey(dedupeKey) : undefined);
			if (existing) return { created: false, job: existing };
			const job: Job = {
				id,
				request: structuredClone(request),
				status: "queued",
				createdAt: Date.now(),
				callbackToken: randomBytes(32).toString("base64url"),
			};
			if (dedupeKey !== undefined) job.dedupeKey = dedupeKey;
			records.put(job);
			return { created: true, job };
		});
	}

	claim(id: string | undefined, leaseMs: number): Job | undefined {
		return this.driver.transaction((records) => {
			const job = id ? records.get(id) : records.nextReady(Date.now());
			if (
				!job ||
				(job.status !== "queued" &&
					!(job.status === "running" && (job.lease?.until ?? 0) <= Date.now()))
			)
				return;
			job.status = "running";
			job.lease = { token: randomUUID(), until: Date.now() + leaseMs };
			records.put(job);
			return job;
		});
	}

	heartbeat(id: string, token: string, leaseMs: number): void {
		this.driver.transaction((records) => {
			const job = required(records, id);
			if (job.status !== "running" || job.lease?.token !== token)
				throw new Error("Stale worker lease");
			job.lease.until = Date.now() + leaseMs;
			records.put(job);
		});
	}

	bind(id: string, reference: ExternalReference): void {
		this.driver.transaction((records) => {
			const job = required(records, id);
			bindReference(job, reference);
			records.put(job);
		});
	}

	wait(id: string, token: string, reference?: ExternalReference): void {
		this.driver.transaction((records) => {
			const job = required(records, id);
			if (job.result !== undefined || job.deliveries) {
				if (reference) {
					bindReference(job, reference);
					records.put(job);
				}
				return;
			}
			if (job.status !== "running" || job.lease?.token !== token)
				throw new Error("Stale worker lease");
			if (reference) bindReference(job, reference);
			job.status = "waiting";
			delete job.lease;
			records.put(job);
		});
	}

	beginResult(
		id: string,
		result: JsonValue,
		leaseMs: number,
		workerToken?: string,
	): { job: Job; token?: string } {
		const encoded = encode(result);
		return this.driver.transaction((records) => {
			const job = required(records, id);
			if (job.result !== undefined && encode(job.result) !== encoded)
				throw new Error("Conflicting result for this job");
			if (
				job.deliveries ||
				(job.status === "formatting" && (job.lease?.until ?? 0) > Date.now())
			)
				return { job };
			if (
				workerToken &&
				job.result === undefined &&
				job.lease?.token !== workerToken
			)
				throw new Error("Stale worker lease");
			job.result = JSON.parse(encoded) as JsonValue;
			job.status = "formatting";
			job.lease = { token: randomUUID(), until: Date.now() + leaseMs };
			records.put(job);
			return { job, token: job.lease.token };
		});
	}

	prepareReplies(id: string, token: string, messages: ChatReply[]): void {
		this.driver.transaction((records) => {
			const job = required(records, id);
			if (job.status !== "formatting" || job.lease?.token !== token)
				throw new Error("Stale result lease");
			job.deliveries = messages.map((message, index) => ({
				...message,
				id: digest(`${id}:${index}`).slice(0, 32).toUpperCase(),
				jobId: id,
				channel: job.request.channel,
				chatId: job.request.chatId,
				status: "pending",
			}));
			job.status = messages.length ? "ready" : "completed";
			delete job.lease;
			records.put(job);
		});
	}

	fail(id: string, error: unknown, token?: string): void {
		this.driver.transaction((records) => {
			const job = required(records, id);
			if (token && job.lease?.token !== token) return;
			if (job.deliveries || job.status === "completed") return;
			job.status = "failed";
			job.error =
				error instanceof Error
					? error.message.slice(0, 500)
					: "Operation failed";
			delete job.lease;
			records.put(job);
		});
	}

	retry(id: string): void {
		this.driver.transaction((records) => {
			const job = required(records, id);
			if (job.status !== "failed" || job.result !== undefined || job.deliveries)
				throw new Error("Only a failed dispatch can be retried");
			job.status = "queued";
			delete job.error;
			records.put(job);
		});
	}

	nextDelivery(id: string, leaseMs: number) {
		return takeDelivery(this.driver, id, leaseMs);
	}

	acknowledge(
		id: string,
		deliveryId: string,
		receipt: { id: string },
		token?: string,
	): void {
		acknowledge(this.driver, {
			id,
			deliveryId,
			receipt,
			...(token ? { token } : {}),
		});
	}

	uncertain(id: string, deliveryId: string, token: string): void {
		markUncertain(this.driver, id, deliveryId, token);
	}

	close(): void {
		this.driver.close();
	}
}

export function createMemoryStore(): TaskStore {
	return new TaskStore();
}
