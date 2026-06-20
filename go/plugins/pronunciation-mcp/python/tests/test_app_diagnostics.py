"""Tests for diagnostics, health, and readiness endpoints."""

from __future__ import annotations

import importlib

from fastapi.responses import JSONResponse

from pronunciation_api.health import health, ready, public_health_payload, diagnostic_health_payload
from pronunciation_api.transcription_service import DIAGNOSTICS_ENABLED, _asr


def test_health_is_redacted_by_default(monkeypatch):
    monkeypatch.setattr("pronunciation_api.health.DIAGNOSTICS_ENABLED", False)
    payload = public_health_payload()
    assert payload["ok"] is True
    assert "model_dir" not in payload
    assert "api_source_file" not in payload
    assert payload["diagnostics"] is False


def test_health_diagnostics_opt_in(monkeypatch):
    monkeypatch.setattr("pronunciation_api.health.DIAGNOSTICS_ENABLED", True)
    monkeypatch.setattr("pronunciation_api.transcription_service.DIAGNOSTICS_ENABLED", True)
    payload = diagnostic_health_payload()
    assert payload["ok"] is True
    assert "model_dir" in payload
    assert "api_source_file" in payload


def test_ready_can_require_loaded_model(monkeypatch):
    monkeypatch.setattr("pronunciation_api.health.READY_REQUIRES_MODEL", True)
    monkeypatch.setattr("pronunciation_api.health._asr", None)
    response = ready()
    assert response.status_code == 503
