"""Explicit, bounded history reads; never send a chat message or change access."""

from urllib.parse import urlencode

from bridge import BridgeClient
from database import open_database
from settings import normalize_chat


def list_chat_lists() -> list[dict]:
    """List administrator-approved WhatsApp Lists, with their current member counts."""
    return BridgeClient().request("GET", "/lists")["lists"]


def get_chat_list(name: str, limit: int = 50, page: int = 0) -> dict:
    """Get members of an approved WhatsApp List and whether history references are available."""
    if not name.strip() or len(name) > 256 or not 1 <= limit <= 100 or not 0 <= page <= 1000:
        raise ValueError("Invalid list name or pagination")
    query = urlencode({"name": name, "limit": limit, "page": page})
    return BridgeClient().request("GET", "/list?" + query)


def sync_chat_lists() -> dict:
    """Refresh list membership and message references within the administrator's existing policy."""
    return BridgeClient().request("POST", "/metadata/sync", {})


def fetch_chat_history(chat_jid: str) -> dict:
    """Fetch one page of up to 50 older messages, using a synchronized reference if the archive is empty.

    Returns imported, no_reference, phone_unavailable, or no_older_messages. It does not send a chat message.
    """
    bridge = BridgeClient()
    chat = bridge.require_chat(chat_jid)
    return bridge.request("POST", "/history", {"chat_jid": chat})


def bootstrap_history(chat_jid: str) -> dict | None:
    """Try one history page only when an authorized, specifically requested chat has no archived messages."""
    bridge = BridgeClient()
    status = bridge.status()
    chat = normalize_chat(chat_jid)
    if chat not in status["allowed_chats"] or status.get("history_recovery") is not True:
        return None
    with open_database() as database:
        if database.execute("SELECT 1 FROM messages WHERE chat_jid=? LIMIT 1", (chat,)).fetchone():
            return None
    return fetch_chat_history(chat)
