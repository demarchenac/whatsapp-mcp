import sqlite3
import threading

import pytest
from conftest import ALPHA
from pydantic import ValidationError

from messages import MessageFilters, get_message_context, list_messages, wait_for_message


def test_limits_are_bounded(local_bridge):
    for options in [{"limit": 0}, {"limit": 101}, {"page": -1}, {"query": "a" * 501}]:
        with pytest.raises(ValidationError):
            MessageFilters(**options)
    with pytest.raises(ValueError):
        get_message_context("shared-id", ALPHA, before=100)
    with pytest.raises(ValueError):
        wait_for_message(timeout_seconds=60)


def test_iso_date_filters(local_bridge):
    assert list_messages(MessageFilters(after="2026-12-09T13:00:00Z")) == []
    assert len(list_messages(MessageFilters(before="2026-12-09T13:00:00Z"))) == 1


def test_wait_ignores_existing_messages(local_bridge):
    assert wait_for_message(timeout_seconds=0.05) == {"success": False, "timed_out": True}


def test_wait_returns_new_message(local_bridge):
    def handle_insert():
        with sqlite3.connect(local_bridge.database) as connection:
            connection.execute(
                "INSERT INTO messages(id,chat_jid,sender,content,timestamp,is_from_me,media_type,filename) VALUES(?,?,?,?,?,?,?,?)",
                ("new-id", ALPHA, "15550000001", "new-synthetic", "2026-12-09 13:00:00+00:00", 0, "", ""),
            )

    timer = threading.Timer(0.1, handle_insert)
    timer.start()
    try:
        result = wait_for_message(MessageFilters(query="new-synthetic"), timeout_seconds=3)
        assert result["success"]
        assert result["message"]["id"] == "new-id"
    finally:
        timer.join(timeout=5)
