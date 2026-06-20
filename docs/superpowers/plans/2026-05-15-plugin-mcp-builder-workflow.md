# Plugin MCP Builder Workflow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a repeatable AutoByTaste plugin workflow that accepts a repository URL, clones/analyzes it, generates a TasteCode Plugin MCP bundle when confidence is high, and writes layered acceptance reports.

**Architecture:** Add a focused Python builder module under the existing AutoByTaste plugin, then expose it through new `AutoByTaste` tool actions. Keep core MCP runtime unchanged. The builder owns repo cache management, analysis, generation, static/raw acceptance, run artifacts, and skill guidance updates.

**Tech Stack:** Python 3 standard library, unittest, JSON plugin manifests, existing TasteCode AutoByTaste plugin driver, existing plugin MCP manifest contracts.

---

## Scope Check

This plan implements the first tool/action version from the approved spec. It does not add Flutter UI, a background job queue, or direct generation into `go/plugins`. It writes generated bundles and run artifacts under `.tastecode/plugin-mcp-builder` by default. Runtime end-to-end acceptance is represented as a structured `skipped` layer in this first implementation because there is no stable test harness for launching the full TasteCode web runtime inside these unit tests.

## File Structure

- Create `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
  - Owns URL validation, cache path derivation, clone/update, analysis, generation, static acceptance, raw protocol acceptance, build orchestration, status listing, redaction, and JSON result shaping.
- Create `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
  - Unit and fixture-style tests for all builder behavior without network or live credentials.
- Modify `go/plugins/AutoByTaste/tools/AutoByTaste.py`
  - Delegates new actions to `plugin_mcp_builder.py` functions while preserving existing AutoByTaste skill behavior.
- Modify `go/plugins/AutoByTaste/plugin.json`
  - Adds builder actions to the `action` enum and documents new inputs: `repo_url`, `output_dir`, `run_id`, `analysis_path`, `plugin_path`, and `live`.
- Modify `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
  - Verifies manifest exposes implemented builder actions and the high-level build action returns structured JSON for a local fixture repo.
- Modify `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
  - Adds the approved real builder workflow, layered acceptance semantics, and report requirements.

---

### Task 1: Add Builder Action Contract to Manifest and Existing Tests

**Files:**
- Modify: `go/plugins/AutoByTaste/plugin.json`
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`

- [ ] **Step 1: Add failing manifest-action test**

Append this test method inside `AutoByTastePluginManifestTest` in `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`:

```python
    def test_manifest_exposes_plugin_mcp_builder_actions_and_inputs(self) -> None:
        manifest = json.loads(TOOL.parents[1].joinpath("plugin.json").read_text())
        schema = manifest["tools"][0]["inputSchema"]
        action_enum = schema["properties"]["action"]["enum"]
        for action in (
            "plugin_mcp_analyze_repo",
            "plugin_mcp_generate_bundle",
            "plugin_mcp_acceptance",
            "plugin_mcp_build",
            "plugin_mcp_status",
        ):
            with self.subTest(action=action):
                self.assertIn(action, action_enum)
        for property_name in (
            "repo_url",
            "output_dir",
            "run_id",
            "analysis_path",
            "plugin_path",
            "live",
        ):
            with self.subTest(property_name=property_name):
                self.assertIn(property_name, schema["properties"])
```

- [ ] **Step 2: Run the focused test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py AutoByTastePluginManifestTest.test_manifest_exposes_plugin_mcp_builder_actions_and_inputs
```

Expected: FAIL because the new builder actions and input properties are not in `plugin.json` yet.

- [ ] **Step 3: Add new action enum values and input properties to `plugin.json`**

In `go/plugins/AutoByTaste/plugin.json`, add these strings to `tools[0].inputSchema.properties.action.enum` after `status`:

```json
"plugin_mcp_analyze_repo",
"plugin_mcp_generate_bundle",
"plugin_mcp_acceptance",
"plugin_mcp_build",
"plugin_mcp_status"
```

Add these sibling properties under `tools[0].inputSchema.properties`:

```json
"repo_url": {
  "type": "string",
  "description": "Repository URL for Plugin MCP Builder actions. Supports GitHub HTTPS URLs in normal use and file:// fixture repositories in tests."
},
"output_dir": {
  "type": "string",
  "description": "Optional output directory for generated plugin bundles. Defaults under .tastecode/plugin-mcp-builder/generated in the workspace."
},
"run_id": {
  "type": "string",
  "description": "Optional existing Plugin MCP Builder run id for status or follow-up actions."
},
"analysis_path": {
  "type": "string",
  "description": "Optional path to an existing analysis.json artifact for generation."
},
"plugin_path": {
  "type": "string",
  "description": "Optional path to a generated or existing plugin bundle for acceptance checks."
},
"live": {
  "type": "boolean",
  "description": "When true, allow live raw protocol checks that start local commands when dependencies and secrets are available. Defaults to false."
}
```

- [ ] **Step 4: Run the focused test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py AutoByTastePluginManifestTest.test_manifest_exposes_plugin_mcp_builder_actions_and_inputs
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/plugin.json /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): declare plugin mcp builder actions"
```

---

### Task 2: Create Builder Module Skeleton with Status Action

**Files:**
- Create: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Create: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste.py`

- [ ] **Step 1: Write failing status tests**

Create `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py` with this content:

```python
#!/usr/bin/env python3
from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TOOLS = ROOT / "tools"
AutoByTaste = TOOLS / "AutoByTaste.py"

sys.path.insert(0, str(TOOLS))


def run_AutoByTaste(payload: dict, workspace: Path) -> dict:
    env = os.environ.copy()
    env["TASTECODE_WORKSPACE"] = str(workspace)
    env["TASTECODE_CWD"] = str(workspace)
    env["TASTECODE_PLUGIN_ROOT"] = str(ROOT)
    proc = subprocess.run(
        [sys.executable, str(AutoByTaste)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
        env=env,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


class PluginMcpBuilderStatusTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_status_returns_empty_runs_directory_shape(self) -> None:
        result = run_AutoByTaste({"action": "plugin_mcp_status"}, self.tmp)
        self.assertTrue(result["ok"])
        status = result["builder"]
        self.assertEqual(status["state"], "ready")
        self.assertEqual(status["runs"], [])
        self.assertTrue(status["root"].endswith(".tastecode/plugin-mcp-builder"))
        self.assertIn("actions", status)
        self.assertIn("plugin_mcp_build", status["actions"])


if __name__ == "__main__":
    unittest.main()
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderStatusTest.test_status_returns_empty_runs_directory_shape
```

Expected: FAIL with `unknown action: plugin_mcp_status`.

- [ ] **Step 3: Create minimal builder module**

Create `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py` with this content:

```python
#!/usr/bin/env python3
"""Plugin MCP Builder workflow for TasteCode AutoByTaste."""
from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Any

ACTIONS = [
    "plugin_mcp_analyze_repo",
    "plugin_mcp_generate_bundle",
    "plugin_mcp_acceptance",
    "plugin_mcp_build",
    "plugin_mcp_status",
]


def workspace() -> Path:
    return Path(os.environ.get("TASTECODE_WORKSPACE") or os.environ.get("TASTECODE_CWD") or os.getcwd()).resolve()


def builder_root() -> Path:
    return workspace() / ".tastecode" / "plugin-mcp-builder"


def ensure_dirs() -> None:
    root = builder_root()
    for child in ("runs", "repos", "generated"):
        (root / child).mkdir(parents=True, exist_ok=True)


def recent_runs() -> list[dict[str, Any]]:
    runs_dir = builder_root() / "runs"
    if not runs_dir.is_dir():
        return []
    result: list[dict[str, Any]] = []
    for path in sorted(runs_dir.iterdir(), key=lambda p: p.name, reverse=True):
        summary = path / "summary.json"
        if summary.is_file():
            try:
                result.append(json.loads(summary.read_text(encoding="utf-8")))
            except json.JSONDecodeError:
                result.append({"run_id": path.name, "state": "failed", "error": "invalid summary.json"})
    return result[:20]


def status(_: dict[str, Any]) -> dict[str, Any]:
    ensure_dirs()
    return {
        "state": "ready",
        "root": str(builder_root()),
        "runs": recent_runs(),
        "actions": ACTIONS,
    }


def handle(action: str, data: dict[str, Any]) -> dict[str, Any]:
    if action == "plugin_mcp_status":
        return {"builder": status(data)}
    raise ValueError(f"unknown Plugin MCP Builder action: {action}")
```

- [ ] **Step 4: Delegate builder actions from `AutoByTaste.py`**

In `go/plugins/AutoByTaste/tools/AutoByTaste.py`, add this import after the existing imports:

```python
import plugin_mcp_builder as pmb
```

Then add this branch in `main()` before the final `else`:

```python
    elif action in pmb.ACTIONS:
        ok(pmb.handle(action, data))
```

- [ ] **Step 5: Run the status test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderStatusTest.test_status_returns_empty_runs_directory_shape
```

Expected: PASS.

- [ ] **Step 6: Commit Task 2**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): add plugin mcp builder status"
```

---

### Task 3: Implement URL Validation and Read-Only Repo Cache

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`

- [ ] **Step 1: Add failing URL and clone tests**

Append these helpers and tests to `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`:

```python

def make_git_repo(root: Path, files: dict[str, str]) -> Path:
    repo = root / "source-repo"
    repo.mkdir()
    for relative, content in files.items():
        path = repo / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
    subprocess.run(["git", "init"], cwd=repo, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    subprocess.run(["git", "config", "user.email", "fixture@example.com"], cwd=repo, check=True)
    subprocess.run(["git", "config", "user.name", "Fixture"], cwd=repo, check=True)
    subprocess.run(["git", "add", "."], cwd=repo, check=True)
    subprocess.run(["git", "commit", "-m", "fixture"], cwd=repo, check=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    return repo


class PluginMcpBuilderRepoCacheTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_analyze_rejects_unsafe_repo_url(self) -> None:
        result = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": "../../etc/passwd"}, self.tmp)
        self.assertFalse(result["ok"])
        self.assertIn("unsupported repository URL", result["error"])

    def test_analyze_clones_file_repo_into_builder_cache(self) -> None:
        repo = make_git_repo(self.tmp, {"README.md": "# fixture\n"})
        result = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        clone_path = Path(analysis["clone_path"])
        self.assertTrue(clone_path.is_dir())
        self.assertIn(".tastecode/plugin-mcp-builder/repos", analysis["clone_path"])
        self.assertEqual(analysis["repo_url"], repo.as_uri())
        self.assertRegex(analysis["commit_sha"], r"^[0-9a-f]{40}$")
        self.assertTrue(Path(result["analysis_path"]).is_file())
```

- [ ] **Step 2: Run the new tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderRepoCacheTest
```

Expected: FAIL because `plugin_mcp_analyze_repo` is not implemented.

- [ ] **Step 3: Add URL validation, safe IDs, git clone, and analysis artifact skeleton**

Add these imports to `plugin_mcp_builder.py`:

```python
import hashlib
import re
import shutil
import subprocess
import time
from urllib.parse import urlparse
```

Add these functions before `status()`:

```python

def fail_result(message: str, **extra: Any) -> dict[str, Any]:
    return {"ok": False, "error": message, **extra}


def supported_repo_url(repo_url: str) -> bool:
    parsed = urlparse(repo_url)
    if parsed.scheme == "file":
        return bool(parsed.path)
    if parsed.scheme != "https":
        return False
    host = parsed.netloc.lower()
    return host in {"github.com", "www.github.com"} and parsed.path.count("/") >= 2


def safe_id(value: str) -> str:
    slug = re.sub(r"[^a-zA-Z0-9_.-]+", "-", value.strip().lower()).strip("-.")
    digest = hashlib.sha256(value.encode("utf-8")).hexdigest()[:12]
    if not slug:
        slug = "repo"
    return f"{slug[:48]}-{digest}"


def run_id_for(repo_url: str) -> str:
    return f"run-{int(time.time() * 1000)}-{hashlib.sha256(repo_url.encode('utf-8')).hexdigest()[:8]}"


def run_git(args: list[str], cwd: Path | None = None) -> str:
    proc = subprocess.run(["git", *args], cwd=cwd, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)
    if proc.returncode != 0:
        raise RuntimeError(proc.stderr.strip() or proc.stdout.strip() or "git command failed")
    return proc.stdout.strip()


def clone_or_update(repo_url: str) -> tuple[Path, str]:
    ensure_dirs()
    dest = builder_root() / "repos" / safe_id(repo_url)
    if dest.exists() and (dest / ".git").is_dir():
        run_git(["fetch", "--all", "--prune"], cwd=dest)
    elif dest.exists():
        shutil.rmtree(dest)
        run_git(["clone", "--", repo_url, str(dest)])
    else:
        run_git(["clone", "--", repo_url, str(dest)])
    commit_sha = run_git(["rev-parse", "HEAD"], cwd=dest)
    return dest, commit_sha


def write_json(path: Path, payload: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


def analyze_repo(data: dict[str, Any]) -> dict[str, Any]:
    repo_url = str(data.get("repo_url") or "").strip()
    if not supported_repo_url(repo_url):
        return fail_result("unsupported repository URL; use https://github.com/owner/repo or a file:// fixture repo")
    try:
        clone_path, commit_sha = clone_or_update(repo_url)
    except Exception as exc:
        return fail_result(f"clone failed: {exc}")
    run_id = str(data.get("run_id") or run_id_for(repo_url))
    run_dir = builder_root() / "runs" / run_id
    analysis = {
        "run_id": run_id,
        "repo_url": repo_url,
        "commit_sha": commit_sha,
        "clone_path": str(clone_path),
        "analysis_timestamp": int(time.time()),
        "strategy": "unsupported",
        "confidence": "low",
        "detected_runtime": "unknown",
        "evidence": [],
        "recommended_command": [],
        "required_secrets": [],
        "recommended_smoke_tests": [],
    }
    analysis_path = run_dir / "analysis.json"
    write_json(analysis_path, analysis)
    return {"analysis": analysis, "analysis_path": str(analysis_path), "run_id": run_id}
```

Update `handle()` so it supports analyze:

```python
    if action == "plugin_mcp_analyze_repo":
        result = analyze_repo(data)
        if result.get("ok") is False:
            return result
        return result
```

- [ ] **Step 4: Update `AutoByTaste.py` to preserve builder failure JSON**

Replace the builder branch added in Task 2 with:

```python
    elif action in pmb.ACTIONS:
        result = pmb.handle(action, data)
        if result.get("ok") is False:
            print(json.dumps(result, ensure_ascii=False, indent=2))
        else:
            ok(result)
```

- [ ] **Step 5: Run repo cache tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderRepoCacheTest
```

Expected: PASS.

- [ ] **Step 6: Commit Task 3**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): add plugin mcp repo cache"
```

---

### Task 4: Implement Repository Analyzer Classification

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`

- [ ] **Step 1: Add failing analyzer classification tests**

Append this test class to `plugin_mcp_builder_test.py`:

```python
class PluginMcpBuilderAnalyzerTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_detects_native_mcp_node_repo(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({
                "scripts": {"start": "node server.js"},
                "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"},
            }),
            "server.js": "import { Server } from '@modelcontextprotocol/sdk/server/index.js';\n// tools/list\n",
            "README.md": "Run with npm start. Tool: list_projects.\n",
        })
        result = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        self.assertEqual(analysis["strategy"], "native_mcp")
        self.assertEqual(analysis["confidence"], "high")
        self.assertEqual(analysis["detected_runtime"], "node")
        self.assertIn("node", analysis["recommended_command"])
        self.assertTrue(any(item["kind"] == "mcp_signal" for item in analysis["evidence"]))

    def test_detects_cli_wrapper_candidate(self) -> None:
        repo = make_git_repo(self.tmp, {
            "pyproject.toml": "[project]\nname='demo-cli'\n[project.scripts]\ndemo='demo:main'\n",
            "README.md": "Use the CLI with `demo list`. Requires DEMO_API_TOKEN.\n",
        })
        result = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        self.assertEqual(analysis["strategy"], "wrapper_candidate")
        self.assertEqual(analysis["confidence"], "high")
        self.assertEqual(analysis["detected_runtime"], "python")
        self.assertIn({"name": "DEMO_API_TOKEN", "prompt": "DEMO_API_TOKEN"}, analysis["required_secrets"])

    def test_unsupported_repo_keeps_low_confidence(self) -> None:
        repo = make_git_repo(self.tmp, {"README.md": "# notes only\n"})
        result = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        analysis = result["analysis"]
        self.assertEqual(analysis["strategy"], "unsupported")
        self.assertEqual(analysis["confidence"], "low")
        self.assertEqual(analysis["recommended_command"], [])
```

- [ ] **Step 2: Run analyzer tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderAnalyzerTest
```

Expected: FAIL because analyzer classification still returns unsupported for every repo.

- [ ] **Step 3: Add file scanning and classification helpers**

Add these functions to `plugin_mcp_builder.py` before `analyze_repo()`:

```python
TEXT_EXTENSIONS = {".md", ".txt", ".json", ".toml", ".py", ".js", ".ts", ".yaml", ".yml", ".env", ".example"}
SECRET_RE = re.compile(r"\b[A-Z][A-Z0-9_]*(?:TOKEN|KEY|SECRET|API_KEY)\b")


def read_limited(path: Path, limit: int = 12000) -> str:
    try:
        return path.read_text(encoding="utf-8", errors="replace")[:limit]
    except OSError:
        return ""


def iter_source_files(root: Path) -> list[Path]:
    result: list[Path] = []
    for path in root.rglob("*"):
        if ".git" in path.parts or path.is_dir():
            continue
        if path.name in {"package.json", "pyproject.toml", "go.mod", "Cargo.toml", "Dockerfile", "docker-compose.yml"} or path.suffix in TEXT_EXTENSIONS:
            result.append(path)
    return result[:300]


def evidence(path: Path, root: Path, kind: str, snippet: str) -> dict[str, str]:
    return {"kind": kind, "path": str(path.relative_to(root)), "snippet": snippet.strip()[:240]}


def detect_runtime(root: Path) -> str:
    if (root / "package.json").is_file():
        return "node"
    if (root / "pyproject.toml").is_file() or any(root.glob("*.py")):
        return "python"
    if (root / "go.mod").is_file():
        return "go"
    if (root / "Cargo.toml").is_file():
        return "rust"
    return "unknown"


def recommended_command_for(root: Path, runtime: str, native: bool) -> list[str]:
    if runtime == "node":
        package = root / "package.json"
        content = read_limited(package)
        if '"start"' in content:
            return ["npm", "start"]
        return ["node", "server.js"] if (root / "server.js").is_file() else ["npm", "run", "start"]
    if runtime == "python":
        if native:
            for candidate in ("server.py", "main.py", "mcp_server.py"):
                if (root / candidate).is_file():
                    return ["python3", candidate]
        return ["python3", "-m", "pip", "install", "-e", "."]
    if runtime == "go":
        return ["go", "run", "."]
    return []


def analyze_source_tree(root: Path) -> dict[str, Any]:
    runtime = detect_runtime(root)
    items: list[dict[str, str]] = []
    mcp_score = 0
    wrapper_score = 0
    secrets: dict[str, dict[str, str]] = {}
    for path in iter_source_files(root):
        text = read_limited(path)
        lower = text.lower()
        if any(token in lower for token in ("@modelcontextprotocol", "fastmcp", "tools/list", "mcp.server", "json-rpc")):
            mcp_score += 2
            items.append(evidence(path, root, "mcp_signal", text.splitlines()[0] if text.splitlines() else path.name))
        if any(token in lower for token in ("cli", "command line", "api", "endpoint", "http", "client")):
            wrapper_score += 1
            items.append(evidence(path, root, "wrapper_signal", text.splitlines()[0] if text.splitlines() else path.name))
        for match in SECRET_RE.findall(text):
            secrets[match] = {"name": match, "prompt": match}
    if mcp_score >= 2:
        strategy = "native_mcp"
        confidence = "high"
        command = recommended_command_for(root, runtime, native=True)
    elif wrapper_score >= 1 and runtime != "unknown":
        strategy = "wrapper_candidate"
        confidence = "high"
        command = recommended_command_for(root, runtime, native=False)
    else:
        strategy = "unsupported"
        confidence = "low"
        command = []
    smoke_tests = [{"name": "list-tools", "tool": "__list_tools", "input": {}}] if strategy == "native_mcp" else []
    return {
        "strategy": strategy,
        "confidence": confidence,
        "detected_runtime": runtime,
        "evidence": items[:40],
        "recommended_command": command,
        "required_secrets": sorted(secrets.values(), key=lambda item: item["name"]),
        "recommended_smoke_tests": smoke_tests,
    }
```

- [ ] **Step 4: Use analyzer output in `analyze_repo()`**

In `analyze_repo()`, replace the static unsupported fields in the `analysis` dict with analyzer output:

```python
    source_analysis = analyze_source_tree(clone_path)
    analysis = {
        "run_id": run_id,
        "repo_url": repo_url,
        "commit_sha": commit_sha,
        "clone_path": str(clone_path),
        "analysis_timestamp": int(time.time()),
        **source_analysis,
    }
```

- [ ] **Step 5: Run analyzer tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderAnalyzerTest
```

Expected: PASS.

- [ ] **Step 6: Commit Task 4**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): analyze plugin mcp repositories"
```

---

### Task 5: Generate Plugin Bundles from High-Confidence Analysis

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`

- [ ] **Step 1: Add failing generation tests**

Append this test class to `plugin_mcp_builder_test.py`:

```python
class PluginMcpBuilderGenerationTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_generate_bundle_from_native_mcp_analysis(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        analyzed = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        result = run_AutoByTaste({"action": "plugin_mcp_generate_bundle", "analysis_path": analyzed["analysis_path"]}, self.tmp)
        self.assertTrue(result["ok"])
        plugin_path = Path(result["plugin_path"])
        manifest = json.loads((plugin_path / "plugin.json").read_text())
        self.assertEqual(manifest["name"], "source-repo")
        self.assertTrue(manifest["defaultEnabled"])
        self.assertIn("source-repo-mcp", manifest["mcpServers"])
        server = manifest["mcpServers"]["source-repo-mcp"]
        self.assertEqual(server["transport"], "stdio")
        self.assertEqual(server["command"], "npm")
        self.assertEqual(server["args"], ["start"])
        self.assertEqual(server["smokeTests"][0]["tool"], "__list_tools")
        self.assertTrue((plugin_path / "tools" / "source_repo.py").is_file())

    def test_generate_rejects_low_confidence_analysis(self) -> None:
        repo = make_git_repo(self.tmp, {"README.md": "# notes only\n"})
        analyzed = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        result = run_AutoByTaste({"action": "plugin_mcp_generate_bundle", "analysis_path": analyzed["analysis_path"]}, self.tmp)
        self.assertFalse(result["ok"])
        self.assertIn("low confidence", result["error"])
```

- [ ] **Step 2: Run generation tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderGenerationTest
```

Expected: FAIL because `plugin_mcp_generate_bundle` is not implemented.

- [ ] **Step 3: Add generation helpers**

Add these functions to `plugin_mcp_builder.py` before `handle()`:

```python

def plugin_name_from_analysis(analysis: dict[str, Any]) -> str:
    clone_name = Path(str(analysis.get("clone_path") or "plugin")).name
    # cache dirs include a digest; prefer repo path basename for readable names
    parsed = urlparse(str(analysis.get("repo_url") or ""))
    if parsed.path:
        clone_name = Path(parsed.path).name.replace(".git", "") or clone_name
    name = re.sub(r"[^a-z0-9-]+", "-", clone_name.lower().replace("_", "-")).strip("-")
    return name or "plugin-mcp"


def py_module_name(plugin_name: str) -> str:
    return plugin_name.replace("-", "_")


def command_to_manifest(command: list[str]) -> tuple[str, list[str]]:
    if not command:
        return "", []
    return command[0], command[1:]


def setup_driver_content(plugin_name: str) -> str:
    return f'''#!/usr/bin/env python3
from __future__ import annotations

import json
import sys

PLUGIN_NAME = {plugin_name!r}


def main() -> None:
    raw = sys.stdin.read().strip()
    data = json.loads(raw) if raw else {{}}
    action = str(data.get("action") or "status")
    if action in {{"status", "mcp_setup", "verify"}}:
        print(json.dumps({{
            "ok": True,
            "plugin": PLUGIN_NAME,
            "action": action,
            "message": "Generated Plugin MCP bundle. Use the declared mcpServers smoke tests for live verification.",
        }}, indent=2))
        return
    print(json.dumps({{"ok": False, "error": f"unknown action: {{action}}"}}, indent=2))
    sys.exit(1)


if __name__ == "__main__":
    main()
'''


def generate_bundle_from_analysis(analysis: dict[str, Any], output_dir: str = "") -> dict[str, Any]:
    if analysis.get("confidence") == "low":
        return fail_result("low confidence analysis cannot generate a plugin bundle")
    if analysis.get("strategy") not in {"native_mcp", "wrapper_candidate"}:
        return fail_result(f"unsupported strategy for generation: {analysis.get('strategy')}")
    plugin_name = plugin_name_from_analysis(analysis)
    base = Path(output_dir).expanduser().resolve() if output_dir else builder_root() / "generated"
    plugin_dir = base / plugin_name
    tools_dir = plugin_dir / "tools"
    tools_dir.mkdir(parents=True, exist_ok=True)
    command, args = command_to_manifest(list(analysis.get("recommended_command") or []))
    driver = f"./tools/{py_module_name(plugin_name)}.py"
    manifest = {
        "name": plugin_name,
        "version": "0.1.0",
        "description": f"Generated Plugin MCP integration for {analysis.get('repo_url')}",
        "defaultEnabled": True,
        "permissions": ["read", "write"],
        "tools": [
            {
                "name": plugin_name,
                "description": "Generated setup/status helper for this Plugin MCP integration.",
                "inputSchema": {
                    "type": "object",
                    "additionalProperties": False,
                    "properties": {"action": {"type": "string", "enum": ["status", "mcp_setup", "verify"]}},
                },
                "command": driver,
                "requiredPermission": "workspace-write",
            }
        ],
        "mcpServers": {},
    }
    if analysis.get("strategy") == "native_mcp":
        manifest["mcpServers"][f"{plugin_name}-mcp"] = {
            "transport": "stdio",
            "command": command,
            "args": args,
            "smokeTests": [
                {"name": "list-tools", "tool": "__list_tools", "input": {}, "expect": {"success": True, "nonEmpty": True}}
            ],
        }
    else:
        manifest["description"] += " (wrapper candidate draft)"
    for secret in analysis.get("required_secrets") or []:
        if manifest["mcpServers"]:
            first_server = next(iter(manifest["mcpServers"].values()))
            first_server.setdefault("env", {})[secret["name"]] = {"secret": True, "required": True, "scope": "user", "prompt": secret["prompt"]}
    write_json(plugin_dir / "plugin.json", manifest)
    driver_path = tools_dir / f"{py_module_name(plugin_name)}.py"
    driver_path.write_text(setup_driver_content(plugin_name), encoding="utf-8")
    driver_path.chmod(0o755)
    write_json(plugin_dir / "builder-analysis.json", analysis)
    return {"plugin_path": str(plugin_dir), "plugin_name": plugin_name, "state": "generated"}


def load_json_file(path_value: str) -> dict[str, Any]:
    path = Path(path_value).expanduser().resolve()
    return json.loads(path.read_text(encoding="utf-8"))


def generate_bundle(data: dict[str, Any]) -> dict[str, Any]:
    analysis_path = str(data.get("analysis_path") or "").strip()
    if not analysis_path:
        return fail_result("analysis_path is required")
    try:
        analysis = load_json_file(analysis_path)
    except Exception as exc:
        return fail_result(f"could not read analysis_path: {exc}")
    return generate_bundle_from_analysis(analysis, str(data.get("output_dir") or ""))
```

Update `handle()` with this branch:

```python
    if action == "plugin_mcp_generate_bundle":
        return generate_bundle(data)
```

- [ ] **Step 4: Run generation tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderGenerationTest
```

Expected: PASS.

- [ ] **Step 5: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): generate plugin mcp bundles"
```

---

### Task 6: Implement Static Acceptance and Secret Redaction

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`

- [ ] **Step 1: Add failing static acceptance tests**

Append this test class to `plugin_mcp_builder_test.py`:

```python
class PluginMcpBuilderStaticAcceptanceTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_static_acceptance_ready_for_generated_native_plugin(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        analyzed = run_AutoByTaste({"action": "plugin_mcp_analyze_repo", "repo_url": repo.as_uri()}, self.tmp)
        generated = run_AutoByTaste({"action": "plugin_mcp_generate_bundle", "analysis_path": analyzed["analysis_path"]}, self.tmp)
        result = run_AutoByTaste({"action": "plugin_mcp_acceptance", "plugin_path": generated["plugin_path"]}, self.tmp)
        self.assertTrue(result["ok"])
        report = result["acceptance"]
        self.assertEqual(report["layers"]["static"]["state"], "ready")
        self.assertEqual(report["layers"]["raw_protocol"]["state"], "skipped")
        self.assertEqual(report["layers"]["tastecode_runtime"]["state"], "skipped")
        self.assertTrue(Path(result["acceptance_path"]).is_file())

    def test_static_acceptance_fails_when_secret_value_is_embedded(self) -> None:
        plugin = self.tmp / "bad-plugin"
        (plugin / "tools").mkdir(parents=True)
        (plugin / "tools" / "bad.py").write_text("print('{}')\n", encoding="utf-8")
        manifest = {
            "name": "bad-plugin",
            "version": "0.1.0",
            "permissions": ["read"],
            "tools": [{"name": "bad", "description": "bad", "inputSchema": {"type": "object"}, "command": "./tools/bad.py"}],
            "mcpServers": {
                "bad-mcp": {
                    "transport": "stdio",
                    "command": "node",
                    "args": ["server.js"],
                    "env": {"API_TOKEN": {"secret": True, "required": True, "scope": "user", "value": "sk-live-123456789"}},
                    "smokeTests": [{"name": "list", "tool": "__list_tools", "input": {}, "expect": {"success": True}}],
                }
            },
        }
        (plugin / "plugin.json").write_text(json.dumps(manifest), encoding="utf-8")
        result = run_AutoByTaste({"action": "plugin_mcp_acceptance", "plugin_path": str(plugin)}, self.tmp)
        self.assertTrue(result["ok"])
        static = result["acceptance"]["layers"]["static"]
        self.assertEqual(static["state"], "failed")
        self.assertIn("embedded secret value", json.dumps(static))
        self.assertNotIn("sk-live-123456789", json.dumps(result))
```

- [ ] **Step 2: Run static acceptance tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderStaticAcceptanceTest
```

Expected: FAIL because `plugin_mcp_acceptance` is not implemented.

- [ ] **Step 3: Add redaction and static acceptance functions**

Add these functions to `plugin_mcp_builder.py` before `handle()`:

```python
SECRET_VALUE_RE = re.compile(r"(?:sk|ghp|pat|tok|key|secret)[-_][A-Za-z0-9_-]{8,}|[A-Za-z0-9_=-]{24,}")


def redact(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: ("[REDACTED]" if key.lower() in {"value", "token", "secret", "authorization"} else redact(item)) for key, item in value.items()}
    if isinstance(value, list):
        return [redact(item) for item in value]
    if isinstance(value, str):
        return SECRET_VALUE_RE.sub("[REDACTED]", value)
    return value


def layer(state: str, checks: list[str] | None = None, errors: list[str] | None = None, recovery: list[str] | None = None) -> dict[str, Any]:
    return {"state": state, "checks": checks or [], "errors": errors or [], "recovery": recovery or []}


def static_acceptance(plugin_path: Path) -> dict[str, Any]:
    checks: list[str] = []
    errors: list[str] = []
    manifest_path = plugin_path / "plugin.json"
    if not manifest_path.is_file():
        return layer("failed", errors=["plugin.json is missing"], recovery=["Generate or provide a TasteCode plugin bundle path."])
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        checks.append("plugin.json parses")
    except json.JSONDecodeError as exc:
        return layer("failed", errors=[f"plugin.json parse failed: {exc}"], recovery=["Fix plugin.json syntax."])
    for tool in manifest.get("tools") or []:
        command = str(tool.get("command") or "")
        if command.startswith("./") and not (plugin_path / command[2:]).is_file():
            errors.append(f"tool command does not exist: {command}")
        else:
            checks.append(f"tool command exists: {command}")
    for server_name, server in (manifest.get("mcpServers") or {}).items():
        smoke = server.get("smokeTests") or []
        if not smoke:
            errors.append(f"mcp server {server_name} has no smokeTests")
        else:
            checks.append(f"mcp server {server_name} declares smokeTests")
        for scope_name in ("env", "headers"):
            for key, spec in (server.get(scope_name) or {}).items():
                if isinstance(spec, dict) and spec.get("secret") and str(spec.get("value") or ""):
                    errors.append(f"embedded secret value for {scope_name}.{key}")
    state = "ready" if not errors else "failed"
    recovery = [] if not errors else ["Remove embedded secret values and keep only secret names/prompts.", "Ensure relative commands and smokeTests are present."]
    return layer(state, checks=checks, errors=errors, recovery=recovery)


def acceptance(data: dict[str, Any]) -> dict[str, Any]:
    plugin_path_value = str(data.get("plugin_path") or "").strip()
    if not plugin_path_value:
        return fail_result("plugin_path is required")
    plugin_path = Path(plugin_path_value).expanduser().resolve()
    run_id = str(data.get("run_id") or f"accept-{int(time.time() * 1000)}")
    report = {
        "run_id": run_id,
        "plugin_path": str(plugin_path),
        "layers": {
            "static": static_acceptance(plugin_path),
            "raw_protocol": layer("skipped", recovery=["Pass live=true after required dependencies and secrets are available."]),
            "tastecode_runtime": layer("skipped", recovery=["Run TasteCode runtime acceptance from a live app session in a later workflow."]),
        },
    }
    states = [item["state"] for item in report["layers"].values()]
    if "failed" in states:
        report["state"] = "failed"
    elif "blocked" in states:
        report["state"] = "blocked"
    elif "degraded" in states or "skipped" in states:
        report["state"] = "degraded"
    else:
        report["state"] = "ready"
    acceptance_path = builder_root() / "runs" / run_id / "acceptance.json"
    summary_path = builder_root() / "runs" / run_id / "summary.json"
    write_json(acceptance_path, redact(report))
    write_json(summary_path, {"run_id": run_id, "state": report["state"], "plugin_path": str(plugin_path)})
    return {"acceptance": redact(report), "acceptance_path": str(acceptance_path), "run_id": run_id}
```

Add this branch to `handle()`:

```python
    if action == "plugin_mcp_acceptance":
        return acceptance(data)
```

- [ ] **Step 4: Run static acceptance tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderStaticAcceptanceTest
```

Expected: PASS.

- [ ] **Step 5: Commit Task 6**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): add plugin mcp static acceptance"
```

---

### Task 7: Add Live Raw MCP Protocol Acceptance for Safe Local Commands

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`

- [ ] **Step 1: Add failing raw protocol acceptance test with fake MCP server**

Append this test class to `plugin_mcp_builder_test.py`:

```python
class PluginMcpBuilderRawProtocolAcceptanceTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_live_raw_protocol_acceptance_ready_for_fake_server(self) -> None:
        plugin = self.tmp / "fake-plugin"
        tools = plugin / "tools"
        tools.mkdir(parents=True)
        server = tools / "fake_mcp.py"
        server.write_text('''#!/usr/bin/env python3
from __future__ import annotations
import json
import sys

TOOLS = [{"name": "ping", "description": "Ping", "inputSchema": {"type": "object"}}]

def read_msg():
    header = sys.stdin.buffer.readline()
    if not header:
        return None
    if not header.startswith(b"Content-Length:"):
        return json.loads(header.decode())
    length = int(header.decode().split(":", 1)[1].strip())
    sys.stdin.buffer.readline()
    return json.loads(sys.stdin.buffer.read(length).decode())

def write_msg(payload):
    body = json.dumps(payload).encode()
    sys.stdout.buffer.write(f"Content-Length: {len(body)}\\r\\n\\r\\n".encode() + body)
    sys.stdout.buffer.flush()

while True:
    req = read_msg()
    if req is None:
        break
    if "id" not in req:
        continue
    method = req.get("method")
    if method == "initialize":
        result = {"protocolVersion": "2025-03-26", "capabilities": {"tools": {}}, "serverInfo": {"name": "fake", "version": "1"}}
    elif method == "tools/list":
        result = {"tools": TOOLS}
    elif method == "tools/call":
        result = {"content": [{"type": "text", "text": "pong"}]}
    else:
        result = {}
    write_msg({"jsonrpc": "2.0", "id": req.get("id"), "result": result})
''', encoding="utf-8")
        server.chmod(0o755)
        manifest = {
            "name": "fake-plugin",
            "version": "0.1.0",
            "permissions": ["read"],
            "tools": [],
            "mcpServers": {
                "fake": {
                    "transport": "stdio",
                    "command": "./tools/fake_mcp.py",
                    "args": [],
                    "smokeTests": [{"name": "ping", "tool": "ping", "input": {}, "expect": {"success": True, "nonEmpty": True}}],
                }
            },
        }
        (plugin / "plugin.json").write_text(json.dumps(manifest), encoding="utf-8")
        result = run_AutoByTaste({"action": "plugin_mcp_acceptance", "plugin_path": str(plugin), "live": True}, self.tmp)
        self.assertTrue(result["ok"])
        raw = result["acceptance"]["layers"]["raw_protocol"]
        self.assertEqual(raw["state"], "ready")
        self.assertIn("initialize succeeded", raw["checks"])
        self.assertIn("smoke call succeeded: ping", raw["checks"])
```

- [ ] **Step 2: Run raw protocol test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderRawProtocolAcceptanceTest
```

Expected: FAIL because raw protocol remains skipped even when `live` is true.

- [ ] **Step 3: Add minimal MCP content-length client helpers**

Add these functions to `plugin_mcp_builder.py` before `acceptance()`:

```python

def read_mcp_response(proc: subprocess.Popen[bytes], timeout_seconds: float = 5.0) -> dict[str, Any]:
    assert proc.stdout is not None
    header = proc.stdout.readline().decode("utf-8", errors="replace")
    if not header.startswith("Content-Length:"):
        raise RuntimeError(f"missing Content-Length response header: {header.strip()}")
    length = int(header.split(":", 1)[1].strip())
    proc.stdout.readline()
    return json.loads(proc.stdout.read(length).decode("utf-8", errors="replace"))


def write_mcp_request(proc: subprocess.Popen[bytes], payload: dict[str, Any]) -> None:
    assert proc.stdin is not None
    body = json.dumps(payload).encode("utf-8")
    proc.stdin.write(f"Content-Length: {len(body)}\r\n\r\n".encode("utf-8") + body)
    proc.stdin.flush()


def call_mcp(proc: subprocess.Popen[bytes], request_id: int, method: str, params: dict[str, Any] | None = None) -> dict[str, Any]:
    write_mcp_request(proc, {"jsonrpc": "2.0", "id": request_id, "method": method, "params": params or {}})
    response = read_mcp_response(proc)
    if "error" in response:
        raise RuntimeError(str(response["error"]))
    return response.get("result") or {}


def raw_protocol_acceptance(plugin_path: Path, manifest: dict[str, Any], live: bool) -> dict[str, Any]:
    if not live:
        return layer("skipped", recovery=["Pass live=true after required dependencies and secrets are available."])
    checks: list[str] = []
    errors: list[str] = []
    for server_name, server in (manifest.get("mcpServers") or {}).items():
        if server.get("transport", "stdio") != "stdio":
            return layer("skipped", recovery=[f"raw protocol test only supports stdio in this implementation; {server_name} is not stdio"])
        if server.get("env"):
            return layer("blocked", recovery=[f"Provide required secrets for {server_name} before live raw protocol acceptance."])
        command = str(server.get("command") or "")
        args = [str(item) for item in server.get("args") or []]
        executable = str((plugin_path / command[2:]).resolve()) if command.startswith("./") else command
        proc = subprocess.Popen([executable, *args], cwd=plugin_path, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        try:
            call_mcp(proc, 1, "initialize")
            checks.append("initialize succeeded")
            write_mcp_request(proc, {"jsonrpc": "2.0", "method": "notifications/initialized", "params": {}})
            tools_result = call_mcp(proc, 2, "tools/list")
            tool_names = {tool.get("name") for tool in tools_result.get("tools") or []}
            if tool_names:
                checks.append("tools/list returned tools")
            else:
                errors.append("tools/list returned no tools")
            for smoke in server.get("smokeTests") or []:
                tool_name = smoke.get("tool")
                if tool_name == "__list_tools":
                    checks.append("smoke listed tools")
                    continue
                if tool_name not in tool_names:
                    errors.append(f"smoke tool missing: {tool_name}")
                    continue
                call_mcp(proc, 3, "tools/call", {"name": tool_name, "arguments": smoke.get("input") or {}})
                checks.append(f"smoke call succeeded: {tool_name}")
        except Exception as exc:
            errors.append(str(exc))
        finally:
            proc.kill()
            try:
                proc.wait(timeout=2)
            except subprocess.TimeoutExpired:
                proc.terminate()
    return layer("ready" if not errors else "failed", checks=checks, errors=errors, recovery=[] if not errors else ["Fix the MCP server command, framing, startup, or smoke test declaration."])
```

- [ ] **Step 4: Wire raw protocol acceptance into `acceptance()`**

Inside `acceptance()`, read the manifest and replace the hardcoded raw layer. Use this implementation:

```python
    manifest_path = plugin_path / "plugin.json"
    manifest: dict[str, Any] = {}
    if manifest_path.is_file():
        try:
            manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
        except json.JSONDecodeError:
            manifest = {}
    report = {
        "run_id": run_id,
        "plugin_path": str(plugin_path),
        "layers": {
            "static": static_acceptance(plugin_path),
            "raw_protocol": raw_protocol_acceptance(plugin_path, manifest, bool(data.get("live"))),
            "tastecode_runtime": layer("skipped", recovery=["Run TasteCode runtime acceptance from a live app session in a later workflow."]),
        },
    }
```

- [ ] **Step 5: Run raw protocol test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderRawProtocolAcceptanceTest
```

Expected: PASS.

- [ ] **Step 6: Commit Task 7**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): add plugin mcp raw protocol acceptance"
```

---

### Task 8: Implement End-to-End Build Orchestration and Status Summaries

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`

- [ ] **Step 1: Add failing build orchestration tests**

Append this test class to `plugin_mcp_builder_test.py`:

```python
class PluginMcpBuilderBuildWorkflowTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = Path(tempfile.mkdtemp(prefix="plugin-mcp-builder-test-"))

    def tearDown(self) -> None:
        shutil.rmtree(self.tmp)

    def test_build_analyzes_generates_acceptance_and_summary(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        result = run_AutoByTaste({"action": "plugin_mcp_build", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "native_mcp")
        self.assertEqual(builder["state"], "degraded")
        self.assertTrue(Path(builder["plugin_path"]).is_dir())
        self.assertTrue(Path(builder["analysis_path"]).is_file())
        self.assertTrue(Path(builder["acceptance_path"]).is_file())
        self.assertIn("Run with live=true", " ".join(builder["next_steps"]))
        status = run_AutoByTaste({"action": "plugin_mcp_status"}, self.tmp)
        self.assertEqual(status["builder"]["runs"][0]["run_id"], builder["run_id"])
```

Add this method to `AutoByTastePluginManifestTest` in `AutoByTaste_test.py`:

```python
    def test_AutoByTaste_tool_dispatches_plugin_mcp_status(self) -> None:
        result = run_tool({"action": "plugin_mcp_status"})
        self.assertTrue(result["ok"])
        self.assertIn("builder", result)
        self.assertIn("plugin_mcp_build", result["builder"]["actions"])
```

- [ ] **Step 2: Run build orchestration tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest && python3 tools/AutoByTaste_test.py AutoByTastePluginManifestTest.test_AutoByTaste_tool_dispatches_plugin_mcp_status
```

Expected: first command FAIL because `plugin_mcp_build` is not implemented; second command should PASS if earlier delegation works, or FAIL if the dispatch needs correction.

- [ ] **Step 3: Add build orchestration**

Add this function to `plugin_mcp_builder.py` before `handle()`:

```python

def build(data: dict[str, Any]) -> dict[str, Any]:
    analyzed = analyze_repo(data)
    if analyzed.get("ok") is False:
        return analyzed
    analysis = analyzed["analysis"]
    run_id = analyzed["run_id"]
    generated = generate_bundle_from_analysis(analysis, str(data.get("output_dir") or ""))
    if generated.get("ok") is False:
        summary = {
            "run_id": run_id,
            "state": "failed",
            "strategy": analysis.get("strategy"),
            "analysis_path": analyzed["analysis_path"],
            "error": generated.get("error"),
            "next_steps": ["Review analysis evidence and provide a repo with native MCP or clear API/CLI wrapper signals."],
        }
        write_json(builder_root() / "runs" / run_id / "summary.json", summary)
        return {"builder": summary}
    accepted = acceptance({"plugin_path": generated["plugin_path"], "run_id": run_id, "live": bool(data.get("live"))})
    state = accepted["acceptance"]["state"]
    next_steps = []
    if accepted["acceptance"]["layers"]["raw_protocol"]["state"] == "skipped":
        next_steps.append("Run with live=true after dependencies and secrets are available to verify raw MCP protocol behavior.")
    if accepted["acceptance"]["layers"]["tastecode_runtime"]["state"] == "skipped":
        next_steps.append("Run TasteCode runtime acceptance from a live app session before declaring end-to-end readiness.")
    summary = {
        "run_id": run_id,
        "state": state,
        "strategy": analysis.get("strategy"),
        "plugin_path": generated["plugin_path"],
        "analysis_path": analyzed["analysis_path"],
        "acceptance_path": accepted["acceptance_path"],
        "next_steps": next_steps,
    }
    write_json(builder_root() / "runs" / run_id / "summary.json", summary)
    return {"builder": summary}
```

Add this branch to `handle()`:

```python
    if action == "plugin_mcp_build":
        return build(data)
```

- [ ] **Step 4: Run build orchestration tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest && python3 tools/AutoByTaste_test.py AutoByTastePluginManifestTest.test_AutoByTaste_tool_dispatches_plugin_mcp_status
```

Expected: PASS.

- [ ] **Step 5: Commit Task 8**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): orchestrate plugin mcp builder workflow"
```

---

### Task 9: Update Builder Skill Guidance and Regression Coverage

**Files:**
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`

- [ ] **Step 1: Add failing skill-guidance regression test**

In `TasteCodePluginMcpBuilderSkillTest.test_builder_skill_requires_runtime_ui_and_github_acceptance`, append these fragments to `required_fragments`:

```python
            "Plugin MCP Builder Workflow",
            "plugin_mcp_build",
            "native_mcp",
            "wrapper_candidate",
            "Layered Acceptance Report",
            "static acceptance",
            "raw protocol acceptance",
            "TasteCode runtime acceptance",
            "ready`, `blocked`, `degraded`, `failed`, or `skipped`",
```

- [ ] **Step 2: Run the skill regression test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py TasteCodePluginMcpBuilderSkillTest.test_builder_skill_requires_runtime_ui_and_github_acceptance
```

Expected: FAIL because the skill file does not yet include the new builder workflow guidance.

- [ ] **Step 3: Add workflow guidance section to the skill**

Insert this section in `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md` after the “Choose The Extension Shape” section and before “Plugin Contract”:

```markdown
## Plugin MCP Builder Workflow

When the user asks to build a Plugin MCP integration from a GitHub or repository URL, use the real builder workflow before claiming the integration is complete. Prefer the `AutoByTaste` tool actions:

- `plugin_mcp_analyze_repo` to clone and classify the repository.
- `plugin_mcp_generate_bundle` to generate a bounded plugin bundle from a saved `analysis.json`.
- `plugin_mcp_acceptance` to verify a generated or existing plugin bundle.
- `plugin_mcp_build` to run clone, analysis, generation, acceptance, and reporting in one workflow.
- `plugin_mcp_status` to inspect recent runs and artifact locations.

The analyzer classifies repositories as:

- `native_mcp` when it finds clear MCP server evidence such as MCP SDK imports, FastMCP, JSON-RPC initialize handlers, `tools/list`, or documented MCP server commands.
- `wrapper_candidate` when it does not find native MCP but does find a clear API or CLI that can be wrapped safely.
- `unsupported` when there is not enough evidence to generate a Plugin MCP bundle.

Do not treat generated files as finished. A generated bundle is complete only after a Layered Acceptance Report explains every applicable layer.

### Layered Acceptance Report

Every builder run must report `ready`, `blocked`, `degraded`, `failed`, or `skipped` for each layer:

- static acceptance: manifest parses, relative commands exist, smoke tests are declared, setup/status actions return JSON, and secret values are not embedded.
- raw protocol acceptance: safe live MCP initialize, `tools/list`, and smoke calls pass when dependencies and secrets are available.
- TasteCode runtime acceptance: plugin discovery, `/api/plugins` MCP summary, runtime MCP discovery, and runtime smoke invocation pass when a live TasteCode app context is available.

If a layer cannot run because of a missing token, Docker, npm, Python, startup command, or live app context, report `blocked`, `degraded`, or `skipped` with exact recovery steps. Never print token values, OAuth codes, full auth headers, or generated secrets.
```

- [ ] **Step 4: Run the skill regression test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py TasteCodePluginMcpBuilderSkillTest.test_builder_skill_requires_runtime_ui_and_github_acceptance
```

Expected: PASS.

- [ ] **Step 5: Commit Task 9**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "docs(AutoByTaste): document plugin mcp builder workflow"
```

---

### Task 10: Final Verification and Cleanup

**Files:**
- Verify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- Verify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
- Verify: `go/plugins/AutoByTaste/tools/AutoByTaste.py`
- Verify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
- Verify: `go/plugins/AutoByTaste/tools/AutoByTaste_mcp_server_test.py`
- Verify: `go/plugins/AutoByTaste/plugin.json`

- [ ] **Step 1: Run all AutoByTaste Python tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py && python3 tools/AutoByTaste_test.py && python3 tools/AutoByTaste_mcp_server_test.py
```

Expected: PASS for all three test files.

- [ ] **Step 2: Run Go plugin MCP tests that protect related runtime behavior**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/plugin ./internal/pluginmcp ./internal/webui -count=1
```

Expected: PASS. If unrelated existing work-in-progress causes failures, record the failing package and exact output before deciding whether it belongs to this feature.

- [ ] **Step 3: Run a local end-to-end fixture command manually**

Run:

```bash
WORKDIR=$(mktemp -d)
REPO="$WORKDIR/native-mcp"
mkdir -p "$REPO"
cat > "$REPO/package.json" <<'JSON'
{"scripts":{"start":"node server.js"},"dependencies":{"@modelcontextprotocol/sdk":"^1.0.0"}}
JSON
cat > "$REPO/server.js" <<'JS'
// @modelcontextprotocol tools/list
JS
git -C "$REPO" init
git -C "$REPO" config user.email fixture@example.com
git -C "$REPO" config user.name Fixture
git -C "$REPO" add .
git -C "$REPO" commit -m fixture
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste
TASTECODE_WORKSPACE="$WORKDIR/workspace" python3 tools/AutoByTaste.py <<JSON
{"action":"plugin_mcp_build","repo_url":"file://$REPO"}
JSON
```

Expected: JSON output contains `"ok": true`, `"strategy": "native_mcp"`, a generated `plugin_path`, an `analysis_path`, an `acceptance_path`, and `"state": "degraded"` because live raw protocol and TasteCode runtime acceptance are skipped by default.

- [ ] **Step 4: Inspect generated artifacts for secret leakage**

Run:

```bash
if grep -R -E "sk-live|ghp_|pat_|secret-token|Authorization: Bearer" "$WORKDIR/workspace/.tastecode/plugin-mcp-builder"; then
  echo "secret leak detected"
  exit 1
fi
```

Expected: no output and exit code 0.

- [ ] **Step 5: Check git diff is scoped**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff --stat
```

Expected: only files from this plan are modified by the implementation commits. Pre-existing unrelated work-in-progress may still appear; do not include those files in this feature’s final commit.

- [ ] **Step 6: Commit final verification notes if any docs changed**

If Task 10 required a documentation correction, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs(AutoByTaste): refine plugin mcp builder verification"
```

Expected: Commit is created only if documentation changed during final verification. If no files changed, skip this step.

---

## Self-Review

Spec coverage:

- GitHub/repository URL input: Task 3 validates HTTPS GitHub and file fixture URLs.
- Auto-clone into controlled cache: Task 3 implements `.tastecode/plugin-mcp-builder/repos` cloning.
- Analyzer classification: Task 4 implements `native_mcp`, `wrapper_candidate`, and `unsupported` strategies.
- Generate/update plugin bundle: Task 5 generates bounded plugin bundles under `.tastecode/plugin-mcp-builder/generated`.
- Layered acceptance: Tasks 6 and 7 implement static, raw protocol, and skipped runtime layers.
- Machine-readable artifacts: Tasks 3, 6, and 8 write `analysis.json`, `acceptance.json`, and `summary.json`.
- Secret redaction: Task 6 implements redaction and tests embedded secret handling.
- Skill guidance update: Task 9 updates `tastecode-plugin-mcp-builder/SKILL.md`.
- No Flutter UI/job queue: Scope check and Task 8 keep this as a tool/action workflow.

Placeholder scan: This plan contains no placeholder tasks, no deferred implementation instructions, and no unspecified test commands. Each code-changing task includes exact snippets and expected test outcomes.

Type consistency: The plan consistently uses action names `plugin_mcp_analyze_repo`, `plugin_mcp_generate_bundle`, `plugin_mcp_acceptance`, `plugin_mcp_build`, and `plugin_mcp_status`; artifact keys `analysis_path`, `acceptance_path`, `plugin_path`, `run_id`; strategy values `native_mcp`, `wrapper_candidate`, `unsupported`; and layer states `ready`, `blocked`, `degraded`, `failed`, `skipped`.
