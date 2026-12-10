"""One durable URL identity, thread association, and delivery record per research."""

import hashlib
import json
import os
import sqlite3
import time
from contextlib import contextmanager
from pathlib import Path

from rh.inbox.links import thread_url
from rh.inbox.urls import canonical_url, url_key

SCHEMA = """
CREATE TABLE IF NOT EXISTS items (
 key TEXT PRIMARY KEY, canonical_url TEXT UNIQUE NOT NULL, source_url TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'pending', thread_id TEXT, thread_link TEXT, topic_slug TEXT,
 created_at REAL NOT NULL, lease_until REAL, summary TEXT, error TEXT
);
CREATE TABLE IF NOT EXISTS occurrences (
 message_id TEXT NOT NULL, url_key TEXT NOT NULL REFERENCES items(key),
 PRIMARY KEY(message_id,url_key)
);
CREATE TABLE IF NOT EXISTS outbox (
 key TEXT PRIMARY KEY REFERENCES items(key), body TEXT NOT NULL, body_hash TEXT NOT NULL,
 message_id TEXT UNIQUE NOT NULL, state TEXT NOT NULL DEFAULT 'pending', error TEXT
);
CREATE TABLE IF NOT EXISTS metadata (key TEXT PRIMARY KEY,value TEXT NOT NULL);
"""


@contextmanager
def open_store(directory: Path):
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    if directory.is_symlink():
        raise ValueError("Inbox state must not be a symlink")
    directory.chmod(0o700)
    path = directory / "inbox.db"
    descriptor = os.open(path, os.O_RDWR | os.O_CREAT | os.O_NOFOLLOW, 0o600)
    os.fchmod(descriptor, 0o600)
    os.close(descriptor)
    database = sqlite3.connect(path, timeout=10)
    database.row_factory = sqlite3.Row
    database.execute("PRAGMA foreign_keys=ON")
    database.execute("PRAGMA journal_mode=WAL")
    database.executescript(SCHEMA)
    if metadata(database, "canonical_version") != "2":
        migrate_identities(database)
        set_metadata(database, "canonical_version", "2")
        database.commit()
    try:
        yield database
        database.commit()
    finally:
        database.close()


def add_url(database, url: str, message_id: str) -> bool:
    canonical = canonical_url(url)
    existing = database.execute(
        "SELECT key FROM items WHERE canonical_url=?", (canonical,)
    ).fetchone()
    key = existing[0] if existing else url_key(url)
    result = database.execute(
        "INSERT OR IGNORE INTO items(key,canonical_url,source_url,created_at) VALUES(?,?,?,?)",
        (key, canonical, url, time.time()),
    )
    database.execute("INSERT OR IGNORE INTO occurrences VALUES(?,?)", (message_id, key))
    activated = database.execute(
        "UPDATE items SET state='pending' WHERE key=? AND state='known'", (key,)
    )
    return result.rowcount == 1 or activated.rowcount == 1


def migrate_identities(database):
    """Keep assigned keys and threads stable when normalization becomes stricter."""
    groups = {}
    for item in database.execute("SELECT * FROM items ORDER BY created_at,key").fetchall():
        groups.setdefault(canonical_url(item["source_url"]), []).append(item)
    for canonical, items in groups.items():
        ranked = sorted(
            items,
            key=lambda item: (
                item["state"] not in {"running", "dispatching", "created", "complete"},
                item["thread_id"] is None,
                item["created_at"],
            ),
        )
        winner = ranked[0]
        for duplicate in ranked[1:]:
            database.execute(
                "UPDATE items SET canonical_url=?,state='duplicate' WHERE key=?",
                ("legacy:" + duplicate["key"], duplicate["key"]),
            )
        database.execute("UPDATE items SET canonical_url=? WHERE key=?", (canonical, winner["key"]))


def seed_existing(database, entries: list[dict]) -> int:
    count = 0
    for entry in entries:
        try:
            key = url_key(entry["url"])
        except ValueError:
            continue
        result = database.execute(
            "INSERT OR IGNORE INTO items"
            "(key,canonical_url,source_url,state,thread_id,thread_link,created_at) "
            "VALUES(?,?,?,'known',?,?,?)",
            (
                key,
                canonical_url(entry["url"]),
                entry["url"],
                entry["thread_id"],
                entry["thread_link"],
                time.time(),
            ),
        )
        count += result.rowcount
        database.execute(
            "UPDATE items SET thread_id=?,thread_link=? WHERE canonical_url=? "
            "AND thread_id IS NULL AND state IN ('pending','known')",
            (entry["thread_id"], entry["thread_link"], canonical_url(entry["url"])),
        )
    return count


def metadata(database, key: str, default: str = "") -> str:
    row = database.execute("SELECT value FROM metadata WHERE key=?", (key,)).fetchone()
    return row[0] if row else default


def set_metadata(database, key: str, value: str):
    database.execute(
        "INSERT INTO metadata VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value",
        (key, value),
    )


def claim(database) -> dict | None:
    database.execute("BEGIN IMMEDIATE")
    now = time.time()
    active = database.execute(
        "SELECT 1 FROM items WHERE state='running' "
        "OR (state IN ('dispatching','created') AND lease_until>?) LIMIT 1",
        (now,),
    ).fetchone()
    if active:
        return None
    row = database.execute(
        "SELECT * FROM items WHERE state='pending' "
        "OR (state IN ('dispatching','created') AND lease_until<=?) "
        "ORDER BY created_at,key LIMIT 1",
        (now,),
    ).fetchone()
    if row is None:
        return None
    database.execute(
        "UPDATE items SET state='dispatching',lease_until=? WHERE key=?", (now + 600, row["key"])
    )
    item = dict(row)
    item["client_request_id"] = "rh-url-" + item["key"]
    return item


def attach(database, key: str, thread_id: str, thread_link: str):
    row = database.execute("SELECT thread_id FROM items WHERE key=?", (key,)).fetchone()
    if row is None or (row[0] is not None and row[0] != thread_id):
        raise ValueError("URL already belongs to another thread or is unknown")
    thread_url(thread_link)
    database.execute(
        "UPDATE items SET thread_id=?,thread_link=?,state='created',lease_until=? "
        "WHERE key=? AND state NOT IN ('complete','existing')",
        (thread_id, thread_link, time.time() + 600, key),
    )


def complete(database, key: str, result: dict, hub_root: Path):
    item = database.execute("SELECT * FROM items WHERE key=?", (key,)).fetchone()
    if item is None or not item["thread_link"]:
        raise ValueError("Research must be associated with its thread before completing")
    if item["state"] == "complete":
        return
    title, bullets, topic = result["title"], result["bullets"], result["topic_slug"]
    if (
        not isinstance(title, str)
        or "\n" in title
        or not 1 <= len(title) <= 120
        or not isinstance(bullets, list)
        or not 1 <= len(bullets) <= 3
    ):
        raise ValueError("Summary needs a short title and one to three bullets")
    if any(
        not isinstance(bullet, str) or not 1 <= len(bullet) <= 220 or "\n" in bullet
        for bullet in bullets
    ):
        raise ValueError("Each summary bullet must be one short line")
    root = (hub_root / "topics").resolve()
    findings = (root / topic / "findings.md").resolve()
    if not findings.is_relative_to(root) or not findings.is_file() or findings.stat().st_size < 80:
        raise ValueError("Completed research needs findings inside this hub")
    body = (
        "🔎 "
        + title
        + "\n"
        + "\n".join("• " + bullet for bullet in bullets)
        + "\n"
        + thread_url(item["thread_link"])
    )
    message_id = hashlib.sha256(("rh-summary:" + key).encode()).hexdigest()[:32].upper()
    database.execute(
        "UPDATE items SET state='complete',topic_slug=?,summary=?,lease_until=NULL WHERE key=?",
        (topic, json.dumps(result, ensure_ascii=False), key),
    )
    database.execute(
        "INSERT OR IGNORE INTO outbox(key,body,body_hash,message_id) VALUES(?,?,?,?)",
        (key, body, hashlib.sha256(body.encode()).hexdigest(), message_id),
    )
