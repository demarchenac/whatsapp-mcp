import json

import pytest
from conftest import ALPHA, BETA

from bridge import BridgeClient, BridgeError
from media import send_file, send_message


def enable_sending(bridge):
    bridge.policy["enable_send"] = True
    bridge.config["enable_send"] = True
    (bridge.directory / "config.json").write_text(json.dumps(bridge.config))


def test_direct_tool_calls_cannot_bypass_read_only(local_bridge):
    with pytest.raises(BridgeError, match="disabled"):
        send_message(ALPHA, "synthetic")
    assert not any(method == "POST" for method, *_ in local_bridge.requests)


def test_send_requires_allowed_recipient(local_bridge):
    enable_sending(local_bridge)
    with pytest.raises(BridgeError, match="not allowed"):
        send_message(BETA, "synthetic")


def test_readable_chat_can_be_denied_sending(local_bridge):
    enable_sending(local_bridge)
    local_bridge.policy["allowed_chats"] = [ALPHA, BETA]
    local_bridge.policy["send_allowed_chats"] = [ALPHA]
    assert BridgeClient().require_chat(BETA) == BETA
    with pytest.raises(BridgeError, match="Sending to this chat"):
        send_message(BETA, "must not send")
    assert not any(method == "POST" for method, *_ in local_bridge.requests)
    assert send_message(ALPHA, "allowed")["success"]


@pytest.mark.parametrize("sending", [None, True, [123], [BETA]])
def test_invalid_send_policy_fails_closed(local_bridge, sending):
    local_bridge.policy["send_allowed_chats"] = sending
    with pytest.raises(BridgeError, match="invalid access policy"):
        BridgeClient().status()


def test_text_can_quote_an_archived_message(local_bridge):
    enable_sending(local_bridge)
    assert send_message(ALPHA, "synthetic reply", reply_to_id="original")["success"]
    assert local_bridge.requests[-1][2]["reply_to_id"] == "original"
    with pytest.raises(ValueError, match="reply target"):
        send_message(ALPHA, "synthetic", reply_to_id="bad\nquote")


def test_approved_file_is_sent_with_token(local_bridge):
    enable_sending(local_bridge)
    filename = local_bridge.directory / "outbox" / "synthetic.txt"
    filename.write_text("fixture")
    assert send_file(ALPHA, str(filename))["success"]
    assert local_bridge.requests[-1][2]["media_path"] == str(filename)


def test_outbox_blocks_traversal_and_symlinks(local_bridge):
    filename = local_bridge.directory / "private.txt"
    filename.write_text("synthetic fixture")
    link = local_bridge.directory / "outbox" / "escape.txt"
    link.symlink_to(filename)
    client = BridgeClient()
    for candidate in [str(filename), "../private.txt", str(link)]:
        with pytest.raises(BridgeError):
            client.outgoing_file(candidate)


def test_client_ignores_proxy_environment(local_bridge, monkeypatch):
    monkeypatch.setenv("HTTP_PROXY", "http://127.0.0.1:1")
    monkeypatch.setenv("ALL_PROXY", "http://127.0.0.1:1")
    monkeypatch.setenv("NO_PROXY", "")
    assert BridgeClient().status()["success"]
