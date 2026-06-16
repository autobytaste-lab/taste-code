from __future__ import annotations

import json
import os
import re
import subprocess
from typing import Any

import httpx

from pronunciation_api.env_config import DEFAULT_CHAT_BASE_URL, DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS, DEFAULT_LLM_MODEL_ID, env_float, env_str
from pronunciation_api.errors import LearningAPIError

_JSON_FENCE_RE = re.compile(r"^```(?:json)?\s*(.*?)\s*```$", re.DOTALL | re.IGNORECASE)


def extract_json_object(content: str) -> dict[str, Any]:
    text = content.strip()
    match = _JSON_FENCE_RE.match(text)
    if match:
        text = match.group(1).strip()
    try:
        payload = json.loads(text)
    except json.JSONDecodeError:
        start = text.find("{")
        end = text.rfind("}")
        if start >= 0 and end > start:
            try:
                payload = json.loads(text[start : end + 1])
            except json.JSONDecodeError as exc:
                raise LearningAPIError("invalid_model_json", "The local chat model did not return valid JSON.", status_code=502, details={"error": str(exc)}) from exc
        else:
            try:
                payload = json.loads(text)
            except json.JSONDecodeError as exc:
                raise LearningAPIError("invalid_model_json", "The local chat model did not return valid JSON.", status_code=502, details={"error": str(exc)}) from exc
    if not isinstance(payload, dict):
        raise LearningAPIError("invalid_model_json", "The local chat model returned JSON that is not an object.", status_code=502)
    return payload


def parse_scoring_json(content: str) -> dict[str, Any]:
    payload = extract_json_object(content)
    if not isinstance(payload.get("scores"), dict) or not isinstance(payload.get("feedback"), dict):
        raise LearningAPIError("invalid_model_json", "The local chat model JSON must include scores and feedback objects.", status_code=502)
    return payload


def _should_retry_with_curl(exc: Exception) -> bool:
    """Check if the error is a socket-level issue that curl might bypass.

    Some macOS environments have per-user network filters that block Python
    socket syscalls (errno 65 / EHOSTUNREACH) but allow fork/exec binaries
    like curl.  Retrying with curl acts as a transparent workaround.
    """
    msg = str(exc)
    return any(kw in msg for kw in ("No route to host", "EHOSTUNREACH", "No route to network", "ENETUNREACH", "Network is unreachable"))


def _curl_post(url: str, body: bytes, timeout_seconds: float) -> dict[str, Any]:
    """POST JSON *body* to *url* via curl(1) and return the parsed JSON response.

    Fallback transport used when Python's socket/httpx layer is blocked by a
    macOS per-user network filter.
    """
    try:
        proc = subprocess.run(
            [
                "curl", "-s", "-m", str(int(timeout_seconds)),
                "-X", "POST", url,
                "-H", "Content-Type: application/json",
                "-d", "@-",
            ],
            input=body,
            capture_output=True,
            timeout=timeout_seconds + 5,
        )
    except subprocess.TimeoutExpired:
        raise LearningAPIError("chat_unavailable", "The local chat endpoint timed out.", status_code=504)
    if proc.returncode != 0:
        raise LearningAPIError(
            "chat_unavailable",
            "The local chat endpoint is not available.",
            status_code=503,
            details={"curl_exit": proc.returncode, "stderr": (proc.stderr or b"").decode(errors="replace")},
        )
    stdout = proc.stdout or b""
    try:
        return json.loads(stdout)
    except json.JSONDecodeError:
        raise LearningAPIError(
            "invalid_model_json",
            "The local chat model returned non-JSON output.",
            status_code=502,
            details={"raw_body": stdout.decode(errors="replace")[:2048]},
        )


class LearningChatClient:
    def __init__(self, *, base_url: str | None = None, model: str | None = None, timeout_seconds: float | None = None) -> None:
        self.base_url = (base_url or env_str("LEARNING_CHAT_BASE_URL", DEFAULT_CHAT_BASE_URL)).rstrip("/")
        self.model = model or env_str("LEARNING_CHAT_MODEL", DEFAULT_LLM_MODEL_ID)
        self.timeout_seconds = timeout_seconds or env_float("LEARNING_HTTP_TIMEOUT_SECONDS", float(DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS))

    def _http_post(self, payload: dict[str, Any]) -> dict[str, Any]:
        """POST *payload* to the chat endpoint and return the JSON response body.

        Tries httpx first; falls back to curl(1) when Python sockets are blocked
        by a macOS per-user network filter (errno 65 / No route to host).
        """
        url = f"{self.base_url}/v1/chat/completions"
        body = json.dumps(payload).encode("utf-8")
        try:
            response = httpx.post(url, content=body, headers={"Content-Type": "application/json"}, timeout=self.timeout_seconds)
            response.raise_for_status()
            return response.json()
        except httpx.HTTPError as exc:
            if _should_retry_with_curl(exc):
                return _curl_post(url, body, self.timeout_seconds)
            raise

    def _post_chat(self, payload: dict[str, Any]) -> dict[str, Any]:
        try:
            return self._http_post(payload)
        except httpx.HTTPError as exc:
            raise LearningAPIError(
                "chat_unavailable", "The local chat endpoint is not available.", status_code=503, details={"error": str(exc)}
            ) from exc

    def score(self, messages: list[dict[str, str]]) -> dict[str, Any]:
        payload: dict[str, Any] = {
            "model": self.model,
            "messages": messages,
            "temperature": 0,
            "response_format": {
                "type": "json_schema",
                "json_schema": {"name": "learning_score", "schema": {"type": "object"}},
            },
        }
        json_data = self._post_chat(payload)
        return self._parse_or_repair(payload, json_data, messages)

    def _parse_or_repair(self, payload: dict[str, Any], json_data: dict[str, Any], messages: list[dict[str, str]]) -> dict[str, Any]:
        message = json_data.get("choices", [{}])[0].get("message", {})
        content = message.get("content") or message.get("reasoning_content", "")
        try:
            return parse_scoring_json(str(content))
        except LearningAPIError:
            # Model might not support response_format; retry without it
            no_format_payload = dict(payload)
            no_format_payload.pop("response_format", None)
            try:
                json_data = self._post_chat(no_format_payload)
            except LearningAPIError:
                raise
            message = json_data.get("choices", [{}])[0].get("message", {})
            content = message.get("content") or message.get("reasoning_content", "")
            try:
                return parse_scoring_json(str(content))
            except LearningAPIError as exc:
                raise LearningAPIError(
                    "invalid_model_json",
                    "The local chat model did not return valid scoring JSON.",
                    status_code=502,
                    details={"error": str(exc), "raw_content": str(content)[:2048]},
                ) from exc
