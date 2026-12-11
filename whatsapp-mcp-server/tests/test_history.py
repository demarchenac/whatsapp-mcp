import logging
import sqlite3

from conftest import ALPHA, BETA

import chats
from bridge import BridgeClient
from messages import MessageFilters, list_messages


def empty_alpha(local_bridge):
    local_bridge.policy["history_recovery"] = True
    with sqlite3.connect(local_bridge.database) as database:
        database.execute("DELETE FROM messages WHERE chat_jid=?", (ALPHA,))


def test_specific_empty_chat_bootstraps_once_and_global_search_does_not(local_bridge, monkeypatch):
    empty_alpha(local_bridge)
    original = BridgeClient.request
    requested = []

    def handle_request(self, method, endpoint, payload=None):
        if endpoint != "/history":
            return original(self, method, endpoint, payload)
        requested.append(payload["chat_jid"])
        with sqlite3.connect(local_bridge.database) as database:
            database.execute(
                "INSERT INTO messages(id,chat_jid,sender,content,timestamp,is_from_me) VALUES(?,?,?,?,?,?)",
                ("recovered", ALPHA, ALPHA, "Recovered source", "2026-12-11T00:00:00Z", 0),
            )
        return {"success": True, "status": "imported", "source": "sync_metadata", "imported_messages": 1}

    monkeypatch.setattr(BridgeClient, "request", handle_request)
    assert list_messages() == []
    assert list_messages(MessageFilters(chat_jid=BETA)) == []
    assert requested == []
    assert list_messages(MessageFilters(chat_jid=ALPHA))[0]["id"] == "recovered"
    assert list_messages(MessageFilters(chat_jid=ALPHA, query="unmatched")) == []
    assert requested == [ALPHA]


def test_empty_chat_explains_missing_reference_instead_of_requesting_a_send(local_bridge, monkeypatch):
    empty_alpha(local_bridge)
    with sqlite3.connect(local_bridge.database) as database:
        database.execute("DELETE FROM chats WHERE jid=?", (ALPHA,))
    original = BridgeClient.request

    def handle_request(self, method, endpoint, payload=None):
        if endpoint == "/history":
            return {"success": True, "status": "no_reference", "source": "sync_metadata", "imported_messages": 0}
        return original(self, method, endpoint, payload)

    monkeypatch.setattr(BridgeClient, "request", handle_request)
    result = chats.get_chat(ALPHA)
    assert result["last_message"] is None
    assert result["history"]["status"] == "no_reference"


def test_older_bridge_keeps_empty_chat_reads_compatible(local_bridge):
    with sqlite3.connect(local_bridge.database) as database:
        database.execute("DELETE FROM messages WHERE chat_jid=?", (ALPHA,))
    assert list_messages(MessageFilters(chat_jid=ALPHA)) == []
    assert not any(method == "POST" for method, *_ in local_bridge.requests)


def test_list_names_do_not_appear_in_http_client_logs(local_bridge, caplog):
    caplog.set_level(logging.INFO)
    BridgeClient().request("GET", "/list?name=private-label")
    assert "private-label" not in caplog.text
