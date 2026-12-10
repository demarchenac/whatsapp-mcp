import sys
from dataclasses import dataclass
from functools import cache
from pathlib import Path

from rh.models import Segment

DEFAULT_MODEL = "large-v3-turbo"
COMPUTE_TYPE_BY_DEVICE = {"cuda": "float16", "cpu": "int8"}


@dataclass(frozen=True)
class Transcription:
    segments: list[Segment]
    language: str
    model_label: str


@cache
def load_model(model_name: str, device: str):
    from faster_whisper import WhisperModel

    return WhisperModel(model_name, device=device, compute_type=COMPUTE_TYPE_BY_DEVICE[device])


def transcribe_audio(
    audio_path: Path, model_name: str = DEFAULT_MODEL, language: str | None = None
) -> Transcription:
    try:
        return run_transcription(audio_path, model_name, language, "cuda")
    except (RuntimeError, ValueError) as cuda_error:
        # CUDA/cuDNN problems surface either at load time or on the first decoded segment
        print(f"\n[rh] CUDA failed ({cuda_error}); retrying on CPU", file=sys.stderr)
        return run_transcription(audio_path, model_name, language, "cpu")


def run_transcription(
    audio_path: Path, model_name: str, language: str | None, device: str
) -> Transcription:
    model = load_model(model_name, device)
    raw_segments, info = model.transcribe(
        str(audio_path), language=language, vad_filter=True, beam_size=5
    )
    segments: list[Segment] = []
    for raw_segment in raw_segments:
        segments.append(Segment(raw_segment.start, raw_segment.end, raw_segment.text))
        print_progress(raw_segment.end, info.duration)
    print(file=sys.stderr)
    return Transcription(segments, info.language, f"faster-whisper:{model_name}:{device}")


def print_progress(done_seconds: float, total_seconds: float) -> None:
    if not total_seconds:
        return
    percent = min(100, done_seconds / total_seconds * 100)
    print(f"\r[rh]   transcribing… {percent:5.1f}%", end="", file=sys.stderr, flush=True)
