import { lstatSync, symlinkSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it, vi } from "vitest";
import {
	createChatWebhook,
	createMemoryStore,
	dedupe,
	deferred,
	ignoreReplies,
	queue,
} from "../src/index";
import { createSqliteStore } from "../src/sqlite";
import { channel, directory, event, track } from "./helpers";

describe("durable, optional policies", () => {
	it("queues and deduplicates atomically across connections and restarts", async () => {
		const path = join(directory(), "jobs.db");
		const store = createSqliteStore(path);
		const adapter = channel();
		const first = createChatWebhook({ store, adapter, handler: () => "reply" });
		first.use(
			dedupe((request) => request.text),
			queue(),
		);
		const accepted = await first.handle(event());
		expect((await first.handle(event("two"))).status).toBe("duplicate");
		expect(adapter.sent).toHaveLength(0);
		store.close();
		const reopened = track(createSqliteStore(path));
		const worker = createChatWebhook({
			store: reopened,
			adapter,
			handler: () => "reply",
		});
		worker.use(
			dedupe((request) => request.text),
			queue(),
		);
		expect((await worker.runNext()).status).toBe("completed");
		expect((await worker.handle(event("three"))).status).toBe("duplicate");
		expect(adapter.sent).toHaveLength(1);
		if (!("jobId" in accepted)) throw new Error("Expected job");
		expect(worker.get(accepted.jobId)?.status).toBe("completed");
		expect(lstatSync(path).mode & 0o077).toBe(0);
	});

	it("does not share business dedupe keys across chats and leaves it optional", async () => {
		const app = createChatWebhook({
			adapter: channel(),
			handler: () => "reply",
		});
		app.use(
			dedupe((request) => request.text),
			queue(),
		);
		expect((await app.handle(event("one", "a"))).status).toBe("accepted");
		expect((await app.handle(event("two", "b"))).status).toBe("accepted");
		const plain = createChatWebhook({
			adapter: channel(),
			handler: () => "reply",
		});
		expect((await plain.handle(event("one"))).status).toBe("completed");
		expect((await plain.handle(event("two"))).status).toBe("completed");
	});

	it("lets only one worker dispatch a queued job", async () => {
		const path = join(directory(), "jobs.db");
		const firstStore = track(createSqliteStore(path));
		const secondStore = track(createSqliteStore(path));
		const handler = vi.fn(async () => "reply");
		const first = createChatWebhook({
			store: firstStore,
			adapter: channel(),
			handler,
		}).use(queue());
		const second = createChatWebhook({
			store: secondStore,
			adapter: channel(),
			handler,
		}).use(queue());
		await Promise.all([first.handle(event()), second.handle(event())]);
		await Promise.all([first.runNext(), second.runNext()]);
		expect(handler).toHaveBeenCalledOnce();
	});

	it("rejects stale leases and changing an external task binding", () => {
		const store = createMemoryStore();
		const accepted = store.accept(event());
		const clock = vi.spyOn(Date, "now").mockReturnValue(1000);
		try {
			const first = store.claim(accepted.job.id, 100);
			clock.mockReturnValue(1200);
			const second = store.claim(accepted.job.id, 100);
			expect(second?.id).toBe(first?.id);
			expect(second?.lease?.token).not.toBe(first?.lease?.token);
			expect(() =>
				store.beginResult(accepted.job.id, "stale", 100, first?.lease?.token),
			).toThrow("Stale worker");
			store.bind(accepted.job.id, { id: "external-task" });
			expect(() => store.bind(accepted.job.id, { id: "other-task" })).toThrow(
				"rebound",
			);
		} finally {
			clock.mockRestore();
		}
	});

	it("runs result formatting once for duplicate callbacks without mutating the caller", async () => {
		const adapter = channel();
		const formatter = vi.fn((result: { text: string }) => ({
			text: result.text,
		}));
		const app = createChatWebhook<{ text: string }>({
			adapter,
			handler: () => deferred(),
			format: formatter,
		});
		app.useResult(async (_request, context, next) => {
			context.result.text += "!";
			await next();
		});
		const accepted = await app.handle(event());
		if (!("jobId" in accepted)) throw new Error("Expected job");
		const result = { text: "done" };
		await Promise.all([
			app.complete(accepted.jobId, result),
			app.complete(accepted.jobId, result),
		]);
		expect(result.text).toBe("done");
		expect(formatter).toHaveBeenCalledOnce();
		expect(adapter.sent).toHaveLength(1);
		await expect(
			app.complete(accepted.jobId, { text: "different" }),
		).rejects.toThrow("Conflicting result");
	});

	it("retains an uncertain send without repeating it and ignores its inbound echo", async () => {
		const adapter = channel();
		let wasAcknowledged = false;
		const send = vi.fn(async (delivery: Parameters<typeof adapter.send>[0]) => {
			adapter.sent.push(delivery);
			throw new Error("synthetic lost acknowledgment");
		});
		const app = createChatWebhook({
			adapter: {
				send,
				reconcile: async (delivery) =>
					wasAcknowledged ? { id: delivery.id } : undefined,
			},
			handler: () => "reply",
		}).use(ignoreReplies());
		await expect(app.handle(event())).rejects.toThrow("uncertain");
		const delivery = adapter.sent[0];
		if (!delivery) throw new Error("Expected attempted delivery");
		await app.complete(delivery.jobId, "reply");
		expect(send).toHaveBeenCalledOnce();
		wasAcknowledged = true;
		expect((await app.reconcile(delivery.jobId)).status).toBe("completed");
		expect(
			(await app.handle({ ...event(delivery.id), text: "reply" })).status,
		).toBe("ignored");
		expect(send).toHaveBeenCalledOnce();
	});

	it("rejects symlink database paths", () => {
		const path = join(directory(), "real.db");
		track(createSqliteStore(path));
		const link = join(directory(), "link.db");
		symlinkSync(path, link);
		expect(() => createSqliteStore(link)).toThrow();
	});
});
