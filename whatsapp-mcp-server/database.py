"""Read-only connections exposing only chats permitted by the authenticated bridge."""

import sqlite3
from contextlib import contextmanager

from bridge import BridgeClient


@contextmanager
def open_database():
    bridge = BridgeClient()
    allowed = bridge.status()["allowed_chats"]
    database = bridge.settings.store_dir / "messages.db"
    if database.is_symlink():
        raise ValueError("Message database must not be a symlink")
    connection = sqlite3.connect(database.absolute().as_uri() + "?mode=ro", timeout=5, uri=True)
    connection.row_factory = sqlite3.Row
    # Chat identifiers were validated by normalize_chat and contain no SQL quotes.
    identifiers = ",".join("'" + chat + "'" for chat in allowed) or "NULL"
    try:
        connection.execute(
            "CREATE TEMP VIEW messages AS SELECT rowid AS rowid, * FROM main.messages "
            f"WHERE chat_jid IN ({identifiers})"
        )
        connection.execute(f"CREATE TEMP VIEW chats AS SELECT * FROM main.chats WHERE jid IN ({identifiers})")
        connection.execute("PRAGMA query_only=ON")
        yield connection
    finally:
        connection.close()


def message_dict(row: sqlite3.Row) -> dict:
    result = dict(row)
    if "is_from_me" in result:
        result["is_from_me"] = bool(result["is_from_me"])
    return result


MESSAGE_FIELDS = "m.id, m.chat_jid, m.sender, m.content, m.timestamp, m.is_from_me, m.media_type, m.filename"
