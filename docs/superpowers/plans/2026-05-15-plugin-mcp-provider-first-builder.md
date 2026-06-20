# Plugin MCP Provider-First Builder Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the AutoByTaste Plugin MCP Builder default to MCP-provider-first output for native MCP repositories while preserving explicit plugin bundle generation and wrapper-candidate fallback bundles.

**Architecture:** Keep the existing Python builder module and action names. Add provider-report helpers beside the existing bundle helpers, branch `plugin_mcp_build` by analysis strategy, and update the skill guidance/tests so native MCP servers are treated as the tool provider and TasteCode plugins are optional setup/status wrappers.

**Tech Stack:** Python 3 standard library, `unittest`, JSON plugin manifests, Markdown AutoByTaste skill docs.

---

## Scope Check

This plan implements one focused subsystem: the AutoByTaste Plugin MCP Builder and its bundled guidance. It does not touch Flutter UI, core Go MCP runtime, plugin installation paths, or live credential storage.

## File Structure

- Modify `go/plugins/AutoByTaste/plugin.json`
  - Add optional `bundle` boolean input to the `AutoByTaste` tool schema.
- Modify `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
  - Extend manifest schema coverage for `bundle`.
  - Update skill guidance assertions to provider-first wording.
- Modify `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
  - Update native MCP build expectations.
  - Add native MCP bundle opt-in coverage.
  - Add wrapper-candidate fallback coverage.
  - Add status coverage for provider-report runs without `plugin_path`.
- Modify `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
  - Add provider config/report/guide helpers.
  - Add provider-report static acceptance.
  - Branch `build()` for `native_mcp`, `wrapper_candidate`, and failed generation.
- Modify `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
  - Reframe guidance around MCP servers as tool providers and TasteCode plugins as optional helper/wrapper UX.

---

### Task 1: Add `bundle` Input to Manifest Contract

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
- Modify: `go/plugins/AutoByTaste/plugin.json`

- [ ] **Step 1: Write the failing manifest schema test**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste_test.py`, edit `AutoByTastePluginManifestTest.test_manifest_exposes_plugin_mcp_builder_actions_and_inputs` so the property tuple includes `bundle`:

```python
        for property_name in (
            "repo_url",
            "output_dir",
            "run_id",
            "analysis_path",
            "plugin_path",
            "live",
            "bundle",
        ):
            with self.subTest(property_name=property_name):
                self.assertIn(property_name, schema["properties"])
```

- [ ] **Step 2: Run the focused test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py AutoByTastePluginManifestTest.test_manifest_exposes_plugin_mcp_builder_actions_and_inputs
```

Expected: FAIL with an assertion that `bundle` is not found in `schema["properties"]`.

- [ ] **Step 3: Add `bundle` to the manifest schema**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/plugin.json`, add this sibling property under `tools[0].inputSchema.properties`, near `live`:

```json
          "bundle": {
            "type": "boolean",
            "description": "When true for plugin_mcp_build, also generate a TasteCode setup/status plugin bundle for a native MCP provider. Defaults to false."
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
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): expose plugin mcp bundle option"
```

---

### Task 2: Specify Native MCP Provider-Report Default

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`

- [ ] **Step 1: Replace the existing native MCP build workflow test**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`, replace `PluginMcpBuilderBuildWorkflowTest.test_build_analyzes_generates_acceptance_and_summary` with:

```python
    def test_build_native_mcp_defaults_to_provider_report_without_plugin_bundle(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        result = run_AutoByTaste({"action": "plugin_mcp_build", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "native_mcp")
        self.assertEqual(builder["artifact_role"], "mcp_provider_report")
        self.assertEqual(builder["state"], "degraded")
        self.assertTrue(Path(builder["analysis_path"]).is_file())
        self.assertTrue(Path(builder["provider_report_path"]).is_file())
        self.assertTrue(Path(builder["provider_guide_path"]).is_file())
        self.assertNotIn("plugin_path", builder)
        provider_report = json.loads(Path(builder["provider_report_path"]).read_text())
        self.assertEqual(provider_report["provider"]["strategy"], "native_mcp")
        self.assertEqual(provider_report["provider"]["server_name"], "source-repo-mcp")
        self.assertEqual(provider_report["mcp_server"]["transport"], "stdio")
        self.assertEqual(provider_report["mcp_server"]["command"], "npm")
        self.assertEqual(provider_report["mcp_server"]["args"], ["start"])
        self.assertEqual(provider_report["layers"]["raw_protocol"]["state"], "skipped")
        self.assertIn("tools/list", " ".join(provider_report["provider"]["discovery"])
        status = run_AutoByTaste({"action": "plugin_mcp_status"}, self.tmp)
        self.assertEqual(status["builder"]["runs"][0]["run_id"], builder["run_id"])
        self.assertIn("provider_report_path", status["builder"]["runs"][0])
        self.assertNotIn("plugin_path", status["builder"]["runs"][0])
```

- [ ] **Step 2: Run the focused test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest.test_build_native_mcp_defaults_to_provider_report_without_plugin_bundle
```

Expected: FAIL because the current build still returns `plugin_path` and does not write provider report artifacts.

- [ ] **Step 3: Commit the failing test**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "test(AutoByTaste): expect provider report for native mcp builds"
```

---

### Task 3: Implement Provider Report Helpers

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`

- [ ] **Step 1: Add provider config and state helpers**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`, insert these helpers after `server_command_for_analysis`:

```python
def mcp_server_name_for_analysis(analysis: dict[str, Any]) -> str:
    return f"{plugin_name_from_analysis(analysis)}-mcp"


def mcp_server_config_for_analysis(analysis: dict[str, Any]) -> dict[str, Any]:
    command, args = server_command_for_analysis(analysis)
    server: dict[str, Any] = {
        "transport": "stdio",
        "command": command,
        "args": args,
        "smokeTests": list(analysis.get("recommended_smoke_tests") or [
            {"name": "list-tools", "tool": "__list_tools", "input": {}, "expect": {"success": True, "nonEmpty": True}}
        ]),
    }
    for secret in analysis.get("required_secrets") or []:
        server.setdefault("env", {})[secret["name"]] = {
            "secret": True,
            "required": True,
            "scope": "user",
            "prompt": secret["prompt"],
        }
    return server


def state_from_layers(layers: dict[str, dict[str, Any]]) -> str:
    states = [item["state"] for item in layers.values()]
    if "failed" in states:
        return "failed"
    if "blocked" in states:
        return "blocked"
    if "degraded" in states or "skipped" in states:
        return "degraded"
    return "ready"
```

- [ ] **Step 2: Add provider static acceptance helper**

Insert this helper after `static_acceptance`:

```python
def provider_static_acceptance(report: dict[str, Any]) -> dict[str, Any]:
    checks: list[str] = []
    errors: list[str] = []
    server = report.get("mcp_server") or {}
    if report.get("provider", {}).get("strategy") != "native_mcp":
        errors.append("provider report is only valid for native_mcp strategy")
    else:
        checks.append("provider strategy is native_mcp")
    if not str(server.get("transport") or ""):
        errors.append("mcp server transport is missing")
    else:
        checks.append("mcp server transport is declared")
    if not str(server.get("command") or ""):
        errors.append("mcp server command is missing")
    else:
        checks.append("mcp server command is declared")
    if not server.get("smokeTests"):
        errors.append("mcp server smokeTests are missing")
    else:
        checks.append("mcp server smokeTests are declared")
    for scope_name in ("env", "headers"):
        for key, spec in (server.get(scope_name) or {}).items():
            if isinstance(spec, dict) and spec.get("secret") and str(spec.get("value") or ""):
                errors.append(f"embedded secret value for {scope_name}.{key}")
    return layer(
        "ready" if not errors else "blocked",
        checks=checks,
        errors=errors,
        recovery=[] if not errors else ["Fix the provider report command, transport, smoke tests, or secret specs."],
    )
```

- [ ] **Step 3: Add provider report and guide builders**

Insert these helpers after `provider_static_acceptance`:

```python
def provider_report_from_analysis(analysis: dict[str, Any], live: bool) -> dict[str, Any]:
    server_name = mcp_server_name_for_analysis(analysis)
    server = mcp_server_config_for_analysis(analysis)
    report: dict[str, Any] = {
        "run_id": analysis.get("run_id"),
        "repo_url": analysis.get("repo_url"),
        "commit_sha": analysis.get("commit_sha"),
        "provider": {
            "name": plugin_name_from_analysis(analysis),
            "server_name": server_name,
            "strategy": analysis.get("strategy"),
            "detected_runtime": analysis.get("detected_runtime"),
            "tool_provider": "mcp_server",
            "discovery": [
                "Start the configured MCP server.",
                "Send initialize and notifications/initialized.",
                "Call tools/list to discover server-provided tools.",
                "Use resource discovery when the server advertises resources.",
            ],
        },
        "mcpServers": {server_name: server},
        "mcp_server": server,
        "evidence": analysis.get("evidence") or [],
        "required_secrets": analysis.get("required_secrets") or [],
        "layers": {},
    }
    report["layers"] = {
        "static": provider_static_acceptance(report),
        "raw_protocol": raw_protocol_acceptance(Path(str(analysis.get("clone_path") or ".")).resolve(), {"mcpServers": {server_name: server}}, live),
        "tastecode_runtime": layer("skipped", recovery=["Run TasteCode runtime acceptance from a live app session before declaring end-to-end readiness."]),
    }
    report["state"] = state_from_layers(report["layers"])
    return redact(report)


def provider_guide_content(report: dict[str, Any]) -> str:
    server_name = report["provider"]["server_name"]
    config = json.dumps({"mcpServers": {server_name: report["mcp_server"]}}, ensure_ascii=False, indent=2)
    next_steps = "\n".join(f"- {item}" for item in report.get("next_steps") or [
        "Add the mcpServers entry to TasteCode settings or a plugin manifest when bundling is requested.",
        "Run live raw protocol acceptance after dependencies and secrets are available.",
        "Use tools/list to confirm the MCP server-provided tools before calling them.",
    ])
    return "\n".join([
        f"# MCP Provider Guide: {server_name}",
        "",
        "This repository was detected as a native MCP provider. The MCP server provides tools/resources; TasteCode configures and verifies it.",
        "",
        "## Suggested TasteCode MCP Configuration",
        "",
        "```json",
        config,
        "```",
        "",
        "## Next Steps",
        "",
        next_steps,
        "",
    ])
```

- [ ] **Step 4: Add provider artifact writer**

Insert this helper after `provider_guide_content`:

```python
def write_provider_artifacts(analysis: dict[str, Any], run_id: str, live: bool) -> dict[str, Any]:
    run_dir = builder_root() / "runs" / run_id
    report = provider_report_from_analysis(analysis, live)
    report_path = run_dir / "provider-report.json"
    guide_path = run_dir / "provider-guide.md"
    write_json(report_path, report)
    guide_path.write_text(provider_guide_content(report), encoding="utf-8")
    return {
        "report": report,
        "provider_report_path": str(report_path),
        "provider_guide_path": str(guide_path),
    }
```

- [ ] **Step 5: Run the focused test and verify it still fails in `build()`**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest.test_build_native_mcp_defaults_to_provider_report_without_plugin_bundle
```

Expected: FAIL because the helpers exist but `build()` has not branched to use them yet.

- [ ] **Step 6: Do not commit Task 3 yet**

Keep these helper changes staged only after Task 4 passes, so the provider helpers and build behavior land in one coherent commit.

---

### Task 4: Branch `build()` for Native MCP Provider Reports

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`

- [ ] **Step 1: Replace `build()` with provider-first branching**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`, replace the entire `build` function with:

```python
def build(data: dict[str, Any]) -> dict[str, Any]:
    analyzed = analyze_repo(data)
    if analyzed.get("ok") is False:
        return analyzed
    analysis = analyzed["analysis"]
    run_id = analyzed["run_id"]
    strategy = analysis.get("strategy")

    if strategy == "native_mcp":
        artifacts = write_provider_artifacts(analysis, run_id, bool(data.get("live")))
        report = artifacts["report"]
        next_steps: list[str] = []
        if report["layers"]["raw_protocol"]["state"] == "skipped":
            next_steps.append("Run with live=true after dependencies and secrets are available to verify raw MCP protocol behavior.")
        if report["layers"]["tastecode_runtime"]["state"] == "skipped":
            next_steps.append("Run TasteCode runtime acceptance from a live app session before declaring end-to-end readiness.")
        next_steps.append("Use tools/list to discover the MCP server-provided tools before calling them.")
        summary = {
            "run_id": run_id,
            "state": report["state"],
            "strategy": strategy,
            "artifact_role": "mcp_provider_report",
            "analysis_path": analyzed["analysis_path"],
            "provider_report_path": artifacts["provider_report_path"],
            "provider_guide_path": artifacts["provider_guide_path"],
            "next_steps": next_steps,
        }
        write_json(builder_root() / "runs" / run_id / "summary.json", summary)
        return {"builder": summary}

    generated = generate_bundle_from_analysis(analysis, str(data.get("output_dir") or ""))
    if generated.get("ok") is False:
        summary = {
            "run_id": run_id,
            "state": "failed",
            "strategy": strategy,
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
        "strategy": strategy,
        "artifact_role": "fallback_wrapper_plugin" if strategy == "wrapper_candidate" else "plugin_bundle",
        "plugin_path": generated["plugin_path"],
        "analysis_path": analyzed["analysis_path"],
        "acceptance_path": accepted["acceptance_path"],
        "next_steps": next_steps,
    }
    if strategy == "wrapper_candidate":
        summary["next_steps"].append("No native MCP provider was found; review this generated TasteCode wrapper draft as a fallback path.")
    write_json(builder_root() / "runs" / run_id / "summary.json", summary)
    return {"builder": summary}
```

- [ ] **Step 2: Run the native MCP default test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest.test_build_native_mcp_defaults_to_provider_report_without_plugin_bundle
```

Expected: PASS.

- [ ] **Step 3: Run all builder tests and inspect failures**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py
```

Expected: PASS for existing tests after the native MCP test replacement. If `PluginMcpBuilderBuildWorkflowTest` has only the replaced test, all tests should pass.

- [ ] **Step 4: Commit Tasks 3 and 4 together**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): default native mcp builds to provider reports"
```

---

### Task 5: Add Native MCP Bundle Opt-In

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`

- [ ] **Step 1: Add failing bundle opt-in test**

In `PluginMcpBuilderBuildWorkflowTest`, add this test after the native default test:

```python
    def test_build_native_mcp_with_bundle_true_includes_optional_plugin_bundle(self) -> None:
        repo = make_git_repo(self.tmp, {
            "package.json": json.dumps({"scripts": {"start": "node server.js"}, "dependencies": {"@modelcontextprotocol/sdk": "^1.0.0"}}),
            "server.js": "// @modelcontextprotocol tools/list\n",
        })
        result = run_AutoByTaste({"action": "plugin_mcp_build", "repo_url": repo.as_uri(), "bundle": True}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "native_mcp")
        self.assertEqual(builder["artifact_role"], "mcp_provider_report")
        self.assertTrue(Path(builder["provider_report_path"]).is_file())
        self.assertTrue(Path(builder["provider_guide_path"]).is_file())
        self.assertTrue(Path(builder["plugin_path"]).is_dir())
        manifest = json.loads((Path(builder["plugin_path"]) / "plugin.json").read_text())
        self.assertIn("source-repo-mcp", manifest["mcpServers"])
        self.assertIn("TasteCode setup/status plugin bundle", " ".join(builder["next_steps"]))
```

- [ ] **Step 2: Run the new test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest.test_build_native_mcp_with_bundle_true_includes_optional_plugin_bundle
```

Expected: FAIL because `build()` ignores `bundle: true` for native MCP after Task 4.

- [ ] **Step 3: Add bundle opt-in handling to the native MCP branch**

Inside the `if strategy == "native_mcp":` branch in `build()`, insert this block after the `summary` dict is created and before writing `summary.json`:

```python
        if bool(data.get("bundle")):
            generated = generate_bundle_from_analysis(analysis, str(data.get("output_dir") or ""))
            if generated.get("ok") is False:
                summary["state"] = "degraded" if summary["state"] == "ready" else summary["state"]
                summary["bundle_error"] = generated.get("error")
                summary["next_steps"].append("Provider report was written, but optional TasteCode setup/status plugin bundle generation failed.")
            else:
                summary["plugin_path"] = generated["plugin_path"]
                summary["next_steps"].append("Optional TasteCode setup/status plugin bundle was generated; MCP server tools remain provider-owned.")
```

- [ ] **Step 4: Run the bundle opt-in test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest.test_build_native_mcp_with_bundle_true_includes_optional_plugin_bundle
```

Expected: PASS.

- [ ] **Step 5: Run all builder tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py
```

Expected: PASS.

- [ ] **Step 6: Commit Task 5**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat(AutoByTaste): support optional native mcp plugin bundle"
```

---

### Task 6: Cover Wrapper Candidate Fallback Summary

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
- Modify: `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py` if Task 4 did not already satisfy the test

- [ ] **Step 1: Add wrapper candidate fallback test**

In `PluginMcpBuilderBuildWorkflowTest`, add:

```python
    def test_build_wrapper_candidate_keeps_fallback_plugin_bundle(self) -> None:
        repo = make_git_repo(self.tmp, {
            "pyproject.toml": "[project]\nname='demo-cli'\n[project.scripts]\ndemo='demo:main'\n",
            "README.md": "Use the CLI with `demo list`. Requires DEMO_API_TOKEN.\n",
        })
        result = run_AutoByTaste({"action": "plugin_mcp_build", "repo_url": repo.as_uri()}, self.tmp)
        self.assertTrue(result["ok"])
        builder = result["builder"]
        self.assertEqual(builder["strategy"], "wrapper_candidate")
        self.assertEqual(builder["artifact_role"], "fallback_wrapper_plugin")
        self.assertTrue(Path(builder["plugin_path"]).is_dir())
        self.assertTrue(Path(builder["analysis_path"]).is_file())
        self.assertTrue(Path(builder["acceptance_path"]).is_file())
        self.assertIn("No native MCP provider was found", " ".join(builder["next_steps"]))
```

- [ ] **Step 2: Run the focused test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py PluginMcpBuilderBuildWorkflowTest.test_build_wrapper_candidate_keeps_fallback_plugin_bundle
```

Expected after Task 4: PASS. If it fails because `artifact_role` or the fallback next step is missing, apply Step 3.

- [ ] **Step 3: Ensure wrapper summaries include fallback fields**

In the non-native summary construction in `build()`, ensure these fields are present exactly as shown:

```python
        "artifact_role": "fallback_wrapper_plugin" if strategy == "wrapper_candidate" else "plugin_bundle",
```

and ensure this branch follows the summary creation:

```python
    if strategy == "wrapper_candidate":
        summary["next_steps"].append("No native MCP provider was found; review this generated TasteCode wrapper draft as a fallback path.")
```

- [ ] **Step 4: Run all builder tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/plugin_mcp_builder_test.py
```

Expected: PASS.

- [ ] **Step 5: Commit Task 6 if files changed**

If Step 3 changed files, run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder.py /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "test(AutoByTaste): cover wrapper candidate fallback bundle"
```

If only the test was added and passed immediately, run the same `git add` and `git commit` command.

---

### Task 7: Update Provider-First Skill Guidance

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
- Modify: `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`

- [ ] **Step 1: Update skill guidance test fragments**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste_test.py`, edit `TasteCodePluginMcpBuilderSkillTest.test_builder_skill_requires_runtime_ui_and_github_acceptance` by appending these fragments to `required_fragments`:

```python
            "MCP server is the tool provider",
            "connect an MCP tool provider",
            "TasteCode plugin is optional helper or wrapper UX",
            "tools/list",
            "Native MCP provider",
            "fallback wrapper plugin",
```

- [ ] **Step 2: Run the focused skill test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py TasteCodePluginMcpBuilderSkillTest.test_builder_skill_requires_runtime_ui_and_github_acceptance
```

Expected: FAIL because the skill does not yet include all provider-first phrases.

- [ ] **Step 3: Add provider-first section near the top of the skill**

In `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`, insert this section after the introductory bullet list and before `## First Checks`:

```markdown
## Provider-First Rule

MCP server is the tool provider. When a repository already provides a native MCP server, connect an MCP tool provider instead of treating a TasteCode plugin bundle as the primary deliverable.

TasteCode's role is to configure, discover, verify, and optionally wrap the provider. A TasteCode plugin is optional helper or wrapper UX for setup, status, planning state, or right-panel affordances. It must not duplicate MCP server tools unless the tool is a setup/status/helper action.

Classify every Plugin MCP request before building artifacts:

| Repository evidence | Default artifact | Tool ownership |
| --- | --- | --- |
| Native MCP provider | Provider report/setup guide | MCP server owns tools from `tools/list` and resources from MCP resource discovery. |
| Wrapper candidate | TasteCode fallback wrapper plugin | TasteCode wrapper exposes helper workflow because no native MCP provider was found. |
| Unsupported | Analysis report with recovery steps | No generated tools. |

For native MCP providers, visible success means the provider setup is clear and discovery can work: settings or preset is described, raw MCP initialize/tools/list can be verified when dependencies and secrets are available, and acceptance reports provider readiness. Plugin tab visibility is not required unless an optional helper plugin is generated.
```

- [ ] **Step 4: Revise the builder workflow section wording**

In the `## Plugin MCP Builder Workflow` section, replace the opening paragraph with:

```markdown
When the user asks to connect a repository that may provide MCP tools, use the real builder workflow before claiming the provider or wrapper is complete. Prefer MCP-provider-first output: native MCP repositories produce a provider report/setup guide by default, while TasteCode plugin bundles are explicit helper/wrapper artifacts.
```

Also add this bullet after the action list:

```markdown
- Native MCP provider builds should return provider report artifacts by default. Generate a TasteCode setup/status plugin bundle only when the user explicitly requests a bundle or when the repository is only a wrapper candidate.
```

- [ ] **Step 5: Run the focused skill test and verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py TasteCodePluginMcpBuilderSkillTest.test_builder_skill_requires_runtime_ui_and_github_acceptance
```

Expected: PASS.

- [ ] **Step 6: Run all AutoByTaste tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py && python3 tools/plugin_mcp_builder_test.py
```

Expected: PASS.

- [ ] **Step 7: Commit Task 7**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools/AutoByTaste_test.py
git -C /Users/dev/autobytaste/taste-code commit -m "docs(AutoByTaste): clarify mcp provider first builder guidance"
```

---

### Task 8: Final Verification and Regression Check

**Files:**
- Verify only; modify files only if a command reveals a defect introduced by this plan.

- [ ] **Step 1: Run all AutoByTaste plugin Python tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste && python3 tools/AutoByTaste_test.py && python3 tools/plugin_mcp_builder_test.py && python3 tools/AutoByTaste_mcp_server_test.py
```

Expected: PASS.

- [ ] **Step 2: Run Go tests for plugin MCP coordinator if available**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/pluginmcp ./internal/webui
```

Expected: PASS. These packages should not depend on the builder behavior, but this checks no manifest/runtime assumptions were broken.

- [ ] **Step 3: Inspect final diff**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat HEAD~7..HEAD -- go/plugins/AutoByTaste docs/AutoByTaste/specs/2026-05-15-plugin-mcp-provider-first-builder-design.md
```

Expected: The diff includes only AutoByTaste plugin files and the approved design spec. If the number of commits differs because Task 6 needed no implementation change, use `git -C /Users/dev/autobytaste/taste-code log --oneline -n 8` and inspect the relevant commits manually.

- [ ] **Step 4: Commit verification notes if a tracked doc was intentionally updated**

This task normally requires no commit. If a verification command revealed a defect and files were fixed, run the focused tests again and commit with:

```bash
git -C /Users/dev/autobytaste/taste-code add /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste
git -C /Users/dev/autobytaste/taste-code commit -m "test(AutoByTaste): verify provider first plugin mcp builder"
```

## Self-Review

- Spec coverage: Tasks 1-7 cover schema, native provider reports, bundle opt-in, wrapper fallback bundles, status compatibility, skill guidance, acceptance/error states, and tests. Task 8 covers final verification.
- Placeholder scan: No `TBD`, `FIXME`, vague future work, or unspecified test commands are present.
- Type consistency: The plan consistently uses `bundle`, `provider_report_path`, `provider_guide_path`, `artifact_role`, `mcp_provider_report`, and `fallback_wrapper_plugin`.
