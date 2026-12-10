import type { Job } from "../types";
import type { AtomicDriver, Records } from "./driver";

export function memoryDriver(): AtomicDriver {
	let jobs = new Map<string, Job>();
	return {
		transaction(work) {
			const snapshot = structuredClone(jobs);
			const records: Records = {
				get: (id) => structuredClone(jobs.get(id)),
				findKey: (key) =>
					structuredClone(
						[...jobs.values()].find((job) => job.dedupeKey === key),
					),
				nextReady: (now) =>
					structuredClone(
						[...jobs.values()].find(
							(job) =>
								job.status === "queued" ||
								(job.status === "running" && (job.lease?.until ?? 0) <= now),
						),
					),
				nextResult: (now) =>
					structuredClone(
						[...jobs.values()].find(
							(job) =>
								job.result !== undefined &&
								(job.status === "ready" ||
									(job.status === "formatting" &&
										(job.lease?.until ?? 0) <= now) ||
									(job.status === "delivering" &&
										(job.deliveries?.find(
											(delivery) => delivery.status === "delivering",
										)?.lease?.until ?? 0) <= now)),
						),
					),
				put: (job) => {
					jobs.set(job.id, structuredClone(job));
				},
				hasDelivery: (request) =>
					[...jobs.values()].some(
						(job) =>
							job.request.channel === request.channel &&
							job.request.chatId === request.chatId &&
							job.deliveries?.some(
								(delivery) =>
									delivery.id === request.id ||
									delivery.receipt?.id === request.id,
							),
					),
			};
			try {
				return work(records);
			} catch (error) {
				jobs = snapshot;
				throw error;
			}
		},
		close() {},
	};
}
