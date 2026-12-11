import { join } from "node:path";
import { expect, it, vi } from "vitest";
import { chunkReplies, createChatWebhook } from "../src/index";
import { createSqliteStore } from "../src/sqlite";
import type { Delivery } from "../src/types";
import { channel, directory, event, track } from "./helpers";

it("recovers a stored result after restart without calling its business handler again", async () => {
	const path = join(directory(), "state.db");
	const clock = vi.spyOn(Date, "now").mockReturnValue(1000);
	try {
		const original = createSqliteStore(path);
		const accepted = original.accept(event());
		const lease = original.claim(accepted.job.id, 100);
		original.beginResult(
			accepted.job.id,
			"persisted result",
			100,
			lease?.lease?.token,
		);
		original.close();
		clock.mockReturnValue(2000);
		const store = track(createSqliteStore(path));
		const adapter = channel();
		const handler = vi.fn(() => "must not rerun");
		const app = createChatWebhook({ store, adapter, handler });
		expect((await app.runNext()).status).toBe("completed");
		expect(handler).not.toHaveBeenCalled();
		expect(adapter.sent[0]?.text).toBe("persisted result");
	} finally {
		clock.mockRestore();
	}
});

it("reconciles a partial response and sends only the remaining parts", async () => {
	const sent: Delivery[] = [];
	const app = createChatWebhook({
		adapter: {
			send: async (delivery) => {
				sent.push(delivery);
				if (sent.length === 2) throw new Error("lost receipt");
				return { id: delivery.id };
			},
			reconcile: async (delivery) => ({ id: delivery.id }),
		},
		handler: () => "123456789",
	}).use(chunkReplies(3));
	await expect(app.handle(event())).rejects.toThrow("uncertain");
	const jobId = sent[0]?.jobId;
	if (!jobId) throw new Error("Expected a delivery");
	expect((await app.complete(jobId, "123456789")).status).toBe("uncertain");
	expect(sent.map((delivery) => delivery.text)).toEqual(["123", "456"]);
	expect((await app.reconcile(jobId)).status).toBe("completed");
	expect(sent.map((delivery) => delivery.text)).toEqual(["123", "456", "789"]);
	expect(new Set(sent.map((delivery) => delivery.id)).size).toBe(3);
});
