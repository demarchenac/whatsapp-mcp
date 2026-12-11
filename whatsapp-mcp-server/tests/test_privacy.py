import asyncio
import json
import sqlite3

import pytest
from conftest import ALPHA, BETA

import chats
from bridge import BridgeError
from database import open_database
from main import create_server
from messages import MessageFilters, get_message_context, list_messages


def test_every_read_is_scoped_including_historical_data(local_bridge):
    assert [message["content"] for message in list_messages()] == ["synthetic-alpha"]
    assert [chat["jid"] for chat in chats.list_chats()] == [ALPHA]
    assert chats.search_contacts("Beta") == []
    assert chats.get_contact_chats(BETA) == []
    assert chats.get_last_interaction(BETA) is None
    assert list_messages(MessageFilters(chat_jid=BETA)) == []
    with pytest.raises(BridgeError):
        chats.get_chat(BETA)
    with pytest.raises(BridgeError):
        get_message_context("shared-id", BETA)
    result = get_message_context("shared-id", ALPHA)
    assert result["message"]["chat_jid"] == ALPHA
    assert "private-beta" not in json.dumps(result)


def test_empty_policy_denies_all_history(local_bridge):
    local_bridge.policy["allowed_chats"] = []
    assert list_messages() == []
    assert chats.list_chats() == []


def test_invalid_policy_cannot_inject_sql(local_bridge):
    local_bridge.policy["allowed_chats"] = ["x' OR 1=1 --"]
    with pytest.raises(BridgeError):
        list_messages()


def test_query_is_literal_and_database_is_read_only(local_bridge):
    assert list_messages(MessageFilters(query="' OR 1=1 --")) == []
    with open_database() as connection:
        with pytest.raises(sqlite3.OperationalError):
            connection.execute("DELETE FROM main.messages")


def test_agent_cannot_enable_sending_or_expand_access(local_bridge):
    tools = asyncio.run(create_server().list_tools())
    names = {tool.name for tool in tools}
    assert {"list_messages", "get_status", "download_media"} <= names
    assert not {"send_message", "send_file", "send_audio_message", "monitor_chat", "unmonitor_chat"} & names


def test_database_symlink_is_rejected(local_bridge):
    original = local_bridge.directory / "archive.db"
    local_bridge.database.rename(original)
    local_bridge.database.symlink_to(original)
    with pytest.raises(ValueError, match="symlink"):
        list_messages()
