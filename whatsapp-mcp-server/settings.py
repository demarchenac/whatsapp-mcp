"""Private local configuration shared with the Go bridge."""

import json
import os
import re
import stat
import sys
from dataclasses import dataclass
from pathlib import Path

CHAT_PATTERN = re.compile(r"[0-9]{5,32}(?:-[0-9]{1,20})?@(s\.whatsapp\.net|g\.us|lid|newsletter)")


def normalize_chat(value: str) -> str:
    chat = value.strip()
    if "@" not in chat:
        chat = chat.removeprefix("+") + "@s.whatsapp.net"
    if not CHAT_PATTERN.fullmatch(chat):
        raise ValueError("Invalid chat identifier")
    return chat


def default_store_dir() -> Path:
    if directory := os.environ.get("WHATSAPP_STORE_DIR"):
        return Path(directory).expanduser().absolute()
    if sys.platform == "darwin":
        return Path.home() / "Library/Application Support/whatsapp-mcp"
    if sys.platform == "win32":
        return Path(os.environ["APPDATA"]) / "whatsapp-mcp"
    return Path(os.environ.get("XDG_CONFIG_HOME", Path.home() / ".config")) / "whatsapp-mcp"


def read_private_file(path: Path) -> str:
    if path.parent.is_symlink():
        raise ValueError("Private store must not be a symlink")
    descriptor = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    with os.fdopen(descriptor, encoding="utf-8") as source:
        metadata = os.fstat(source.fileno())
        if not stat.S_ISREG(metadata.st_mode) or metadata.st_size > 64 * 1024:
            raise ValueError("Invalid private configuration file")
        if os.name != "nt" and metadata.st_mode & 0o077:
            raise ValueError("Private files must have permissions 0600; run bridge --check")
        return source.read()


@dataclass(frozen=True)
class Settings:
    store_dir: Path
    port: int = 8080
    can_send: bool = False

    @property
    def api_url(self) -> str:
        return f"http://127.0.0.1:{self.port}/api"

    @property
    def token(self) -> str:
        token = read_private_file(self.store_dir / "api_token").strip()
        if not re.fullmatch(r"[A-Za-z0-9_-]{43}", token):
            raise ValueError("Invalid bridge API token")
        return token


def load_settings() -> Settings:
    directory = default_store_dir()
    try:
        config = json.loads(read_private_file(directory / "config.json"))
    except FileNotFoundError:
        return Settings(directory)
    port = config.get("port", 8080)
    if type(port) is not int or not 1024 <= port <= 65535:
        raise ValueError("Invalid bridge port")
    return Settings(directory, port, config.get("enable_send") is True)
