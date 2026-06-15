from __future__ import annotations

import json
import os
import re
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


class LearningChatClient:
    def __init__(self, *, base_url: str | None = None, model: str | None = None, timeout_seconds: float | None = None) -> None:
        self.base_url = (base_url or env_str("LEARNING_CHAT_BASE_URL", DEFAULT_CHAT_BASE_URL)).rstrip("/")
        self.model = model or env_str("LEARNING_CHAT_MODEL", DEFAULT_LLM_MODEL_ID)
        self.timeout_seconds = timeout_seconds or env_float("LEARNING_HTTP_TIMEOUT_SECONDS", float(DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS))

    def _post_chat(self, payload: dict[str, Any]) -> httpx.Response:
        response = httpx.post(f"{self.base_url}/v1/chat/completions", json=payload, timeout=self.timeout_seconds)
        if response.status_code == 400 and payload.get("response_format"):
            fallback_payload = dict(payload)
            fallback_payload.pop("response_format", None)
            response = httpx.post(f"{self.base_url}/v1/chat/completions", json=fallback_payload, timeout=self.timeout_seconds)
        response.raise_for_status()
        return response

    def score(self, messages: list[dict[str, str]]) -> dict[str, Any]:
        payload = {"model": self.model, "messages": messages, "temperature": 0, "response_format": {"type": "json_schema", "json_schema": {"name": "learning_score", "schema": {"type": "object"}}}}
        try:
            response = self._post_chat(payload)
        except httpx.HTTPError as exc:
            raise LearningAPIError("chat_unavailable", "The local chat endpoint is not available.", status_code=503, details={"error": str(exc)}) from exc
        data = response.json()
        message = data.get("choices", [{}])[0].get("message", {})
        content = message.get("content") or message.get("reasoning_content", "")
        try:
            return parse_scoring_json(str(content))
        except LearningAPIError:
            repair_messages = messages + [{"role": "user", "content": f"Repair this into valid JSON only: {content}"}]
            repair_payload = {"model": self.model, "messages": repair_messages, "temperature": 0, "response_format": {"type": "json_schema", "json_schema": {"name": "learning_score_repair", "schema": {"type": "object"}}}}
            try:
                repair_response = self._post_chat(repair_payload)
            except httpx.HTTPError as exc:
                raise LearningAPIError("chat_unavailable", "The local chat endpoint is not available.", status_code=503, details={"error": str(exc)}) from exc
            repair_data = repair_response.json()
            repair_content = repair_data.get("choices", [{}])[0].get("message", {}).get("content", "")
            return parse_scoring_json(str(repair_content))
