from pathlib import Path

import webvtt

from rh.models import Segment


def parse_vtt(vtt_path: Path) -> list[Segment]:
    """Parse a VTT file, dropping the rolling duplicates YouTube captions repeat line by line."""
    segments: list[Segment] = []
    previous_line = ""
    for caption in webvtt.read(str(vtt_path)):
        for line in caption.text.splitlines():
            text = line.strip()
            if not text or text == previous_line:
                continue
            segments.append(Segment(caption.start_in_seconds, caption.end_in_seconds, text))
            previous_line = text
    return segments
