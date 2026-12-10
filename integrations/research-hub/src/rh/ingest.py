import json
import sys
from dataclasses import dataclass
from datetime import datetime
from pathlib import Path

from rh import media
from rh.models import Segment, SourceMeta
from rh.render import render_transcript
from rh.subtitles import parse_vtt
from rh.timefmt import format_upload_date
from rh.topics import slugify, write_sources_index
from rh.transcriber import DEFAULT_MODEL, transcribe_audio


@dataclass(frozen=True)
class IngestOptions:
    model_name: str = DEFAULT_MODEL
    language: str | None = None
    should_prefer_subtitles: bool = False
    should_overwrite: bool = False
    tags: tuple[str, ...] = ()


def log(message: str) -> None:
    print(f"[rh] {message}", file=sys.stderr)


def now_iso() -> str:
    return datetime.now().astimezone().isoformat(timespec="seconds")


def write_source(topic_dir: Path, meta: SourceMeta, segments: list[Segment]) -> Path:
    source_dir = topic_dir / "sources" / meta.source_id
    source_dir.mkdir(parents=True, exist_ok=True)
    (source_dir / "meta.json").write_text(json.dumps(meta.to_dict(), ensure_ascii=False, indent=2))
    transcript_path = source_dir / "transcript.md"
    transcript_path.write_text(render_transcript(meta, segments))
    return transcript_path


def is_already_ingested(topic_dir: Path, source_id: str) -> bool:
    return (topic_dir / "sources" / source_id / "transcript.md").exists()


def meta_from_info(info: dict, options: IngestOptions) -> SourceMeta:
    return SourceMeta(
        source_id=media.source_id_for(info),
        title=info.get("title") or info["id"],
        url=info.get("webpage_url"),
        video_id=info.get("id"),
        extractor=info.get("extractor_key"),
        channel=info.get("channel") or info.get("uploader"),
        upload_date=format_upload_date(info.get("upload_date")),
        duration_seconds=info.get("duration"),
        language=info.get("language"),
        ingested_at=now_iso(),
        tags=list(options.tags),
    )


def segments_from_subtitles(info: dict, meta: SourceMeta) -> list[Segment] | None:
    subtitle_lang = media.pick_manual_subtitle_lang(info)
    if not subtitle_lang:
        log("  no manual subtitles; falling back to whisper")
        return None
    subtitle_path = media.download_subtitles(info, subtitle_lang)
    if not subtitle_path:
        return None
    meta.language = subtitle_lang
    meta.method = f"subtitles:{subtitle_lang}"
    return parse_vtt(subtitle_path)


def segments_from_whisper(audio_path: Path, meta: SourceMeta, options: IngestOptions):
    transcription = transcribe_audio(audio_path, options.model_name, options.language)
    meta.language = transcription.language
    meta.method = transcription.model_label
    return transcription.segments


def ingest_url(topic_dir: Path, video_url: str, options: IngestOptions) -> Path | None:
    info = media.fetch_info(video_url)
    meta = meta_from_info(info, options)
    log(f"{meta.title} ({meta.source_id})")
    if is_already_ingested(topic_dir, meta.source_id) and not options.should_overwrite:
        log("  already ingested, skipping (use --force to redo)")
        return None

    segments = segments_from_subtitles(info, meta) if options.should_prefer_subtitles else None
    if segments is None:
        log("  downloading audio…")
        segments = segments_from_whisper(media.download_audio(info), meta, options)

    transcript_path = write_source(topic_dir, meta, segments)
    log(f"  → {transcript_path}")
    return transcript_path


def ingest_local_file(topic_dir: Path, file_path: Path, options: IngestOptions) -> Path | None:
    meta = SourceMeta(
        source_id=f"local-{slugify(file_path.stem)}",
        title=file_path.stem,
        url=str(file_path.resolve()),
        extractor="local",
        ingested_at=now_iso(),
        tags=list(options.tags),
    )
    log(f"{meta.title} ({meta.source_id})")
    if is_already_ingested(topic_dir, meta.source_id) and not options.should_overwrite:
        log("  already ingested, skipping (use --force to redo)")
        return None
    segments = segments_from_whisper(file_path, meta, options)
    meta.duration_seconds = segments[-1].end if segments else None
    transcript_path = write_source(topic_dir, meta, segments)
    log(f"  → {transcript_path}")
    return transcript_path


def ingest(topic_dir: Path, target: str, options: IngestOptions, limit: int | None = None) -> int:
    """Ingest a local file or any yt-dlp URL (video, playlist, channel). Returns failure count."""
    local_path = Path(target).expanduser()
    if local_path.is_file():
        ingest_local_file(topic_dir, local_path, options)
        write_sources_index(topic_dir)
        return 0

    video_urls = media.expand_urls(target, limit)
    log(f"{len(video_urls)} video(s) to ingest")
    failure_count = 0
    for video_url in video_urls:
        try:
            ingest_url(topic_dir, video_url, options)
        except Exception as error:  # noqa: BLE001 - one bad video must not stop a playlist
            failure_count += 1
            log(f"  FAILED {video_url}: {error}")
    write_sources_index(topic_dir)
    return failure_count
