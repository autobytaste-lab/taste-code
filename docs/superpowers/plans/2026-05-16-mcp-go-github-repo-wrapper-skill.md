# MCP-Go GitHub Repo Wrapper Skill Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a bundled AutoByTaste skill named `mcp-go` that guides agents through turning a GitHub repo URL into a local read-only MCP-Go wrapper server.

**Architecture:** Add one focused skill document under the existing AutoByTaste bundled skill directory and lock discovery/content behavior with Python unit tests near the AutoByTaste tool. The skill will route implementation details to existing `mcp-go-server-builder` and TasteCode packaging details to `tastecode-plugin-mcp-builder` instead of adding executable behavior.

**Tech Stack:** Markdown AutoByTaste skill content, Python `unittest`, existing `go/plugins/AutoByTaste/tools/AutoByTaste.py` skill discovery.

---

## File Structure

- Create: `go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md`
  - New process skill with frontmatter `name: mcp-go`.
  - Guides GitHub URL → local read-only MCP-Go wrapper workflow.
  - Requires local clone/inspection when tools and network allow it.
  - Requires a concrete MCP wrapper contract before implementation.
  - Cross-references `mcp-go-server-builder`, `tastecode-plugin-mcp-builder`, and `brainstorming`.
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
  - Add tests proving the skill can be loaded and searched through the existing AutoByTaste tool.
  - Add tests for required safety/content fragments in `SKILL.md`.
- No changes: `go/plugins/AutoByTaste/plugin.json`, `go/plugins/AutoByTaste/tools/AutoByTaste.py`, Go runtime, Flutter UI, plugin builder executable actions.

---

### Task 1: Add failing tests for `mcp-go` skill discovery and content

**Files:**
- Modify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
- Future create: `go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md`

- [ ] **Step 1: Add a new test class to `AutoByTaste_test.py`**

Append this class before the final `if __name__ == "__main__":` block in `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`:

```python
class McpGoSkillTest(unittest.TestCase):
    def test_mcp_go_skill_loads_with_trigger_focused_frontmatter(self) -> None:
        result = run_tool({"action": "load", "name": "mcp-go"})
        self.assertTrue(result["ok"])
        skill = result["skill"]
        self.assertEqual(skill["name"], "mcp-go")
        self.assertEqual(skill["source_type"], "bundled")
        self.assertFalse(skill["runtime_gated"])
        self.assertIn("GitHub", skill["description"])
        self.assertIn("mcp-go", skill["description"])
        self.assertIn("local", skill["description"])
        self.assertNotIn("clone and inspect", skill["description"].lower())
        self.assertIn("# MCP-Go", skill["content"])

    def test_mcp_go_skill_is_searchable_by_repo_wrapper_terms(self) -> None:
        result = run_tool({
            "action": "search",
            "query": "github repo mcp-go wrapper",
            "max_results": 10,
        })
        self.assertTrue(result["ok"])
        names = [match["name"] for match in result["matches"]]
        self.assertIn("mcp-go", names)

    def test_mcp_go_skill_contains_required_repo_wrapper_guidance(self) -> None:
        skill_path = TOOL.parents[1].joinpath("assets", "skills", "mcp-go", "SKILL.md")
        skill = skill_path.read_text()
        required_fragments = [
            "GitHub repository URL",
            "github.com/mark3labs/mcp-go",
            "clone and inspect",
            "read-only",
            "no repo evidence, no MCP tool",
            "MCP wrapper contract",
            "mcp-go-server-builder",
            "tastecode-plugin-mcp-builder",
            "brainstorming",
            "Do not expose generic arbitrary shell",
            "Never write logs, banners, prompts, or progress text to stdout",
            "stop and report the blocker",
        ]
        for fragment in required_fragments:
            with self.subTest(fragment=fragment):
                self.assertIn(fragment, skill)
```

- [ ] **Step 2: Run the new tests and verify they fail because the skill does not exist yet**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools
python3 AutoByTaste_test.py McpGoSkillTest -v
```

Expected: FAIL or ERROR for `skill not found: mcp-go` and/or missing `assets/skills/mcp-go/SKILL.md`.

---

### Task 2: Create the bundled `mcp-go` skill

**Files:**
- Create: `go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md`
- Test: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`

- [ ] **Step 1: Create the skill directory**

Run:

```bash
mkdir -p /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/mcp-go
```

Expected: directory exists at `go/plugins/AutoByTaste/assets/skills/mcp-go`.

- [ ] **Step 2: Write `SKILL.md`**

Create `/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md` with exactly this content:

```markdown
---
name: mcp-go
description: Use when a user provides a GitHub repository URL and wants a local MCP server wrapper built with github.com/mark3labs/mcp-go
---

# MCP-Go

Use this skill when the user provides a GitHub repository URL and asks to bundle, wrap, expose, or adapt that repository as a local Model Context Protocol server using [`github.com/mark3labs/mcp-go`](https://github.com/mark3labs/mcp-go).

This skill is a process guide for the GitHub-repo-to-wrapper workflow. It does not replace `mcp-go-server-builder` for implementation details. Load or apply `mcp-go-server-builder` after the wrapper contract is written and approved enough to implement.

## Scope

Default to a local, read-only MCP wrapper server.

In scope:

- A user-provided GitHub repository URL.
- Local clone and inspection of that repository when tools and network access allow it.
- Safe read-only tools, resources, or prompts backed by evidence in the repository.
- A written MCP wrapper contract before implementation.
- Stdio transport by default for local clients such as TasteCode or Claude Desktop.

Out of scope for the initial wrapper:

- Create, update, delete, deploy, migrate, admin, payment, credential mutation, or arbitrary command execution tools.
- Generic arbitrary shell, file, HTTP, SQL, or network access tools.
- Guessing capabilities from the repository name, topic, or package name.
- TasteCode plugin packaging unless the user explicitly asks for it.

If the user wants side-effecting tools, pause this workflow and use `brainstorming` to design that separate safety model first.

## Required First Pass

1. Identify the GitHub repository URL and the requested client target.
2. Clone and inspect the repository locally when tools and network access allow it.
3. Inspect README files, documentation, manifests, examples, CLI/API entrypoints, tests, configuration, and authentication patterns.
4. Identify only obvious read-only operations supported by concrete evidence.
5. Write the MCP wrapper contract before implementation.
6. Use `mcp-go-server-builder` for concrete server code, transport, logging, schemas, and verification details.
7. Use `tastecode-plugin-mcp-builder` only if the user also asks for TasteCode plugin/provider packaging.

Central rule: no repo evidence, no MCP tool.

If cloning or local inspection is unavailable, stop and report the blocker with recovery steps. Do not invent tools from README snippets alone when local inspection was possible but failed.

## Choosing Read-Only Capabilities

Prefer capabilities with verbs and behavior like:

- list existing items;
- search indexed or remote data;
- get, inspect, describe, summarize, validate, or read status;
- expose static docs or examples as resources;
- provide reusable analysis prompts that do not execute side effects.

Exclude capabilities with verbs or effects like:

- create, update, patch, delete, remove, destroy;
- run, execute, shell, deploy, publish, release;
- login, rotate, mutate credentials, change permissions;
- migrate, administer, bill, purchase, send, trigger jobs;
- unrestricted file reads, unrestricted HTTP requests, unrestricted SQL, or arbitrary command execution.

If the repository is mostly side-effecting and has no clear read-only surface, tell the user the safe wrapper is blocked and ask whether they want to start a side-effecting MCP design.

## MCP Wrapper Contract

Write this contract before implementation:

```markdown
## GitHub Repo to MCP-Go Wrapper Contract

**Source repo:**
**Local clone path:**
**Inspected commit:**
**Wrapper server name:**
**Go module/package:**
**Transport:** stdio
**Client target:** TasteCode | Claude Desktop | other

### Evidence inspected
- README/docs:
- Manifest/config files:
- CLI/API entrypoints:
- Tests/examples:
- Auth/config references:

### Read-only MCP capabilities
- Tools:
- Resources:
- Prompts:

### Excluded capabilities
- Write/delete/admin operations:
- Ambiguous operations without repo evidence:
- Operations requiring unavailable credentials:

### Security
- Auth/env vars:
- File access:
- Network access:
- Logging destination:
- Timeouts/rate limits:
- Secret redaction rules:

### Operations
- Binary/command:
- Arguments/flags:
- Config files/env:
- Health/readiness:

### Verification
- Unit tests:
- Protocol smoke tests:
- Client config smoke tests:
- Optional live checks:
```

Replace every placeholder with a concrete decision. If a section does not apply, write `None` and explain why.

## Implementation Handoff

After the contract is complete:

- Use `mcp-go-server-builder` for `github.com/mark3labs/mcp-go` APIs, server construction, tool/resource/prompt registration, stdio rules, logging rules, and verification commands.
- Keep stdout reserved for MCP protocol frames. Never write logs, banners, prompts, or progress text to stdout for stdio servers.
- Return user/domain problems as MCP tool error results where appropriate, and reserve process/server errors for infrastructure failures.
- Add tests for schema validation, read-only behavior, redaction, and protocol smoke checks.

For TasteCode packaging, use `tastecode-plugin-mcp-builder` after the MCP server contract exists. Do not turn this skill into a plugin generator.

## Blockers and Recovery

Stop and report the blocker when:

- the GitHub repository URL is missing, invalid, private without access, or unsupported;
- clone or checkout fails;
- the repository has no stable CLI, API, module, package, or documented read-only surface;
- the only obvious operations are write/delete/admin operations;
- required credentials are unknown or unavailable;
- the user requests side effects before a separate safety design exists.

A blocker report should include what was inspected, why the wrapper is blocked, and the next safe recovery step.
```

- [ ] **Step 3: Run the focused `mcp-go` tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools
python3 AutoByTaste_test.py McpGoSkillTest -v
```

Expected: PASS for all three `McpGoSkillTest` tests.

---

### Task 3: Run the complete AutoByTaste tool test suite and content checks

**Files:**
- Verify: `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
- Verify: `go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md`

- [ ] **Step 1: Run the full AutoByTaste unit tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools
python3 AutoByTaste_test.py -v
```

Expected: PASS for all tests, including existing Transformer, manifest, plugin MCP builder skill, and new `McpGoSkillTest` tests.

- [ ] **Step 2: Search the new skill for unresolved placeholders and forbidden weak wording**

Run:

```bash
SKILL='/Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md'
rg -n 'TBD|TODO|FIXME|implement later|fill in details|Add appropriate|Write tests for the above|Similar to Task' "$SKILL" || true
```

Expected: no matches.

- [ ] **Step 3: Verify load/search manually through the tool**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/AutoByTaste/tools
printf '%s' '{"action":"load","name":"mcp-go"}' | python3 AutoByTaste.py
printf '%s' '{"action":"search","query":"github repo mcp-go wrapper","max_results":10}' | python3 AutoByTaste.py
```

Expected: both commands return JSON with `"ok": true`; the load output includes `"name": "mcp-go"`, and the search output includes a match named `mcp-go`.

- [ ] **Step 4: Commit the skill and test changes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md go/plugins/AutoByTaste/tools/AutoByTaste_test.py
git commit -m "feat: add mcp-go repo wrapper skill" -- go/plugins/AutoByTaste/assets/skills/mcp-go/SKILL.md go/plugins/AutoByTaste/tools/AutoByTaste_test.py
```

Expected: a new commit containing only the new skill and the focused AutoByTaste tests.

---

## Self-Review Notes

Spec coverage:

- New bundled skill path is covered by Task 2.
- Discovery through existing AutoByTaste scanner is covered by Task 1 and Task 3.
- Trigger-focused frontmatter is covered by `test_mcp_go_skill_loads_with_trigger_focused_frontmatter`.
- Local clone/inspection, read-only default, MCP wrapper contract, safety rules, and blocker reporting are covered by the skill content in Task 2 and fragment tests in Task 1.
- Cross-references to `mcp-go-server-builder`, `tastecode-plugin-mcp-builder`, and `brainstorming` are covered by Task 1.
- No executable tooling or runtime behavior is added; the file structure explicitly keeps `plugin.json`, `AutoByTaste.py`, Go runtime, and Flutter UI unchanged.

Placeholder scan targets are included in Task 3. Type/name consistency is straightforward: the skill directory, frontmatter name, test load name, and expected search result all use exactly `mcp-go`.
