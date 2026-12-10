import os
from pathlib import Path


def hub_root() -> Path:
    override = os.environ.get("RH_ROOT")
    if override:
        return Path(override).expanduser().resolve()
    # src/rh/paths.py -> repo root (the project is installed editable by uv)
    return Path(__file__).resolve().parents[2]


def topics_dir() -> Path:
    return hub_root() / "topics"


def media_cache_dir() -> Path:
    return hub_root() / ".cache" / "media"
