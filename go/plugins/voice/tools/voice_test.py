#!/usr/bin/env python3
"""Offline smoke tests for the bundled voice transcription helpers.

These tests intentionally avoid model downloads, internet access, and real media
processing. They exercise pure formatting helpers plus dry-run/planning paths by
invoking voice.py with temporary workspaces and tiny placeholder media files.
"""

from __future__ import annotations

import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


VOICE_PY = Path(__file__).with_name("voice.py")


def load_voice_module():
    spec = importlib.util.spec_from_file_location("tastecode_voice_tool", VOICE_PY)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"unable to load {VOICE_PY}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


voice = load_voice_module()


class VoiceTranscriptionOfflineTests(unittest.TestCase):
    def run_voice(self, payload: dict, workspace: Path, *, env: dict | None = None) -> tuple[int, dict, str]:
        merged_env = os.environ.copy()
        merged_env.update({
            "TASTECODE_PLUGIN_ROOT": str(VOICE_PY.parents[1]),
            "TASTECODE_WORKSPACE": str(workspace),
            "TASTECODE_CWD": str(workspace),
        })
        if env:
            merged_env.update(env)
        proc = subprocess.run(
            [sys.executable, str(VOICE_PY)],
            input=json.dumps(payload),
            text=True,
            capture_output=True,
            cwd=str(workspace),
            env=merged_env,
            timeout=10,
        )
        decoded = json.loads(proc.stdout) if proc.stdout.strip() else {}
        return proc.returncode, decoded, proc.stderr

    def test_segments_to_srt_and_vtt_are_deterministic(self):
        segments = [
            {"start": 0, "end": 1.25, "text": " Hello   world "},
            {"start": 61.5, "end": 62.75, "text": "second line"},
        ]

        self.assertEqual(
            voice.segments_to_srt(segments),
            "1\n"
            "00:00:00,000 --> 00:00:01,250\n"
            "Hello world\n\n"
            "2\n"
            "00:01:01,500 --> 00:01:02,750\n"
            "second line\n",
        )
        self.assertEqual(
            voice.segments_to_vtt(segments),
            "WEBVTT\n\n"
            "00:00:00.000 --> 00:00:01.250\n"
            "Hello world\n\n"
            "00:01:01.500 --> 00:01:02.750\n"
            "second line\n",
        )

    def test_write_text_format_selects_json_srt_vtt_and_txt(self):
        segments = [{"start": 2, "end": 3.5, "text": "caption"}]
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            json_path = root / "out.json"
            srt_path = root / "out.srt"
            vtt_path = root / "out.vtt"
            txt_path = root / "out.unknown"

            voice.write_text_format(json_path, "plain text", "", segments)
            voice.write_text_format(srt_path, "plain text", "", segments)
            voice.write_text_format(vtt_path, "plain text", "", segments)
            voice.write_text_format(txt_path, "plain text", "", segments)

            self.assertEqual(json.loads(json_path.read_text())["segments"], segments)
            self.assertIn("00:00:02,000 --> 00:00:03,500", srt_path.read_text())
            self.assertTrue(vtt_path.read_text().startswith("WEBVTT\n\n"))
            self.assertEqual(txt_path.read_text(), "plain text")

    def test_stt_dry_run_plans_output_format_without_models(self):
        with tempfile.TemporaryDirectory() as tmp:
            workspace = Path(tmp)
            media = workspace / "clip.wav"
            media.write_bytes(b"placeholder audio bytes")

            code, payload, stderr = self.run_voice(
                {
                    "action": "transcribe",
                    "input_path": "clip.wav",
                    "format": "vtt",
                    "dry_run": True,
                    "workspace": str(workspace),
                },
                workspace,
            )

            self.assertEqual(code, 0, stderr)
            self.assertTrue(payload["ok"])
            self.assertEqual(payload["action"], "speech-to-text")
            self.assertEqual(payload["mode"], "planned")
            self.assertTrue(payload["output_path"].endswith("clip.vtt"))
            self.assertIn("dry_run", payload["reason"])
            self.assertTrue(Path(payload["session"]["plan"]).is_file())

    def test_status_reports_missing_command_dependencies_without_installing(self):
        with tempfile.TemporaryDirectory() as tmp:
            workspace = Path(tmp)
            empty_path = workspace / "empty-bin"
            empty_path.mkdir()

            code, payload, stderr = self.run_voice(
                {"action": "doctor", "workspace": str(workspace)},
                workspace,
                env={"PATH": str(empty_path)},
            )

            self.assertEqual(code, 0, stderr)
            self.assertTrue(payload["ok"])
            self.assertEqual(payload["action"], "status")
            ffmpeg = payload["dependencies"]["ffmpeg"]
            self.assertFalse(ffmpeg["available"])
            self.assertIn("Install ffmpeg", ffmpeg["install"])

    def test_media_validation_and_extract_audio_planning_are_offline(self):
        with tempfile.TemporaryDirectory() as tmp:
            workspace = Path(tmp)
            media = workspace / "video.mp4"
            media.write_bytes(b"not real video; dry-run should only plan")

            code, payload, stderr = self.run_voice(
                {
                    "action": "extract_audio",
                    "input_path": "video.mp4",
                    "format": "mp3",
                    "dry_run": True,
                    "workspace": str(workspace),
                },
                workspace,
            )
            self.assertEqual(code, 0, stderr)
            self.assertTrue(payload["ok"])
            self.assertEqual(payload["action"], "extract-audio")
            self.assertEqual(payload["mode"], "planned")
            self.assertTrue(payload["output_path"].endswith("video-audio.mp3"))

            bad_code, bad_payload, _ = self.run_voice(
                {
                    "action": "extract_audio",
                    "input_path": "video.mp4",
                    "format": "flac",
                    "dry_run": True,
                    "workspace": str(workspace),
                },
                workspace,
            )
            self.assertNotEqual(bad_code, 0)
            self.assertFalse(bad_payload["ok"])
            self.assertIn("format for extract_audio", bad_payload["error"])

            missing_code, missing_payload, _ = self.run_voice(
                {
                    "action": "transcribe",
                    "input_path": "missing.wav",
                    "dry_run": True,
                    "workspace": str(workspace),
                },
                workspace,
            )
            self.assertNotEqual(missing_code, 0)
            self.assertFalse(missing_payload["ok"])
            self.assertIn("input_path does not exist", missing_payload["error"])


if __name__ == "__main__":
    unittest.main(verbosity=2)
