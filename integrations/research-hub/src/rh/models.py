from dataclasses import asdict, dataclass, field


@dataclass(frozen=True)
class Segment:
    start: float
    end: float
    text: str


@dataclass
class SourceMeta:
    source_id: str
    title: str
    url: str | None = None
    video_id: str | None = None
    extractor: str | None = None
    channel: str | None = None
    upload_date: str | None = None
    duration_seconds: float | None = None
    language: str | None = None
    method: str | None = None
    ingested_at: str | None = None
    tags: list[str] = field(default_factory=list)

    def to_dict(self) -> dict:
        return asdict(self)

    @classmethod
    def from_dict(cls, data: dict) -> "SourceMeta":
        known_fields = cls.__dataclass_fields__.keys()
        return cls(**{key: value for key, value in data.items() if key in known_fields})

    @property
    def is_youtube(self) -> bool:
        return (self.extractor or "").lower().startswith("youtube")
