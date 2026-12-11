import { randomUUID } from "node:crypto";
import type { Delivery, Receipt } from "../types";
import type { AtomicDriver } from "./driver";

export function takeDelivery(
	driver: AtomicDriver,
	id: string,
	leaseMs: number,
): Delivery | undefined {
	return driver.transaction((records) => {
		const job = records.get(id);
		if (
			!job?.deliveries ||
			job.deliveries.some((delivery) => delivery.status === "uncertain")
		)
			return;
		const active = job.deliveries.find(
			(delivery) => delivery.status === "delivering",
		);
		if (active) {
			if ((active.lease?.until ?? 0) <= Date.now()) {
				active.status = "uncertain";
				job.status = "uncertain";
				records.put(job);
			}
			return;
		}
		const delivery = job.deliveries.find(
			(candidate) => candidate.status === "pending",
		);
		if (!delivery) return;
		delivery.status = "delivering";
		delivery.lease = { token: randomUUID(), until: Date.now() + leaseMs };
		job.status = "delivering";
		records.put(job);
		return delivery;
	});
}

export function acknowledge(
	driver: AtomicDriver,
	options: {
		id: string;
		deliveryId: string;
		receipt: Receipt;
		token?: string;
	},
): void {
	driver.transaction((records) => {
		const job = records.get(options.id);
		const delivery = job?.deliveries?.find(
			(item) => item.id === options.deliveryId,
		);
		if (!job || !delivery) throw new Error("Unknown delivery");
		if (delivery.status === "sent") return;
		if (options.token && delivery.lease?.token !== options.token)
			throw new Error("Stale delivery lease");
		if (!options.receipt.id)
			throw new Error("Delivery receipt needs an identity");
		delivery.status = "sent";
		delivery.receipt = structuredClone(options.receipt);
		delete delivery.lease;
		job.status = job.deliveries?.every((item) => item.status === "sent")
			? "completed"
			: "ready";
		records.put(job);
	});
}

export function markUncertain(
	driver: AtomicDriver,
	id: string,
	deliveryId: string,
	token: string,
): void {
	driver.transaction((records) => {
		const job = records.get(id);
		const delivery = job?.deliveries?.find((item) => item.id === deliveryId);
		if (
			!job ||
			!delivery ||
			delivery.status === "sent" ||
			delivery.lease?.token !== token
		)
			return;
		delivery.status = "uncertain";
		job.status = "uncertain";
		records.put(job);
	});
}
