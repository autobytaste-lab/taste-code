from __future__ import annotations

from typing import Any


class LearningAPIError(Exception):
    def __init__(self, code: str, message: str, *, status_code: int = 400, details: dict[str, Any] | None = None) -> None:
        super().__init__(message)
        self.code = code
        self.message = message
        self.status_code = status_code
        self.details = details or {}


def error_payload(error: LearningAPIError) -> dict[str, Any]:
    return {"error": {"code": error.code, "message": error.message, "details": error.details}}
