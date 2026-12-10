import argparse
import sys

from rh.cuda_env import ensure_cuda_libs_on_path
from rh.inbox.cli import register_parser
from rh.ingest import IngestOptions, ingest
from rh.topics import create_topic, list_topics, load_sources, require_topic, write_sources_index
from rh.transcriber import DEFAULT_MODEL


def handle_new(args: argparse.Namespace) -> int:
    topic_dir = create_topic(args.title)
    print(topic_dir)
    return 0


def handle_ingest(args: argparse.Namespace) -> int:
    ensure_cuda_libs_on_path()
    topic_dir = require_topic(args.topic)
    options = IngestOptions(
        model_name=args.model,
        language=args.language,
        should_prefer_subtitles=args.subs,
        should_overwrite=args.force,
        tags=tuple(args.tag),
    )
    failure_count = sum(ingest(topic_dir, target, options, args.limit) for target in args.targets)
    return 1 if failure_count else 0


def handle_list(args: argparse.Namespace) -> int:
    for topic_slug in list_topics():
        source_count = len(load_sources(require_topic(topic_slug)))
        print(f"{topic_slug}\t{source_count} source(s)")
    return 0


def handle_reindex(args: argparse.Namespace) -> int:
    topic_slugs = [args.topic] if args.topic else list_topics()
    for topic_slug in topic_slugs:
        write_sources_index(require_topic(topic_slug))
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="rh", description="Research hub knowledge base CLI")
    commands = parser.add_subparsers(dest="command", required=True)
    register_parser(commands)

    new_parser = commands.add_parser("new", help="create a research topic")
    new_parser.add_argument("title", help='human title, e.g. "Mercado inmobiliario Bogotá"')
    new_parser.set_defaults(handler=handle_new)

    ingest_parser = commands.add_parser(
        "ingest", help="download + transcribe videos/playlists/channels or local media into a topic"
    )
    ingest_parser.add_argument("topic", help="topic slug (folder name under topics/)")
    ingest_parser.add_argument("targets", nargs="+", help="yt-dlp URL or local media file")
    ingest_parser.add_argument(
        "--subs", action="store_true", help="use the video's manual subtitles when present (faster)"
    )
    ingest_parser.add_argument("--model", default=DEFAULT_MODEL, help="faster-whisper model")
    ingest_parser.add_argument("--language", help="force transcription language (es, en…)")
    ingest_parser.add_argument("--limit", type=int, help="max videos per playlist/channel")
    ingest_parser.add_argument("--tag", action="append", default=[], help="tag (repeatable)")
    ingest_parser.add_argument("--force", action="store_true", help="re-ingest existing sources")
    ingest_parser.set_defaults(handler=handle_ingest)

    list_parser = commands.add_parser("list", help="list topics and source counts")
    list_parser.set_defaults(handler=handle_list)

    reindex_parser = commands.add_parser("reindex", help="rebuild sources.md from meta.json files")
    reindex_parser.add_argument("topic", nargs="?")
    reindex_parser.set_defaults(handler=handle_reindex)
    return parser


def main() -> None:
    args = build_parser().parse_args()
    try:
        sys.exit(args.handler(args))
    except (FileNotFoundError, FileExistsError, ValueError, RuntimeError) as error:
        print(f"[rh] {error}", file=sys.stderr)
        sys.exit(2)
