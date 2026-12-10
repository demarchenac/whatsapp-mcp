from rh.models import Segment, SourceMeta
from rh.render import group_into_paragraphs, render_transcript, timestamp_label
from rh.timefmt import format_timestamp, format_upload_date
from rh.topics import slugify


def test_paragraph_closes_at_sentence_end_after_soft_limit():
    segments = [
        Segment(0, 20, "Primera idea"),
        Segment(20, 50, "sigue la idea."),
        Segment(50, 60, "Nueva idea."),
    ]
    paragraphs = group_into_paragraphs(segments)
    assert [p.text for p in paragraphs] == ["Primera idea sigue la idea.", "Nueva idea."]
    assert paragraphs[1].start == 50


def test_paragraph_closes_at_hard_limit_without_punctuation():
    segments = [Segment(index * 30, index * 30 + 30, f"part{index}") for index in range(4)]
    paragraphs = group_into_paragraphs(segments)
    assert paragraphs[0].text == "part0 part1 part2"
    assert paragraphs[1].text == "part3"


def test_youtube_timestamps_link_to_the_moment():
    meta = SourceMeta(source_id="youtube-abc", title="T", video_id="abc", extractor="Youtube")
    assert timestamp_label(meta, 75.9) == "[01:15](https://youtu.be/abc?t=75)"


def test_local_timestamps_are_plain():
    meta = SourceMeta(source_id="local-x", title="T", extractor="local")
    assert timestamp_label(meta, 3725) == "`1:02:05`"


def test_transcript_has_frontmatter_and_title():
    meta = SourceMeta(source_id="local-x", title='Charla "IA"', extractor="local", tags=["ia"])
    transcript = render_transcript(meta, [Segment(0, 5, "Hola.")])
    assert transcript.startswith('---\ntitle: "Charla \\"IA\\""')
    assert 'tags: ["ia"]' in transcript
    assert '# Charla "IA"' in transcript
    assert "`00:00` Hola." in transcript


def test_formatters():
    assert format_timestamp(59) == "00:59"
    assert format_upload_date("20261204") == "2026-12-04"
    assert slugify("Mercado Inmobiliario Bogotá!") == "mercado-inmobiliario-bogota"
