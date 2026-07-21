#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path


def request(method: str, url: str, *, headers: dict[str, str] | None = None, body: bytes | None = None) -> tuple[int, dict[str, str], bytes]:
    req = urllib.request.Request(url, data=body, headers=headers or {}, method=method)
    try:
        with urllib.request.urlopen(req, timeout=60) as res:
            return res.status, {k.lower(): v for k, v in res.headers.items()}, res.read()
    except urllib.error.HTTPError as exc:
        return exc.code, {k.lower(): v for k, v in exc.headers.items()}, exc.read()


def multipart(fields: dict[str, str], file_path: Path, field_name: str = "file") -> tuple[bytes, str]:
    boundary = "----tastecode-transcriber-live-test"
    chunks: list[bytes] = []
    for name, value in fields.items():
        chunks.append(f"--{boundary}\r\n".encode())
        chunks.append(f'Content-Disposition: form-data; name="{name}"\r\n\r\n{value}\r\n'.encode())
    chunks.append(f"--{boundary}\r\n".encode())
    chunks.append(
        f'Content-Disposition: form-data; name="{field_name}"; filename="{file_path.name}"\r\n'
        f"Content-Type: audio/wav\r\n\r\n".encode()
    )
    chunks.append(file_path.read_bytes())
    chunks.append(f"\r\n--{boundary}--\r\n".encode())
    return b"".join(chunks), f"multipart/form-data; boundary={boundary}"


def main() -> int:
    parser = argparse.ArgumentParser(description="Live integration check for the Vietnamese transcriber service.")
    parser.add_argument("--base-url", default="https://speaker.autobytaste.uk", help="Transcriber service base URL")
    parser.add_argument("--audio", type=Path, help="Optional real audio file to upload for transcription")
    parser.add_argument("--token", default="", help="Optional bearer token")
    parser.add_argument("--origin", default="https://codes.autobytaste.uk", help="Browser Origin to verify CORS")
    args = parser.parse_args()

    base = args.base_url.rstrip("/")
    print(f"checking health: {base}/health")
    status, headers, body = request("GET", f"{base}/health")
    print(f"health status={status}")
    if status != 200:
        print(body.decode(errors="replace"), file=sys.stderr)
        return 1
    health = json.loads(body)
    print(json.dumps(health, indent=2, ensure_ascii=False))

    print("checking browser CORS preflight")
    status, headers, body = request(
        "OPTIONS",
        f"{base}/v1/audio/conversation/transcriptions",
        headers={
            "Origin": args.origin,
            "Access-Control-Request-Method": "POST",
            "Access-Control-Request-Headers": "content-type,authorization",
        },
    )
    print(f"cors status={status} allow-origin={headers.get('access-control-allow-origin')}")
    if status != 200 or headers.get("access-control-allow-origin") != args.origin:
        print("CORS preflight failed", file=sys.stderr)
        print(body.decode(errors="replace"), file=sys.stderr)
        return 1

    if args.audio:
        print(f"uploading audio: {args.audio}")
        body, content_type = multipart({"target_speakers": "2", "response_format": "json"}, args.audio)
        req_headers = {"Content-Type": content_type}
        if args.token:
            req_headers["Authorization"] = f"Bearer {args.token}"
        status, headers, raw = request("POST", f"{base}/v1/audio/conversation/transcriptions", headers=req_headers, body=body)
        print(f"transcribe status={status}")
        if status != 200:
            print(raw.decode(errors="replace"), file=sys.stderr)
            return 1
        data = json.loads(raw)
        print(json.dumps({
            "ok": data.get("ok"),
            "speaker_count": data.get("speaker_count"),
            "segments": data.get("segments", [])[:3],
            "text_preview": (data.get("text") or "")[:500],
        }, indent=2, ensure_ascii=False))
        if not data.get("segments"):
            print("Transcription returned no segments", file=sys.stderr)
            return 1
    else:
        print("no --audio supplied; skipped real transcription upload")

    print("live integration check passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
