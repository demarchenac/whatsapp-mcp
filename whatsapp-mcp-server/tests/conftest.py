import json
import re
import sqlite3
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from types import SimpleNamespace

import pytest

ALPHA = "15550000001@s.whatsapp.net"
BETA = "15550000002@s.whatsapp.net"
TOKEN = "a" * 43


@pytest.fixture
def local_bridge(tmp_path, monkeypatch):
    tmp_path.chmod(0o700)
    policy = {"allowed_chats": [ALPHA], "enable_send": False, "connected": True}
    requests = []

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_GET(self):
            requests.append(("GET", self.path, self.headers.get("Authorization")))
            assert self.headers.get("Authorization") == f"Bearer {TOKEN}"
            payload = {
                "success": True,
                "connected": policy["connected"],
                "read_only": not policy["enable_send"],
                "allowed_chats": policy["allowed_chats"],
                "history_recovery": policy.get("history_recovery", False),
            }
            if "send_allowed_chats" in policy:
                payload["send_allowed_chats"] = policy["send_allowed_chats"]
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(json.dumps(payload).encode())

        def do_POST(self):
            requests.append(("POST", self.path, json.loads(self.rfile.read(int(self.headers["Content-Length"])))))
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(b'{"success":true,"message":"synthetic"}')

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    config = {"allowed_chats": [ALPHA], "enable_send": False, "port": server.server_port}
    config_file = tmp_path / "config.json"
    config_file.write_text(json.dumps(config))
    config_file.chmod(0o600)
    token_file = tmp_path / "api_token"
    token_file.write_text(TOKEN)
    token_file.chmod(0o600)
    (tmp_path / "outbox").mkdir(mode=0o700)
    (tmp_path / "media").mkdir(mode=0o700)
    source = (Path(__file__).parents[2] / "whatsapp-bridge/storage.go").read_text()
    schema = re.search(r"db\.Exec\(`(\s*CREATE TABLE.*?)`\)", source, re.S).group(1)
    database = tmp_path / "messages.db"
    with sqlite3.connect(database) as connection:
        connection.executescript(schema)
        for chat, name, content in [(ALPHA, "Alpha", "synthetic-alpha"), (BETA, "Beta", "private-beta")]:
            connection.execute("INSERT INTO chats VALUES(?,?,?)", (chat, name, "2026-12-09 12:00:00+00:00"))
            connection.execute(
                "INSERT INTO messages(id,chat_jid,sender,content,timestamp,is_from_me,media_type,filename) VALUES(?,?,?,?,?,?,?,?)",
                ("shared-id", chat, chat.split("@")[0], content, "2026-12-09 12:00:00+00:00", 0, "", ""),
            )
    database.chmod(0o600)
    monkeypatch.setenv("WHATSAPP_STORE_DIR", str(tmp_path))
    try:
        yield SimpleNamespace(directory=tmp_path, policy=policy, config=config, requests=requests, database=database)
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)
