"""Chat and contact metadata from policy-filtered read-only views."""

from bridge import BridgeError
from database import MESSAGE_FIELDS, message_dict, open_database
from history import bootstrap_history
from settings import normalize_chat


def list_chats(query: str = "", limit: int = 20, page: int = 0) -> list[dict]:
    """List allowed chats, optionally matching a name or identifier literally."""
    if not 1 <= limit <= 100 or not 0 <= page <= 1000 or len(query) > 500:
        raise ValueError("Invalid query or pagination")
    with open_database() as connection:
        rows = connection.execute(
            "SELECT jid,name,last_message_time FROM chats "
            "WHERE instr(lower(COALESCE(name,'')),lower(?)) > 0 OR instr(jid,?) > 0 "
            "ORDER BY julianday(last_message_time) DESC,jid LIMIT ? OFFSET ?",
            (query, query, limit, page * limit),
        ).fetchall()
    return [dict(row) for row in rows]


def search_contacts(query: str) -> list[dict]:
    """Find contacts within allowed direct chats. Does not expose the phone's address book."""
    return [chat for chat in list_chats(query, limit=100) if chat["jid"].endswith(("@s.whatsapp.net", "@lid"))]


def get_chat(chat_jid: str) -> dict:
    """Get an allowed chat and its most recent locally stored message."""
    chat = normalize_chat(chat_jid)
    recovery = bootstrap_history(chat)
    with open_database() as connection:
        metadata = connection.execute("SELECT * FROM chats WHERE jid = ?", (chat,)).fetchone()
        if metadata is None:
            if recovery is not None:
                return {"jid": chat, "name": None, "last_message": None, "history": recovery}
            raise BridgeError("Chat unavailable within the allowed chats")
        recent = connection.execute(
            f"SELECT {MESSAGE_FIELDS} FROM messages m WHERE m.chat_jid = ? "
            "ORDER BY julianday(m.timestamp) DESC,m.rowid DESC LIMIT 1",
            (chat,),
        ).fetchone()
    result = {**dict(metadata), "last_message": message_dict(recent) if recent else None}
    if recovery is not None:
        result["history"] = recovery
    return result


def get_direct_chat_by_contact(sender_phone_number: str) -> dict:
    """Find an allowed direct chat by phone number or full WhatsApp identifier."""
    return get_chat(normalize_chat(sender_phone_number))


def get_contact_chats(jid: str, limit: int = 20, page: int = 0) -> list[dict]:
    """Find allowed chats containing locally stored messages from this contact."""
    if not 1 <= limit <= 100 or not 0 <= page <= 1000:
        raise ValueError("Invalid pagination")
    contact = normalize_chat(jid)
    with open_database() as connection:
        rows = connection.execute(
            "SELECT c.jid,c.name,c.last_message_time FROM chats c WHERE c.jid = ? OR EXISTS "
            "(SELECT 1 FROM messages m WHERE m.chat_jid=c.jid AND m.sender IN (?,?)) "
            "ORDER BY julianday(c.last_message_time) DESC,c.jid LIMIT ? OFFSET ?",
            (contact, contact, contact.split("@")[0], limit, page * limit),
        ).fetchall()
    return [dict(row) for row in rows]


def get_last_interaction(jid: str) -> dict | None:
    """Get the latest interaction with a contact within allowed chats only."""
    contact = normalize_chat(jid)
    with open_database() as connection:
        row = connection.execute(
            f"SELECT {MESSAGE_FIELDS} FROM messages m WHERE m.chat_jid = ? OR m.sender IN (?,?) "
            "ORDER BY julianday(m.timestamp) DESC,m.rowid DESC LIMIT 1",
            (contact, contact, contact.split("@")[0]),
        ).fetchone()
    return message_dict(row) if row else None
