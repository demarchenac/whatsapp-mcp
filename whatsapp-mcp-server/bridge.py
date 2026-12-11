"""Authenticated loopback-only client. It never follows redirects or environment proxies."""

import logging
import os
from pathlib import Path

import httpx

from settings import Settings, load_settings, normalize_chat


class BridgeError(RuntimeError):
    """An operation was denied or the local bridge is unavailable."""


class BridgeClient:
    def __init__(self, settings: Settings | None = None):
        logging.getLogger("httpx").setLevel(logging.WARNING)
        logging.getLogger("httpcore").setLevel(logging.WARNING)
        self.settings = settings or load_settings()

    def request(self, method: str, endpoint: str, payload: dict | None = None) -> dict:
        try:
            token = self.settings.token
            with httpx.Client(timeout=35, trust_env=False, follow_redirects=False) as client:
                response = client.request(
                    method,
                    self.settings.api_url + endpoint,
                    headers={"Authorization": f"Bearer {token}"},
                    json=payload,
                )
        except (OSError, ValueError, httpx.HTTPError):
            raise BridgeError("Local bridge unavailable; check its configuration and running process") from None
        if response.status_code >= 300:
            raise BridgeError(f"Bridge rejected this operation (HTTP {response.status_code})")
        try:
            result = response.json()
        except ValueError:
            raise BridgeError("Invalid bridge response") from None
        if not isinstance(result, dict) or result.get("success") is not True:
            raise BridgeError("Bridge did not complete this operation")
        return result

    def status(self) -> dict:
        result = self.request("GET", "/status")
        chats = result.get("allowed_chats")
        if not isinstance(chats, list) or any(not isinstance(chat, str) for chat in chats):
            raise BridgeError("Bridge returned an invalid access policy")
        try:
            result["allowed_chats"] = [normalize_chat(chat) for chat in chats]
            sending = result.get("send_allowed_chats", chats)
            if not isinstance(sending, list) or any(not isinstance(chat, str) for chat in sending):
                raise ValueError("Invalid send policy")
            result["send_allowed_chats"] = [normalize_chat(chat) for chat in sending]
            if any(chat not in result["allowed_chats"] for chat in result["send_allowed_chats"]):
                raise ValueError("Sending must be a subset of reading")
        except ValueError:
            raise BridgeError("Bridge returned an invalid access policy") from None
        return result

    def require_chat(self, chat: str, *, should_send: bool = False) -> str:
        normalized = normalize_chat(chat)
        status = self.status()
        if normalized not in status["allowed_chats"]:
            raise BridgeError("Chat is not allowed")
        if should_send and (not self.settings.can_send or status.get("read_only") is not False):
            raise BridgeError("Sending is disabled")
        if should_send and normalized not in status["send_allowed_chats"]:
            raise BridgeError("Sending to this chat is not allowed")
        return normalized

    def outgoing_file(self, value: str) -> Path:
        directory = self.settings.store_dir / "outbox"
        if directory.is_symlink():
            raise BridgeError("Outbox must not be a symlink")
        outbox = directory.resolve(strict=True)
        candidate = Path(value)
        candidate = candidate if candidate.is_absolute() else outbox / candidate
        candidate = Path(os.path.abspath(candidate))
        if not candidate.is_relative_to(outbox):
            raise BridgeError("Media must be inside the private outbox")
        resolved = candidate.resolve(strict=True)
        if not resolved.is_relative_to(outbox) or not resolved.is_file():
            raise BridgeError("Media must be a regular file inside the private outbox")
        if resolved.stat().st_size > 32 * 1024 * 1024:
            raise BridgeError("Media exceeds 32 MiB")
        return resolved


def get_status() -> dict:
    """Return connection state, read-only mode, and the administrator's allowed chats."""
    return BridgeClient().status()
