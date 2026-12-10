"""Private configuration and HTTP operations without proxy or redirect inheritance."""

import json
import os
import re
import stat
import urllib.error
import urllib.request
from dataclasses import dataclass
from pathlib import Path


def read_private(path: Path) -> str:
    descriptor = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
    with os.fdopen(descriptor) as source:
        metadata = os.fstat(source.fileno())
        if not stat.S_ISREG(metadata.st_mode) or metadata.st_mode & 0o077:
            raise ValueError("Inbox configuration and tokens must be private regular files")
        if metadata.st_size > 65536:
            raise ValueError("Private configuration file is too large")
        return source.read()


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, source, code, message, headers, new_url):
        return None


def request_json(url: str, payload: dict | None = None, *, token: str | None = None) -> dict:
    headers = {"Content-Type": "application/json", "User-Agent": "research-hub/0.1"}
    if token:
        headers["Authorization"] = "Bearer " + token
    request = urllib.request.Request(
        url, data=json.dumps(payload).encode() if payload is not None else None, headers=headers
    )
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    try:
        with opener.open(request, timeout=40) as response:
            result = json.loads(response.read(1024 * 1024))
    except urllib.error.HTTPError as error:
        raise RuntimeError(f"HTTP operation rejected ({error.code})") from None
    except (OSError, ValueError):
        raise RuntimeError("HTTP operation unavailable") from None
    if not isinstance(result, dict):
        raise RuntimeError("HTTP operation returned invalid data")
    return result


@dataclass(frozen=True)
class InboxConfig:
    bridge_store: Path
    group_jid: str
    hub_root: Path
    state_dir: Path
    webhook_url: str
    start_date: str
    timezone: str = "America/Bogota"
    poll_seconds: int = 10

    def bridge(self, endpoint: str, payload: dict | None = None) -> dict:
        config = json.loads(read_private(self.bridge_store / "config.json"))
        port = config.get("port")
        if type(port) is not int or not 1024 <= port <= 65535:
            raise ValueError("Invalid bridge port")
        token = read_private(self.bridge_store / "api_token").strip()
        if not re.fullmatch(r"[A-Za-z0-9_-]{43}", token):
            raise ValueError("Invalid bridge token")
        result = request_json(f"http://127.0.0.1:{port}/api/{endpoint}", payload, token=token)
        if result.get("success") is not True:
            raise RuntimeError("Bridge operation failed")
        return result

    def status(self) -> dict:
        status = self.bridge("status")
        if self.group_jid not in status.get("allowed_chats", []):
            raise RuntimeError("Configured inbox group is no longer authorized")
        return status


def load_config() -> InboxConfig:
    path = Path(
        os.environ.get("RH_INBOX_CONFIG", Path.home() / ".config/research-hub/whatsapp-inbox.json")
    )
    values = json.loads(read_private(path))
    if not re.fullmatch(r"[0-9]{5,32}(?:-[0-9]{1,20})?@g\.us", values["group_jid"]):
        raise ValueError("Inbox must target one configured group")
    state = Path(
        os.environ.get("RH_INBOX_STATE_DIR", Path.home() / ".local/state/research-hub/whatsapp")
    )
    return InboxConfig(
        bridge_store=Path(values["bridge_store"]),
        group_jid=values["group_jid"],
        hub_root=Path(values["hub_root"]),
        state_dir=state,
        webhook_url=values.get("webhook_url", ""),
        start_date=values["start_date"],
        timezone=values.get("timezone", "America/Bogota"),
        poll_seconds=max(2, int(values.get("poll_seconds", 10))),
    )
