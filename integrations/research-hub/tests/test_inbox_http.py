from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread

import pytest

from rh.inbox.config import read_private, request_json


@contextmanager
def local_endpoint():
    requests = []

    class Handler(BaseHTTPRequestHandler):
        def do_GET(self):
            requests.append(self.path)
            if self.path == "/redirect":
                self.send_response(302)
                self.send_header("Location", "/must-not-follow")
                self.end_headers()
                return
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.end_headers()
            self.wfile.write(b'{"success":true}')

        def log_message(self, *_arguments):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        yield f"http://127.0.0.1:{server.server_port}", requests
    finally:
        server.shutdown()
        thread.join()
        server.server_close()


def test_http_ignores_environment_proxy_and_does_not_redirect(monkeypatch):
    monkeypatch.setenv("http_proxy", "http://127.0.0.1:1")
    monkeypatch.setenv("HTTP_PROXY", "http://127.0.0.1:1")
    monkeypatch.setenv("NO_PROXY", "")
    with local_endpoint() as (base, requests):
        assert request_json(base + "/status", token="synthetic-token")["success"] is True
        with pytest.raises(RuntimeError, match="302"):
            request_json(base + "/redirect", token="synthetic-token")
        assert requests == ["/status", "/redirect"]


def test_private_input_rejects_world_readable_and_symlink_files(tmp_path):
    secret = tmp_path / "configuration.json"
    secret.write_text("{}")
    secret.chmod(0o644)
    with pytest.raises(ValueError, match="private"):
        read_private(secret)
    secret.chmod(0o600)
    assert read_private(secret) == "{}"
    alias = tmp_path / "alias"
    alias.symlink_to(secret)
    with pytest.raises(OSError):
        read_private(alias)
