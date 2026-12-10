def format_timestamp(total_seconds: float) -> str:
    whole_seconds = int(total_seconds)
    hours, remainder = divmod(whole_seconds, 3600)
    minutes, seconds = divmod(remainder, 60)
    if hours:
        return f"{hours}:{minutes:02d}:{seconds:02d}"
    return f"{minutes:02d}:{seconds:02d}"


def format_upload_date(raw_date: str | None) -> str | None:
    """yt-dlp gives YYYYMMDD; the knowledge base uses ISO dates."""
    if not raw_date or len(raw_date) != 8:
        return raw_date
    return f"{raw_date[:4]}-{raw_date[4:6]}-{raw_date[6:]}"
