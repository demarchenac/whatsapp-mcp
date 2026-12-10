"""Accept the literal T3 link returned by the host, including Markdown wrappers."""

import re
from urllib.parse import urlsplit


def thread_url(link: str) -> str:
    if not isinstance(link, str) or "\n" in link or "\r" in link:
        raise ValueError("A real T3 thread link is required")
    wrapped = re.fullmatch(r"\[[^\n]*\]\(([^\s]+)\)", link)
    url = wrapped[1] if wrapped else link
    parts = urlsplit(url)
    if parts.scheme not in {"t3-thread", "t3", "http", "https"} or not parts.netloc:
        raise ValueError("A real T3 thread link is required")
    return url
