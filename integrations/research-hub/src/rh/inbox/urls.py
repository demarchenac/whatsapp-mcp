"""Conservative URL identities; tracking parameters never create another research."""

import hashlib
import ipaddress
import re
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit

TRACKING_KEYS = {"fbclid", "gclid", "dclid", "igsh", "igshid", "mc_cid", "mc_eid"}


def canonical_url(value: str) -> str:
    parts = urlsplit(value.strip())
    if parts.scheme.lower() not in {"https", "http"} or not parts.hostname:
        raise ValueError("Only public HTTP(S) links can enter the research inbox")
    if parts.username or parts.password:
        raise ValueError("Links containing credentials are not accepted")
    hostname = parts.hostname.lower().encode("idna").decode()
    if (
        hostname == "localhost"
        or "." not in hostname
        or hostname.endswith((".local", ".localhost"))
    ):
        raise ValueError("Local network links are not accepted")
    try:
        address = ipaddress.ip_address(hostname)
    except ValueError:
        address = None
    if address is not None and not address.is_global:
        raise ValueError("Local network links are not accepted")
    query = [
        (key, value)
        for key, value in parse_qsl(parts.query, keep_blank_values=True)
        if not key.lower().startswith("utm_") and key.lower() not in TRACKING_KEYS
    ]
    path = parts.path or "/"
    youtube_hosts = {"youtu.be", "youtube.com", "www.youtube.com", "m.youtube.com"}
    if hostname in youtube_hosts:
        video_id = dict(query).get("v")
        if hostname == "youtu.be":
            video_id = path.strip("/").split("/")[0]
        if path.startswith(("/shorts/", "/embed/", "/live/")):
            video_id = path.strip("/").split("/")[1]
        if video_id and re.fullmatch(r"[A-Za-z0-9_-]{11}", video_id):
            return "https://www.youtube.com/watch?v=" + video_id
    if hostname in {"instagram.com", "www.instagram.com", "m.instagram.com"}:
        hostname = "www.instagram.com"
        path = path.rstrip("/") + "/"
        if re.fullmatch(r"/(?:reel|reels|p|tv)/[A-Za-z0-9_-]+/", path):
            path = path.replace("/reels/", "/reel/", 1)
            query = []
    if hostname in {"tiktok.com", "www.tiktok.com", "m.tiktok.com"}:
        hostname = "www.tiktok.com"
        query = [
            (key, value)
            for key, value in query
            if key.lower() not in {"_r", "_t", "is_from_webapp", "sender_device", "web_id"}
        ]
    port = parts.port
    if port and (parts.scheme.lower(), port) not in {("https", 443), ("http", 80)}:
        hostname += f":{port}"
    fragment = parts.fragment if parts.fragment.startswith(("/", "!")) else ""
    return urlunsplit((parts.scheme.lower(), hostname, path, urlencode(sorted(query)), fragment))


def url_key(value: str) -> str:
    return hashlib.sha256(canonical_url(value).encode()).hexdigest()


def extract_urls(content: str) -> list[str]:
    urls = {}
    for match in re.findall(r"https?://[^\s<>\"']+", content):
        candidate = match.rstrip(".,;:!?)]}")
        try:
            urls.setdefault(canonical_url(candidate), candidate)
        except ValueError:
            continue
    return list(urls.values())
