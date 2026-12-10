import hashlib
import sqlite3
from concurrent.futures import ThreadPoolExecutor

import pytest

from rh.inbox.config import InboxConfig
from rh.inbox.links import thread_url
from rh.inbox.service import collect, deliver, reconcile
from rh.inbox.storage import add_url, attach, claim, complete, open_store, seed_existing
from rh.inbox.urls import canonical_url, extract_urls, url_key

GROUP = "120363000000000001@g.us"


def test_host_markdown_link_keeps_a_valid_external_identity():
    link = "[Research](t3-thread://v2/environment/thread:project:example:123)"
    assert thread_url(link) == "t3-thread://v2/environment/thread:project:example:123"
    with pytest.raises(ValueError):
        thread_url("[Untrusted](javascript:alert(1))")


@pytest.fixture
def config(tmp_path, monkeypatch):
    bridge = tmp_path / "bridge"
    bridge.mkdir()
    with sqlite3.connect(bridge / "messages.db") as database:
        database.execute(
            "CREATE TABLE messages(id TEXT, chat_jid TEXT, content TEXT, "
            "timestamp TEXT,is_from_me INTEGER)"
        )
    config = InboxConfig(bridge, GROUP, tmp_path / "hub", tmp_path / "state", "", "2026-12-09")
    monkeypatch.setattr(
        InboxConfig,
        "status",
        lambda _self: {"allowed_chats": [GROUP], "connected": True, "read_only": False},
    )
    return config


def finish_fixture(config):
    findings = config.hub_root / "topics/fixture/findings.md"
    findings.parent.mkdir(parents=True)
    findings.write_text("Synthetic findings with a [citation](https://example.com/source). " * 3)
    with open_store(config.state_dir) as database:
        add_url(database, "https://example.com/source", "fixture")
        key = url_key("https://example.com/source")
        attach(database, key, "thread-one", "https://t3.example/threads/thread-one")
        complete(
            database,
            key,
            {
                "title": "Synthetic research",
                "bullets": ["A checked synthetic conclusion."],
                "topic_slug": "fixture",
            },
            config.hub_root,
        )
    return key


@pytest.mark.parametrize(
    ("original", "repeated"),
    [
        (
            "https://www.youtube.com/watch?v=abcdefghijk",
            "https://youtu.be/abcdefghijk?si=tracking&t=30",
        ),
        (
            "https://www.youtube.com/watch?v=abcdefghijk",
            "https://youtube.com/shorts/abcdefghijk?utm_source=chat",
        ),
        (
            "https://instagram.com/reel/ABCDE/",
            "https://www.instagram.com/reel/ABCDE/?igsh=tracking",
        ),
        (
            "https://instagram.com/reel/ABCDE/",
            "https://www.instagram.com/reel/ABCDE/?jplx=another-share-token",
        ),
        (
            "https://example.com/story?id=1",
            "https://EXAMPLE.com:443/story?utm_source=whatsapp&id=1#details",
        ),
    ],
)
def test_tracking_and_share_variants_keep_one_identity(original, repeated):
    assert url_key(original) == url_key(repeated)


def test_meaningful_queries_and_hash_routes_remain_distinct():
    assert url_key("https://example.com/story?id=1") != url_key("https://example.com/story?id=2")
    assert url_key("https://example.com/#/one") != url_key("https://example.com/#/two")
    assert extract_urls("https://localhost/a https://127.0.0.1/a https://example.com/a") == [
        "https://example.com/a"
    ]
    with pytest.raises(ValueError):
        canonical_url("https://name:password@example.com/a")


def test_identity_upgrade_preserves_an_assigned_thread(config):
    legacy = "https://www.instagram.com/reel/ABCDE/?jplx=legacy-token"
    legacy_key = hashlib.sha256(legacy.encode()).hexdigest()
    with open_store(config.state_dir) as database:
        database.execute(
            "INSERT INTO items(key,canonical_url,source_url,state,thread_id,created_at) "
            "VALUES(?,?,?,'running','original-thread',1)",
            (legacy_key, legacy, legacy),
        )
        database.execute("UPDATE metadata SET value='1' WHERE key='canonical_version'")
    with open_store(config.state_dir) as database:
        assert not add_url(database, "https://instagram.com/reel/ABCDE/", "repeated")
        row = database.execute("SELECT key,thread_id FROM items").fetchone()
        assert tuple(row) == (legacy_key, "original-thread")
        assert database.execute("SELECT COUNT(*) FROM items").fetchone()[0] == 1


def test_completed_link_is_not_recreated_after_restart(config):
    key = finish_fixture(config)
    with open_store(config.state_dir) as database:
        assert not add_url(database, "https://example.com/source?utm_medium=chat", "second-message")
    with open_store(config.state_dir) as database:
        assert claim(database) is None
        assert database.execute("SELECT COUNT(*) FROM items").fetchone()[0] == 1
        assert (
            database.execute("SELECT thread_id FROM items WHERE key=?", (key,)).fetchone()[0]
            == "thread-one"
        )
        assert database.execute("SELECT COUNT(*) FROM outbox").fetchone()[0] == 1


def test_existing_thread_is_reused_for_the_first_whatsapp_delivery(config):
    with open_store(config.state_dir) as database:
        seed_existing(
            database,
            [
                {
                    "url": "https://example.com/a",
                    "thread_id": "original",
                    "thread_link": "https://t3.example/original",
                }
            ],
        )
    with open_store(config.state_dir) as database:
        assert add_url(database, "https://example.com/a?utm_source=whatsapp", "first-whatsapp")
        assert not add_url(database, "https://example.com/a", "repeat")
    with open_store(config.state_dir) as database:
        item = claim(database)
        assert item["thread_id"] == "original"
        assert database.execute("SELECT thread_id FROM items").fetchone()[0] == "original"


def test_concurrent_dispatch_has_one_winner_and_recovery_reuses_thread(config):
    with open_store(config.state_dir) as database:
        add_url(database, "https://example.com/a", "one")
        add_url(database, "https://example.com/b", "two")

    def compete():
        with open_store(config.state_dir) as database:
            return claim(database)

    with ThreadPoolExecutor(max_workers=2) as workers:
        results = list(workers.map(lambda _index: compete(), range(2)))
    selected = [result for result in results if result is not None]
    assert len(selected) == 1
    item = selected[0]
    with open_store(config.state_dir) as database:
        attach(database, item["key"], "stable-thread", "https://t3.example/stable-thread")
        database.execute("UPDATE items SET lease_until=0 WHERE key=?", (item["key"],))
    with open_store(config.state_dir) as database:
        recovered = claim(database)
        assert recovered["thread_id"] == "stable-thread"
        assert recovered["client_request_id"] == item["client_request_id"]
        with pytest.raises(ValueError):
            attach(database, item["key"], "another-thread", "https://t3.example/another")


def test_collector_scopes_chat_date_and_generated_replies(config):
    finish_fixture(config)
    with open_store(config.state_dir) as database:
        body = database.execute("SELECT body FROM outbox").fetchone()[0]
    fixtures = [
        ("other", "999999999@g.us", "https://example.com/other", "2026-12-09T20:00:00-05:00", 1),
        ("old", GROUP, "https://example.com/old", "2026-12-08T20:00:00-05:00", 1),
        ("human", GROUP, "https://example.com/new?utm_source=chat", "2026-12-09T20:00:00-05:00", 1),
        ("again", GROUP, "https://example.com/new", "2026-12-09T20:01:00-05:00", 1),
        ("reply", GROUP, body, "2026-12-09T20:02:00-05:00", 1),
    ]
    with sqlite3.connect(config.bridge_store / "messages.db") as archive:
        archive.executemany("INSERT INTO messages VALUES(?,?,?,?,?)", fixtures)
    assert collect(config)["new_urls"] == 1
    assert collect(config)["new_urls"] == 0
    with open_store(config.state_dir) as database:
        assert database.execute("SELECT COUNT(*) FROM items").fetchone()[0] == 2
        assert database.execute("SELECT COUNT(*) FROM occurrences").fetchone()[0] == 3


def test_uncertain_delivery_is_not_retried_and_can_be_reconciled(config, monkeypatch):
    key = finish_fixture(config)
    calls = []

    def timeout(_self, endpoint, payload=None):
        calls.append((endpoint, payload))
        raise RuntimeError("synthetic timeout")

    monkeypatch.setattr(InboxConfig, "bridge", timeout)
    with pytest.raises(RuntimeError, match="uncertain"):
        deliver(config)
    assert deliver(config) == 0
    assert len(calls) == 1
    payload = calls[0][1]
    assert payload["recipient"] == GROUP
    with sqlite3.connect(config.bridge_store / "messages.db") as archive:
        archive.execute(
            "INSERT INTO messages VALUES(?,?,?,?,?)",
            (payload["message_id"], GROUP, payload["message"], "2026-12-09T22:00:00-05:00", 1),
        )
    reconcile(config)
    with open_store(config.state_dir) as database:
        assert (
            database.execute("SELECT state FROM outbox WHERE key=?", (key,)).fetchone()[0] == "sent"
        )
        assert (
            database.execute("SELECT body_hash FROM outbox").fetchone()[0]
            == hashlib.sha256(payload["message"].encode()).hexdigest()
        )


def test_delivery_refuses_a_broader_bridge_policy(config, monkeypatch):
    finish_fixture(config)
    monkeypatch.setattr(
        InboxConfig,
        "status",
        lambda _self: {
            "allowed_chats": [GROUP, "15550000000@s.whatsapp.net"],
            "connected": True,
            "read_only": False,
        },
    )
    with pytest.raises(RuntimeError, match="group alone"):
        deliver(config)


def test_summary_requires_real_findings_and_short_bullets(config):
    key = finish_fixture(config)
    with open_store(config.state_dir) as database:
        database.execute("UPDATE items SET state='running' WHERE key=?", (key,))
        with pytest.raises(ValueError, match="findings"):
            complete(
                database,
                key,
                {"title": "Title", "bullets": ["Point"], "topic_slug": "../../outside"},
                config.hub_root,
            )
        with pytest.raises(ValueError, match="short line"):
            complete(
                database,
                key,
                {"title": "Title", "bullets": ["x" * 221], "topic_slug": "fixture"},
                config.hub_root,
            )
