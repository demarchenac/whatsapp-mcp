# research-hub

Personal knowledge base: one folder per research **topic** under `topics/`, fed by the `rh` CLI
(yt-dlp + faster-whisper). Layout and commands: `README.md`, `uv run rh --help`.

## Running a research

1. **Scope.** Create the topic (`uv run rh new "<title>"`) and fill its `README.md`: research
   question, scope, open questions. Done when the question is concrete enough to say which
   sources are irrelevant.
2. **Ingest.** `uv run rh ingest <topic> <url…>`. For long playlists/channels pass `--limit` and
   confirm the count with Cristhian first: whisper on GPU runs at roughly 20× realtime. Run
   long ingests in the background.
3. **Read.** Read every transcript in `sources.md` that bears on the question; write per-source
   notes in `notes/` when a source is dense.
4. **Synthesize** into `findings.md`. Done when every claim carries a citation in the form
   `[short title](sources/<id>/transcript.md) @ mm:ss`, and contradictions between sources are
   stated rather than resolved silently.

Write topic content in the language Cristhian uses for that topic (usually Spanish); quotes stay in
the source language.

## Conventions

- `sources.md` is derived from `sources/*/meta.json`. After editing a `meta.json` by hand, run
  `uv run rh reindex <topic>` and leave `sources.md` itself untouched.
- Transcripts are machine output: fix obvious mis-hearings of names/terms in place when you are
  sure, and keep everything else verbatim.
- Non-video sources (articles, PDFs, web pages) go in `notes/` as Markdown with their URL; fetch
  pages with Obscura.

## Gotchas

- `av` is pinned to 16.x: PyAV 19 (and possibly 17/18, untested) dropped the `metadata_errors`
  arg faster-whisper 1.2 passes to `av.open`. Lift the pin once faster-whisper ships a fix.
- `rh ingest` re-execs itself once to put the pip-installed cuBLAS/cuDNN on `LD_LIBRARY_PATH`
  (`src/rh/cuda_env.py`); the loader reads that variable only at process start.
- YouTube extraction needs a JS runtime: `node` (via fnm) plus the `yt-dlp-ejs` package. When
  YouTube starts failing, `uv lock --upgrade-package yt-dlp` first.
- Set `RH_ROOT=<dir>` to point the CLI at a throwaway hub for experiments.
- Checks: `uv run ruff check && uv run ruff format --check && uv run pytest`.
