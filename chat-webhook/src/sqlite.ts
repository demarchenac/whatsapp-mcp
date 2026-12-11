import {
	chmodSync,
	closeSync,
	constants,
	fchmodSync,
	lstatSync,
	mkdirSync,
	openSync,
} from "node:fs";
import { dirname, resolve } from "node:path";
import { DatabaseSync } from "node:sqlite";
import type { AtomicDriver, Records } from "./persistence/driver";
import { TaskStore } from "./persistence/tasks";
import type { Job } from "./types";

export function createSqliteStore(filename: string): TaskStore {
	const path = resolve(filename);
	const directory = dirname(path);
	mkdirSync(directory, { recursive: true, mode: 0o700 });
	const info = lstatSync(directory);
	if (!info.isDirectory() || info.isSymbolicLink())
		throw new Error("Store directory must be a real directory");
	chmodSync(directory, 0o700);
	const descriptor = openSync(
		path,
		constants.O_RDWR | constants.O_CREAT | constants.O_NOFOLLOW,
		0o600,
	);
	fchmodSync(descriptor, 0o600);
	closeSync(descriptor);
	const database = new DatabaseSync(path);
	database.exec(`PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON;
    CREATE TABLE IF NOT EXISTS jobs (
      id TEXT PRIMARY KEY, dedupe_key TEXT UNIQUE, status TEXT NOT NULL,
      lease_until INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, data TEXT NOT NULL
    );
    CREATE INDEX IF NOT EXISTS ready_jobs ON jobs(status,lease_until,created_at);
    CREATE TABLE IF NOT EXISTS receipts (
      channel TEXT NOT NULL, chat_id TEXT NOT NULL, message_id TEXT NOT NULL,
      job_id TEXT NOT NULL REFERENCES jobs(id), PRIMARY KEY(channel,chat_id,message_id)
    );`);
	function decode(row: unknown): Job | undefined {
		if (!row) return;
		return JSON.parse((row as { data: string }).data) as Job;
	}
	const records: Records = {
		get: (id) =>
			decode(database.prepare("SELECT data FROM jobs WHERE id=?").get(id)),
		findKey: (key) =>
			decode(
				database.prepare("SELECT data FROM jobs WHERE dedupe_key=?").get(key),
			),
		nextReady: (now) =>
			decode(
				database
					.prepare(
						"SELECT data FROM jobs WHERE status='queued' OR (status='running' AND lease_until<=?) ORDER BY created_at,id LIMIT 1",
					)
					.get(now),
			),
		nextResult: (now) =>
			decode(
				database
					.prepare(
						"SELECT data FROM jobs WHERE status='ready' OR (status IN ('formatting','delivering') AND lease_until<=?) ORDER BY created_at,id LIMIT 1",
					)
					.get(now),
			),
		hasDelivery: (request) =>
			Boolean(
				database
					.prepare(
						"SELECT 1 FROM receipts WHERE channel=? AND chat_id=? AND message_id=?",
					)
					.get(request.channel, request.chatId, request.id),
			),
		put(job) {
			database
				.prepare(`INSERT INTO jobs(id,dedupe_key,status,lease_until,created_at,data)
        VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET dedupe_key=excluded.dedupe_key,
        status=excluded.status,lease_until=excluded.lease_until,data=excluded.data`)
				.run(
					job.id,
					job.dedupeKey ?? null,
					job.status,
					job.lease?.until ??
						job.deliveries?.find((delivery) => delivery.status === "delivering")
							?.lease?.until ??
						0,
					job.createdAt,
					JSON.stringify(job),
				);
			const receipt = database.prepare(
				"INSERT OR IGNORE INTO receipts VALUES(?,?,?,?)",
			);
			for (const delivery of job.deliveries ?? []) {
				receipt.run(delivery.channel, delivery.chatId, delivery.id, job.id);
				if (delivery.receipt)
					receipt.run(
						delivery.channel,
						delivery.chatId,
						delivery.receipt.id,
						job.id,
					);
			}
		},
	};
	const driver: AtomicDriver = {
		transaction(work) {
			database.exec("BEGIN IMMEDIATE");
			try {
				const result = work(records);
				database.exec("COMMIT");
				return result;
			} catch (error) {
				database.exec("ROLLBACK");
				throw error;
			}
		},
		close: () => database.close(),
	};
	return new TaskStore(driver);
}
