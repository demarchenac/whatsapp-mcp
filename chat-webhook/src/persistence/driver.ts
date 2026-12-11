import type { ChatRequest, Job } from "../types";

export interface Records {
	get(id: string): Job | undefined;
	findKey(key: string): Job | undefined;
	nextReady(now: number): Job | undefined;
	nextResult(now: number): Job | undefined;
	put(job: Job): void;
	hasDelivery(request: ChatRequest): boolean;
}

export interface AtomicDriver {
	transaction<Value>(work: (records: Records) => Value): Value;
	close(): void;
}
