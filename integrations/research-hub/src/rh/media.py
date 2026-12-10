"""yt-dlp wrapper: expand playlists, read metadata, download audio or manual subtitles."""

from pathlib import Path

from yt_dlp import YoutubeDL

from rh.paths import media_cache_dir

PREFERRED_SUBTITLE_LANGS = ("es", "en")

BASE_OPTIONS = {
    "quiet": True,
    "no_warnings": True,
    "noprogress": True,
    # YouTube needs a JS runtime + the yt-dlp-ejs solver; node is on PATH via fnm
    "js_runtimes": {"node": {}, "deno": {}},
}


def expand_urls(url: str, limit: int | None = None) -> list[str]:
    """Return the video URLs behind a video, playlist or channel URL."""
    with YoutubeDL({**BASE_OPTIONS, "extract_flat": "in_playlist"}) as ydl:
        info = ydl.extract_info(url, download=False)
    if info.get("_type") != "playlist":
        return [info.get("webpage_url") or url]
    entry_urls = [entry["url"] for entry in info.get("entries") or [] if entry and entry.get("url")]
    return entry_urls[:limit] if limit else entry_urls


def fetch_info(url: str) -> dict:
    with YoutubeDL(BASE_OPTIONS) as ydl:
        return ydl.sanitize_info(ydl.extract_info(url, download=False))


def source_id_for(info: dict) -> str:
    return f"{info['extractor_key'].lower()}-{info['id']}"


def pick_manual_subtitle_lang(info: dict) -> str | None:
    """Prefer the video's own language, then es/en. Auto-captions are skipped: whisper is better."""
    available_langs = (info.get("subtitles") or {}).keys()
    video_lang = info.get("language")
    candidates = [video_lang, *PREFERRED_SUBTITLE_LANGS] if video_lang else PREFERRED_SUBTITLE_LANGS
    for candidate in candidates:
        exact_or_regional = [
            lang
            for lang in available_langs
            if lang == candidate or lang.startswith(f"{candidate}-")
        ]
        if exact_or_regional:
            return exact_or_regional[0]
    return None


def download_subtitles(info: dict, lang: str) -> Path | None:
    cache_dir = media_cache_dir()
    cache_dir.mkdir(parents=True, exist_ok=True)
    output_stem = cache_dir / source_id_for(info)
    options = {
        **BASE_OPTIONS,
        "skip_download": True,
        "writesubtitles": True,
        "subtitleslangs": [lang],
        "subtitlesformat": "vtt",
        "outtmpl": f"{output_stem}.%(ext)s",
    }
    with YoutubeDL(options) as ydl:
        ydl.download([info["webpage_url"]])
    subtitle_path = Path(f"{output_stem}.{lang}.vtt")
    return subtitle_path if subtitle_path.exists() else None


def download_audio(info: dict) -> Path:
    cache_dir = media_cache_dir()
    cache_dir.mkdir(parents=True, exist_ok=True)
    cached_audio = sorted(cache_dir.glob(f"{source_id_for(info)}.audio.*"))
    if cached_audio:
        return cached_audio[0]
    options = {
        **BASE_OPTIONS,
        "format": "bestaudio/best",
        "outtmpl": str(cache_dir / f"{source_id_for(info)}.audio.%(ext)s"),
    }
    with YoutubeDL(options) as ydl:
        downloaded_info = ydl.extract_info(info["webpage_url"], download=True)
    return Path(downloaded_info["requested_downloads"][0]["filepath"])
