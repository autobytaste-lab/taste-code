# SPDX-License-Identifier: Apache-2.0
"""Runtime control guard for runaway model thinking loops."""

from __future__ import annotations

import re
from dataclasses import dataclass, field


@dataclass
class ThinkingLoopGuard:
    """Detect runaway model reasoning loops during streaming generation.

    This is deliberately runtime control, not display parsing. Some thinking
    models keep emitting private reasoning forever (or repeat the same phrase)
    instead of closing their reasoning block and answering. Once there is enough
    evidence, TasteCode can stop streaming hidden reasoning and return control
    before the model exhausts ``max_tokens``.
    """

    max_reasoning_chars: int = 12000
    min_chars_before_repeat_check: int = 600
    repeated_ngram_limit: int = 16
    repeated_line_limit: int = 8
    recent_window: int = 2400
    _reasoning_chars: int = 0
    _recent_reasoning: str = ""
    _ngram_counts: dict[str, int] = field(default_factory=dict)
    triggered: bool = False
    reason: str | None = None

    def observe(self, reasoning: str | None, content: str | None) -> str | None:
        """Return a guard reason when reasoning appears stuck in a loop."""
        if self.triggered or not reasoning:
            return self.reason if self.triggered else None

        if content:
            # The model has reached answer/content; stop treating this turn as
            # a pure thinking-loop candidate.
            return None

        self._reasoning_chars += len(reasoning)
        self._recent_reasoning = (self._recent_reasoning + reasoning)[
            -self.recent_window :
        ]

        if self._reasoning_chars >= self.max_reasoning_chars:
            return self._trigger("reasoning_token_budget_exceeded")

        normalized = self._normalize(reasoning)
        words = normalized.split()
        for idx in range(0, max(0, len(words) - 7)):
            ngram = " ".join(words[idx : idx + 8])
            if len(ngram) < 32:
                continue
            count = self._ngram_counts.get(ngram, 0) + 1
            self._ngram_counts[ngram] = count
            if (
                self._reasoning_chars >= self.min_chars_before_repeat_check
                and count >= self.repeated_ngram_limit
            ):
                return self._trigger("repeated_reasoning_loop")

        if self._reasoning_chars >= self.min_chars_before_repeat_check:
            lines = [
                line.strip().lower()
                for line in self._recent_reasoning.splitlines()
                if len(line.strip()) >= 24
            ]
            if lines:
                counts: dict[str, int] = {}
                for line in lines:
                    counts[line] = counts.get(line, 0) + 1
                    if counts[line] >= self.repeated_line_limit:
                        return self._trigger("repeated_reasoning_line_loop")

        return None

    def _trigger(self, reason: str) -> str:
        self.triggered = True
        self.reason = reason
        return reason

    @staticmethod
    def _normalize(text: str) -> str:
        return re.sub(r"\s+", " ", text.lower()).strip()


THINKING_LOOP_CONTROL_MESSAGE = (
    "\n\n[TasteCode stopped a repeated model thinking loop and is returning control. "
    "Please continue with the answer or take the next actionable step.]"
)
