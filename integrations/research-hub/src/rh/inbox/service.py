"""Supervised local collector, event notification, and constrained summary delivery."""

import fcntl
import hashlib
import json
import logging
import os
import signal
import sqlite3
import time
from datetime import datetime
from datetime import time as day_time
from zoneinfo import ZoneInfo

from rh.inbox.config import InboxConfig, request_json
from rh.inbox.storage import add_url, metadata, open_store, set_metadata
from rh.inbox.urls import extract_urls

LOGGER = logging.getLogger(__name__)


def collect(config: InboxConfig) -> dict:
    config.status()
    database_path = config.bridge_store / "messages.db"
    if database_path.is_symlink():
        raise ValueError("Bridge archive must not be a symlink")
    start = datetime.combine(
        datetime.fromisoformat(config.start_date).date(), day_time.min, ZoneInfo(config.timezone)
    )
    with open_store(config.state_dir) as inbox:
        cursor = int(metadata(inbox, "last_rowid", "0"))
        with sqlite3.connect(database_path.as_uri() + "?mode=ro", uri=True) as archive:
            archive.row_factory = sqlite3.Row
            rows = archive.execute(
                "SELECT rowid,id,content,timestamp FROM messages "
                "WHERE chat_jid=? AND is_from_me=1 AND rowid>? ORDER BY rowid LIMIT 500",
                (config.group_jid, cursor),
            ).fetchall()
        added = 0
        for message in rows:
            cursor = message["rowid"]
            timestamp = datetime.fromisoformat(message["timestamp"].replace(" ", "T", 1))
            if timestamp.tzinfo is None:
                timestamp = timestamp.replace(tzinfo=ZoneInfo("UTC"))
            if timestamp < start:
                continue
            content = message["content"] or ""
            digest = hashlib.sha256(content.encode()).hexdigest()
            generated = inbox.execute(
                "SELECT 1 FROM outbox WHERE message_id=? OR body_hash=?", (message["id"], digest)
            ).fetchone()
            if generated:
                continue
            for url in extract_urls(content):
                added += add_url(inbox, url, message["id"])
        set_metadata(inbox, "last_rowid", str(cursor))
    return {"scanned": len(rows), "new_urls": added}


def notify(config: InboxConfig) -> bool:
    if not config.webhook_url:
        return False
    with open_store(config.state_dir) as inbox:
        inbox.execute("BEGIN IMMEDIATE")
        pending = inbox.execute(
            "SELECT 1 FROM items WHERE state='pending' "
            "OR (state IN ('dispatching','created') AND lease_until<=?) LIMIT 1",
            (time.time(),),
        ).fetchone()
        running = inbox.execute(
            "SELECT 1 FROM items WHERE state='running' "
            "OR (state IN ('dispatching','created') AND lease_until>?) LIMIT 1",
            (time.time(),),
        ).fetchone()
        if not pending or running or time.time() - float(metadata(inbox, "last_notify", "0")) < 120:
            return False
        set_metadata(inbox, "last_notify", str(time.time()))
    request_json(config.webhook_url, {"event": "research_links_pending"})
    return True


def deliver(config: InboxConfig) -> int:
    status = config.status()
    if status.get("read_only") is not False or not status.get("connected"):
        return 0
    # The live automation narrows bridge reads and sends to this group alone.
    if status.get("allowed_chats") != [config.group_jid]:
        raise RuntimeError("Summary delivery requires a bridge scoped to the inbox group alone")
    with open_store(config.state_dir) as inbox:
        inbox.execute("BEGIN IMMEDIATE")
        queued = inbox.execute(
            "SELECT * FROM outbox WHERE state='pending' ORDER BY rowid LIMIT 1"
        ).fetchone()
        if queued is None:
            return 0
        inbox.execute("UPDATE outbox SET state='sending' WHERE key=?", (queued["key"],))
    try:
        response = config.bridge(
            "send",
            {
                "recipient": config.group_jid,
                "message": queued["body"],
                "message_id": queued["message_id"],
            },
        )
        if response.get("message_id") != queued["message_id"]:
            raise RuntimeError("Bridge did not acknowledge the expected message identity")
    except (RuntimeError, ValueError):
        with open_store(config.state_dir) as inbox:
            inbox.execute(
                "UPDATE outbox SET state='uncertain',"
                "error='Inspect the remote ID before retrying' WHERE key=?",
                (queued["key"],),
            )
        raise RuntimeError("Summary delivery uncertain; automatic retry withheld") from None
    with open_store(config.state_dir) as inbox:
        inbox.execute("UPDATE outbox SET state='sent' WHERE key=?", (queued["key"],))
    return 1


def reconcile(config: InboxConfig):
    config.status()
    with open_store(config.state_dir) as inbox:
        uncertain = inbox.execute(
            "SELECT key,message_id FROM outbox WHERE state IN ('sending','uncertain')"
        ).fetchall()
        with sqlite3.connect(
            (config.bridge_store / "messages.db").as_uri() + "?mode=ro", uri=True
        ) as archive:
            for row in uncertain:
                found = archive.execute(
                    "SELECT 1 FROM messages WHERE id=? AND chat_jid=? AND is_from_me=1",
                    (row["message_id"], config.group_jid),
                ).fetchone()
                state = "sent" if found else "uncertain"
                inbox.execute("UPDATE outbox SET state=? WHERE key=?", (state, row["key"]))


def run(config: InboxConfig):
    with open_store(config.state_dir):
        pass
    descriptor = os.open(
        config.state_dir / "service.lock", os.O_WRONLY | os.O_CREAT | os.O_NOFOLLOW, 0o600
    )
    with os.fdopen(descriptor, "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        should_stop = False

        def handle_stop(_signal, _frame):
            nonlocal should_stop
            should_stop = True

        signal.signal(signal.SIGTERM, handle_stop)
        signal.signal(signal.SIGINT, handle_stop)
        while not should_stop:
            try:
                result = collect(config)
                reconcile(config)
                sent = deliver(config)
                notified = notify(config)
                if result["new_urls"] or sent or notified:
                    LOGGER.info(
                        "Inbox: %s", json.dumps({**result, "sent": sent, "notified": notified})
                    )
            except (OSError, ValueError, RuntimeError, sqlite3.Error):
                LOGGER.warning("Inbox operation unavailable; queued work retained")
            for _ in range(config.poll_seconds):
                if should_stop:
                    break
                time.sleep(1)
