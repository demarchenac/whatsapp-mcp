# research-hub

Componente de investigación incluido con [WhatsApp MCP](../../README.es.md).
Contiene el código y las pruebas de la integración; cada instalación crea su propia
configuración, cola e investigaciones locales. La copia parte de `research-hub`
`9405f16`, con un prompt de coordinación independiente de la ruta de instalación.

Para conectar WhatsApp con T3, empieza por la
[guía de instalación del inbox](docs/setup.md).

Base de conocimiento para investigaciones de varios temas. Descarga videos, playlists, canales o
podcasts con **yt-dlp**, los transcribe localmente con **faster-whisper** (GPU) y guarda todo como
Markdown con timestamps que enlazan al momento exacto del video.

## Setup

```sh
uv sync   # instala yt-dlp, faster-whisper y cuBLAS/cuDNN de CUDA 12 como paquetes pip
```

La primera transcripción descarga el modelo `large-v3-turbo` (~1.6 GB) a `~/.cache/huggingface`.
Si no hay GPU disponible, usa la CPU automáticamente (es mucho más lento).

## Uso

```sh
uv run rh new "Mercado inmobiliario Bogotá"          # → topics/mercado-inmobiliario-bogota/
uv run rh ingest mercado-inmobiliario-bogota <url>    # video, playlist, canal, ytsearchN:…
uv run rh ingest <tema> <url> --subs                  # usa subtítulos manuales si existen
uv run rh ingest <tema> <playlist> --limit 10 --tag entrevistas
uv run rh ingest <tema> ~/Downloads/podcast.mp3       # archivo local
uv run rh list
uv run rh --help
```

La [bandeja de WhatsApp](docs/whatsapp-inbox.md) puede convertir enlaces de un grupo
personal en hilos de investigación de T3 y devolver un resumen al grupo. Su cola
persistente reutiliza los hilos asociados a enlaces repetidos.

Referencia: en una RTX 3060, 47 min de audio tardan unos 2 min incluyendo la descarga.

## Estructura

```
topics/<tema>/
├── README.md          pregunta de investigación, alcance, preguntas abiertas
├── sources.md         índice generado por rh (no editar)
├── sources/<id>/
│   ├── meta.json      metadatos de yt-dlp
│   └── transcript.md  frontmatter + párrafos con [mm:ss](link al momento)
├── notes/             notas sueltas, recortes, fuentes que no son video
└── findings.md        síntesis con citas a las fuentes
```

El audio descargado queda en `.cache/media/` (está en `.gitignore`). Puedes borrarlo cuando
quieras; lo único que se versiona son las transcripciones.
