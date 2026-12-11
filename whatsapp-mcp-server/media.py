"""Explicit sending and scoped media downloads through the authenticated bridge."""

import unicodedata

from bridge import BridgeClient, BridgeError


def send_message(recipient: str, message: str, reply_to_id: str | None = None) -> dict:
    """Send text to an explicitly allowed chat. Available only when the administrator enables sending."""
    if not message or len(message) > 16000:
        raise ValueError("Message must contain between 1 and 16000 characters")
    if reply_to_id is not None and (
        not 1 <= len(reply_to_id) <= 256
        or any(character.isspace() or unicodedata.category(character) == "Cc" for character in reply_to_id)
    ):
        raise ValueError("Invalid reply target")
    bridge = BridgeClient()
    chat = bridge.require_chat(recipient, should_send=True)
    payload = {"recipient": chat, "message": message}
    if reply_to_id is not None:
        payload["reply_to_id"] = reply_to_id
    return bridge.request("POST", "/send", payload)


def send_file(recipient: str, media_path: str) -> dict:
    """Send a file no larger than 32 MiB from the private outbox to an allowed chat."""
    bridge = BridgeClient()
    chat = bridge.require_chat(recipient, should_send=True)
    filename = bridge.outgoing_file(media_path)
    return bridge.request("POST", "/send", {"recipient": chat, "media_path": str(filename)})


def send_audio_message(recipient: str, media_path: str) -> dict:
    """Send an existing Ogg Opus voice note from the outbox; automatic conversion is disabled."""
    if not media_path.lower().endswith(".ogg"):
        raise ValueError("Voice notes must already be Ogg Opus files with an .ogg extension")
    return send_file(recipient, media_path)


def download_media(message_id: str, chat_jid: str) -> dict:
    """Download media from an allowed message to the private media directory."""
    if not message_id or len(message_id) > 200:
        raise ValueError("Invalid message identifier")
    bridge = BridgeClient()
    chat = bridge.require_chat(chat_jid)
    result = bridge.request("POST", "/download", {"message_id": message_id, "chat_jid": chat})
    from pathlib import Path

    destination = Path(result.get("path", "")).resolve(strict=True)
    media_root = (bridge.settings.store_dir / "media").resolve(strict=True)
    if not destination.is_relative_to(media_root) or not destination.is_file():
        raise BridgeError("Bridge returned an invalid media path")
    return {"success": True, "file_path": str(destination), "filename": result.get("filename")}
