import functools
import http.client
import importlib.util
import socketserver
import tempfile
import threading
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SERVER_PATH = ROOT / "scripts" / "cache-bust-server.py"

spec = importlib.util.spec_from_file_location("cache_bust_server", SERVER_PATH)
cache_bust_server = importlib.util.module_from_spec(spec)
assert spec.loader is not None
spec.loader.exec_module(cache_bust_server)


class StaticServerSpaFallbackTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        (self.root / "index.html").write_text("<html>TasteCode</html>", encoding="utf-8")
        (self.root / "main.dart.js").write_text("console.log('ok')", encoding="utf-8")
        handler = functools.partial(
            cache_bust_server.TasteCodeStaticHandler,
            directory=str(self.root),
        )
        self.httpd = socketserver.ThreadingTCPServer(("127.0.0.1", 0), handler)
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()
        self.host, self.port = self.httpd.server_address

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=2)
        self.tmp.cleanup()

    def request(self, path, *, accept="text/html"):
        conn = http.client.HTTPConnection(self.host, self.port, timeout=5)
        conn.request("GET", path, headers={"Accept": accept})
        response = conn.getresponse()
        body = response.read().decode("utf-8", errors="replace")
        conn.close()
        return response.status, response.getheader("Content-Type"), body

    def test_extensionless_chat_route_falls_back_to_index(self):
        status, content_type, body = self.request("/chat/conversation-123")
        self.assertEqual(status, 200)
        self.assertIn("text/html", content_type)
        self.assertEqual(body, "<html>TasteCode</html>")

    def test_missing_asset_stays_404(self):
        status, _content_type, _body = self.request(
            "/main.missing.js",
            accept="application/javascript,*/*;q=0.8",
        )
        self.assertEqual(status, 404)

    def test_api_path_stays_404(self):
        status, _content_type, _body = self.request("/api/session")
        self.assertEqual(status, 404)

    def test_non_html_accept_stays_404(self):
        status, _content_type, _body = self.request(
            "/chat/conversation-123",
            accept="application/json",
        )
        self.assertEqual(status, 404)


class WebIndexRouteGuardTest(unittest.TestCase):
    def test_route_guard_runs_before_flutter_bootstrap(self):
        index = (ROOT / "clients" / "flutter" / "tastecode_ui" / "web" / "index.html").read_text(
            encoding="utf-8",
        )
        guard_position = index.find("history.replaceState")
        bootstrap_position = index.find("flutter_bootstrap.js")
        self.assertGreaterEqual(guard_position, 0)
        self.assertGreaterEqual(bootstrap_position, 0)
        self.assertLess(guard_position, bootstrap_position)
        self.assertIn("path !== '/' && !looksLikeFile && !isRuntimePath", index)


if __name__ == "__main__":
    unittest.main()
