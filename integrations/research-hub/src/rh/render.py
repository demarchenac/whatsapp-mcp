import json
from dataclasses import dataclass

from rh.models import Segment, SourceMeta
from rh.timefmt import format_timestamp

SOFT_PARAGRAPH_SECONDS = 45
HARD_PARAGRAPH_SECONDS = 90
SENTENCE_ENDINGS = (".", "?", "!", "…", "。")


@dataclass(frozen=True)
class Paragraph:
    start: float
    text: str


def group_into_paragraphs(segments: list[Segment]) -> list[Paragraph]:
    """Merge whisper/subtitle segments into readable ~1 minute paragraphs.

    A paragraph closes after SOFT seconds at the next sentence end, or at HARD seconds regardless.
    """
    paragraphs: list[Paragraph] = []
    pending_texts: list[str] = []
    paragraph_start = 0.0

    for segment in segments:
        text = segment.text.strip()
        if not text:
            continue
        if not pending_texts:
            paragraph_start = segment.start
        pending_texts.append(text)

        elapsed = segment.end - paragraph_start
        is_sentence_end = text.endswith(SENTENCE_ENDINGS)
        should_close = elapsed >= HARD_PARAGRAPH_SECONDS or (
            elapsed >= SOFT_PARAGRAPH_SECONDS and is_sentence_end
        )
        if not should_close:
            continue
        paragraphs.append(Paragraph(paragraph_start, " ".join(pending_texts)))
        pending_texts = []

    if pending_texts:
        paragraphs.append(Paragraph(paragraph_start, " ".join(pending_texts)))
    return paragraphs


def timestamp_label(meta: SourceMeta, seconds: float) -> str:
    label = format_timestamp(seconds)
    if meta.is_youtube and meta.video_id:
        return f"[{label}](https://youtu.be/{meta.video_id}?t={int(seconds)})"
    return f"`{label}`"


def render_frontmatter(meta: SourceMeta) -> str:
    fields = {
        "title": meta.title,
        "source_id": meta.source_id,
        "url": meta.url,
        "channel": meta.channel,
        "upload_date": meta.upload_date,
        "duration": format_timestamp(meta.duration_seconds) if meta.duration_seconds else None,
        "language": meta.language,
        "method": meta.method,
        "ingested_at": meta.ingested_at,
        "tags": meta.tags,
    }
    # json.dumps output is valid YAML for strings and lists
    lines = [f"{key}: {json.dumps(value, ensure_ascii=False)}" for key, value in fields.items()]
    return "---\n" + "\n".join(lines) + "\n---"


def render_transcript(meta: SourceMeta, segments: list[Segment]) -> str:
    header_lines = [render_frontmatter(meta), "", f"# {meta.title}", ""]
    source_line = " · ".join(part for part in (meta.channel, meta.upload_date, meta.url) if part)
    if source_line:
        header_lines += [f"> {source_line}", ""]

    body_lines = [
        f"{timestamp_label(meta, paragraph.start)} {paragraph.text}\n"
        for paragraph in group_into_paragraphs(segments)
    ]
    return "\n".join(header_lines + body_lines)
