#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("superpower.py")


def run_tool(payload: dict) -> dict:
    proc = subprocess.run(
        [sys.executable, str(TOOL)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


class SuperpowerTransformerWorkflowTest(unittest.TestCase):
    def test_transformer_workflow_payload(self) -> None:
        result = run_tool({"action": "transformer", "args": "build pairing recovery"})
        self.assertTrue(result["ok"])
        workflow = result["workflow"]
        self.assertEqual(workflow["type"], "superpower_transformer")
        self.assertEqual(workflow["mode"], "transformer")
        self.assertEqual(workflow["requirement"], "build pairing recovery")
        self.assertTrue(workflow["auto_clear_spec_gate"])
        self.assertIn("brainstorming", workflow["skills"])
        self.assertIn("writing-plans", workflow["skills"])
        self.assertFalse(workflow["policy"]["use_gsd"])
        self.assertFalse(workflow["policy"]["ask_user_for_final_spec_review"])
        self.assertTrue(workflow["policy"]["ask_user_for_blockers_only"])
        self.assertTrue(workflow["policy"]["verification_required"])
        self.assertIn("Do not use GSD", workflow["prompt"])
        self.assertIn("build pairing recovery", workflow["prompt"])

    def test_transformer_aliases_match_mode_and_policy(self) -> None:
        for action in ("transform", "auto"):
            with self.subTest(action=action):
                workflow = run_tool({"action": action, "args": "fix flaky login"})["workflow"]
                self.assertEqual(workflow["type"], "superpower_transformer")
                self.assertEqual(workflow["mode"], "transformer")
                self.assertEqual(workflow["requirement"], "fix flaky login")
                self.assertFalse(workflow["policy"]["use_gsd"])
                self.assertTrue(workflow["policy"]["verification_required"])

    def test_missing_requirement_stays_safe(self) -> None:
        workflow = run_tool({"action": "transformer"})["workflow"]
        self.assertEqual(workflow["type"], "superpower_transformer")
        self.assertEqual(workflow["mode"], "transformer")
        self.assertEqual(workflow["requirement"], "")
        self.assertIn("[missing requirement]", workflow["prompt"])
        self.assertIn("Ask the user only for clarification blockers", workflow["prompt"])


if __name__ == "__main__":
    unittest.main()
