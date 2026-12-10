import json
import re
import unicodedata
from datetime import date
from pathlib import Path

from rh.models import SourceMeta
from rh.paths import topics_dir
from rh.timefmt import format_timestamp

TOPIC_README_TEMPLATE = """# {title}

- **Creado:** {today}
- **Estado:** en curso

## Pregunta de investigación

<!-- ¿Qué queremos saber y para qué? -->

## Alcance

<!-- Qué entra, qué no, horizonte de tiempo, fuentes preferidas. -->

## Preguntas abiertas

-
"""

FINDINGS_TEMPLATE = """# Hallazgos: {title}

<!-- Síntesis. Cada afirmación cita su fuente: [título](sources/<id>/transcript.md) @ mm:ss -->
"""


def slugify(name: str) -> str:
    ascii_name = unicodedata.normalize("NFKD", name).encode("ascii", "ignore").decode()
    return re.sub(r"[^a-z0-9]+", "-", ascii_name.lower()).strip("-")


def topic_path(topic_slug: str) -> Path:
    return topics_dir() / topic_slug


def create_topic(title: str) -> Path:
    topic_dir = topic_path(slugify(title))
    if topic_dir.exists():
        raise FileExistsError(f"Topic already exists: {topic_dir}")
    (topic_dir / "sources").mkdir(parents=True)
    (topic_dir / "notes").mkdir()
    (topic_dir / "notes" / ".gitkeep").touch()
    today = date.today().isoformat()
    (topic_dir / "README.md").write_text(TOPIC_README_TEMPLATE.format(title=title, today=today))
    (topic_dir / "findings.md").write_text(FINDINGS_TEMPLATE.format(title=title))
    write_sources_index(topic_dir)
    return topic_dir


def require_topic(topic_slug: str) -> Path:
    topic_dir = topic_path(topic_slug)
    if not topic_dir.is_dir():
        raise FileNotFoundError(f"Unknown topic '{topic_slug}'. Create it with: rh new \"<name>\"")
    return topic_dir


def list_topics() -> list[str]:
    if not topics_dir().is_dir():
        return []
    return sorted(path.name for path in topics_dir().iterdir() if (path / "README.md").exists())


def load_sources(topic_dir: Path) -> list[SourceMeta]:
    meta_files = sorted((topic_dir / "sources").glob("*/meta.json"))
    return [SourceMeta.from_dict(json.loads(meta_file.read_text())) for meta_file in meta_files]


def write_sources_index(topic_dir: Path) -> None:
    """sources.md is derived from every sources/*/meta.json, so it never drifts."""
    sources = sorted(load_sources(topic_dir), key=lambda source: source.upload_date or "")
    lines = [
        "# Fuentes",
        "",
        f"{len(sources)} fuente(s). Archivo generado por `rh`; no editar a mano.",
        "",
        "| Fuente | Canal | Fecha | Duración | Idioma | Método |",
        "|---|---|---|---|---|---|",
    ]
    for source in sources:
        duration = format_timestamp(source.duration_seconds) if source.duration_seconds else ""
        title = source.title.replace("|", "\\|")
        lines.append(
            f"| [{title}](sources/{source.source_id}/transcript.md) | {source.channel or ''} "
            f"| {source.upload_date or ''} | {duration} | {source.language or ''} "
            f"| {source.method or ''} |"
        )
    (topic_dir / "sources.md").write_text("\n".join(lines) + "\n")
