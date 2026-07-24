#!/usr/bin/env python3
"""Hardened static file server for TasteCode web builds.

Serves an explicit web build directory with no directory listings, no dotfiles,
and no common source/config directories. Unknown extension cache behavior is kept
conservative so rebuilt Flutter assets do not get stuck in browser caches.
"""

from __future__ import annotations

import http.server
import os
import posixpath
import socketserver
import sys
import urllib.parse
from pathlib import Path

DENIED_SEGMENTS = {
    ".git",
    ".hg",
    ".svn",
    ".env",
    ".tastecode",
    ".dart_tool",
    ".flutter-plugins",
    ".flutter-plugins-dependencies",
    ".packages",
    ".metadata",
    ".idea",
    ".vscode",
    "android",
    "ios",
    "macos",
    "linux",
    "windows",
    "go",
    "clients",
    "scripts",
    "logs",
    "tmp",
    "secrets",
}

DENIED_SUFFIXES = (
    ".pem",
    ".key",
    ".crt",
    ".p12",
    ".pfx",
    ".sqlite",
    ".db",
    ".log",
)

ALLOWED_DOTFILES = {
    ".well-known",  # If a packaged web release intentionally includes it.
}


def normalize_request_path(raw_path: str) -> list[str] | None:
    parsed = urllib.parse.urlsplit(raw_path)
    decoded = urllib.parse.unquote(parsed.path)
    normalized = posixpath.normpath(decoded)
    if decoded.startswith("/") and not normalized.startswith("/"):
        normalized = "/" + normalized
    parts = [part for part in normalized.split("/") if part and part != "."]
    if any(part == ".." for part in parts):
        return None
    return parts


def denied_path(raw_path: str) -> bool:
    parts = normalize_request_path(raw_path)
    if parts is None:
        return True
    for part in parts:
        lower = part.lower()
        if lower in ALLOWED_DOTFILES:
            continue
        if lower in DENIED_SEGMENTS:
            return True
        if lower.startswith("."):
            return True
        if lower.endswith(DENIED_SUFFIXES):
            return True
    return False


class TasteCodeStaticHandler(http.server.SimpleHTTPRequestHandler):
    extensions_map = {
        **http.server.SimpleHTTPRequestHandler.extensions_map,
        ".js": "application/javascript",
        ".mjs": "application/javascript",
        ".wasm": "application/wasm",
        ".json": "application/json",
        ".svg": "image/svg+xml",
    }

    def end_headers(self) -> None:
        self.send_header("Cache-Control", "no-store, max-age=0")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("Referrer-Policy", "no-referrer")
        super().end_headers()

    def do_GET(self) -> None:  # noqa: N802 - stdlib handler API
        if denied_path(self.path):
            self.send_error(404)
            return
        if self._serve_spa_fallback_when_missing(head_only=False):
            return
        super().do_GET()

    def do_HEAD(self) -> None:  # noqa: N802 - stdlib handler API
        if denied_path(self.path):
            self.send_error(404)
            return
        if self._serve_spa_fallback_when_missing(head_only=True):
            return
        super().do_HEAD()

    def _serve_spa_fallback_when_missing(self, *, head_only: bool) -> bool:
        """Serve Flutter's index.html for safe client-side app routes.

        The TasteCode web UI is a single-page Flutter app. Users can refresh a
        conversation URL (for example `/chat/...`) after the browser history has
        been updated by the client, but the static server has no real file at
        that path. Without an SPA fallback the refresh returns 404/blank white.

        Keep missing asset/API paths strict: only extensionless navigation-style
        requests that accept HTML fall back to index.html.
        """
        parsed = urllib.parse.urlsplit(self.path)
        request_path = parsed.path or "/"
        if request_path in ("/", ""):
            return False
        if request_path.startswith("/api/") or request_path.startswith("/assets/"):
            return False
        if posixpath.basename(request_path).count(".") > 0:
            return False
        accept = self.headers.get("Accept", "")
        if accept and "text/html" not in accept and "*/*" not in accept:
            return False
        candidate = Path(self.translate_path(self.path))
        if candidate.exists():
            return False
        index = Path(self.directory).resolve() / "index.html"  # type: ignore[attr-defined]
        if not index.is_file():
            return False
        self.send_response(200)
        self.send_header("Content-Type", "text/html; charset=utf-8")
        self.send_header("Content-Length", str(index.stat().st_size))
        self.end_headers()
        if not head_only:
            with index.open("rb") as source:
                self.copyfile(source, self.wfile)
        return True

    def list_directory(self, path: str):  # type: ignore[override]
        self.send_error(404)
        return None

    def translate_path(self, path: str) -> str:
        # Keep stdlib path resolution but force it under the configured root.
        translated = Path(super().translate_path(path)).resolve()
        root = Path(self.directory).resolve()  # type: ignore[attr-defined]
        try:
            translated.relative_to(root)
        except ValueError:
            return str(root / "__blocked__")
        return str(translated)


def main(argv: list[str]) -> int:
    if len(argv) != 4:
        print("usage: cache-bust-server.py HOST PORT ROOT", file=sys.stderr)
        return 2
    host = argv[1]
    port = int(argv[2])
    root = Path(argv[3]).resolve()
    if not root.is_dir():
        print(f"error: static root is not a directory: {root}", file=sys.stderr)
        return 1
    if not (root / "index.html").is_file():
        print(f"warning: index.html not found in static root: {root}", file=sys.stderr)

    handler = lambda *args, **kwargs: TasteCodeStaticHandler(*args, directory=str(root), **kwargs)
    with socketserver.ThreadingTCPServer((host, port), handler) as httpd:
        httpd.allow_reuse_address = True
        print(f"Serving {root} at http://{host}:{port}", flush=True)
        httpd.serve_forever()
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv))
