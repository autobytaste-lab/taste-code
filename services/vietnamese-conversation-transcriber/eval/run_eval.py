#!/usr/bin/env python3
"""Evaluate speaker classification accuracy for Vietnamese conversation transcripts.

Input formats:
  1) Combined case JSON with keys: {"gold": [...], "predicted": [...]}.
  2) Service response JSON with "segments" plus a sibling/explicit gold file via --gold.

Segments need at least: start, end, speaker. Text is optional for this evaluator.
The script computes turn-level exact-speaker accuracy and time-weighted speaker
accuracy after mapping predicted speaker labels to gold labels by maximum overlap.
"""
from __future__ import annotations

import argparse
import json
from dataclasses import dataclass
from pathlib import Path
from typing import Any


@dataclass(frozen=True)
class Span:
    start: float
    end: float
    speaker: str

    @property
    def duration(self) -> float:
        return max(0.0, self.end - self.start)


def _segments(payload: Any, key: str | None = None) -> list[Span]:
    if key is not None:
        payload = payload.get(key, [])
    elif isinstance(payload, dict) and "segments" in payload:
        payload = payload["segments"]
    spans: list[Span] = []
    for item in payload or []:
        try:
            start = float(item["start"])
            end = float(item["end"])
            speaker = str(item["speaker"])
        except Exception as exc:  # noqa: BLE001 - report bad fixtures clearly
            raise SystemExit(f"Invalid segment {item!r}: {exc}") from exc
        if end > start:
            spans.append(Span(start, end, speaker))
    return sorted(spans, key=lambda s: (s.start, s.end, s.speaker))


def _overlap(a: Span, b: Span) -> float:
    return max(0.0, min(a.end, b.end) - max(a.start, b.start))


def _speaker_mapping(gold: list[Span], predicted: list[Span]) -> dict[str, str]:
    scores: dict[tuple[str, str], float] = {}
    for p in predicted:
        for g in gold:
            ov = _overlap(p, g)
            if ov > 0:
                scores[(p.speaker, g.speaker)] = scores.get((p.speaker, g.speaker), 0.0) + ov
    mapping: dict[str, str] = {}
    used_gold: set[str] = set()
    for (pred_spk, gold_spk), _score in sorted(scores.items(), key=lambda kv: kv[1], reverse=True):
        if pred_spk not in mapping and gold_spk not in used_gold:
            mapping[pred_spk] = gold_spk
            used_gold.add(gold_spk)
    return mapping


def evaluate(gold: list[Span], predicted: list[Span]) -> dict[str, Any]:
    mapping = _speaker_mapping(gold, predicted)
    gold_total = sum(s.duration for s in gold)
    pred_total = sum(s.duration for s in predicted)
    correct_time = 0.0
    confusion_time = 0.0
    missed_time = 0.0

    for g in gold:
        covered = 0.0
        for p in predicted:
            ov = _overlap(g, p)
            if ov <= 0:
                continue
            covered += ov
            mapped = mapping.get(p.speaker, p.speaker)
            if mapped == g.speaker:
                correct_time += ov
            else:
                confusion_time += ov
        missed_time += max(0.0, g.duration - covered)

    exact_turns = 0
    for g in gold:
        overlaps = [(p, _overlap(g, p)) for p in predicted]
        overlaps = [(p, ov) for p, ov in overlaps if ov > 0]
        if not overlaps:
            continue
        best, ov = max(overlaps, key=lambda item: item[1])
        if ov / g.duration >= 0.50 and mapping.get(best.speaker, best.speaker) == g.speaker:
            exact_turns += 1

    return {
        "gold_segments": len(gold),
        "predicted_segments": len(predicted),
        "gold_speakers": sorted({s.speaker for s in gold}),
        "predicted_speakers": sorted({s.speaker for s in predicted}),
        "speaker_mapping": mapping,
        "speaker_time_accuracy": correct_time / gold_total if gold_total else 0.0,
        "speaker_turn_accuracy": exact_turns / len(gold) if gold else 0.0,
        "speaker_confusion_rate": confusion_time / gold_total if gold_total else 0.0,
        "missed_speech_rate": missed_time / gold_total if gold_total else 0.0,
        "predicted_speech_seconds": pred_total,
        "gold_speech_seconds": gold_total,
        "passes_99pct_speaker_time": (correct_time / gold_total) >= 0.99 if gold_total else False,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("predicted", type=Path, help="Predicted/service JSON, or combined JSON with gold+predicted")
    parser.add_argument("--gold", type=Path, help="Gold JSON with segments, or list of gold segments")
    parser.add_argument("--pretty", action="store_true", help="Pretty-print JSON output")
    args = parser.parse_args()

    pred_payload = json.loads(args.predicted.read_text())
    if args.gold:
        gold_payload = json.loads(args.gold.read_text())
        gold = _segments(gold_payload)
        predicted = _segments(pred_payload)
    else:
        if not isinstance(pred_payload, dict) or "gold" not in pred_payload or "predicted" not in pred_payload:
            raise SystemExit("Provide --gold or a combined JSON file with gold and predicted keys")
        gold = _segments(pred_payload, "gold")
        predicted = _segments(pred_payload, "predicted")
    result = evaluate(gold, predicted)
    print(json.dumps(result, ensure_ascii=False, indent=2 if args.pretty else None))


if __name__ == "__main__":
    main()
