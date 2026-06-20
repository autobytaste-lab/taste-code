# Right-panel plugin action routing design

Date: 2026-05-15
Status: Approved for implementation planning

## Problem

Clicking the GitHub right-panel action **Issue Plan** currently submits a low-level plugin command into the conversation:

```text
/plugin run github {"action":"issue_plan"}
```

The bundled GitHub plugin responds with a workflow prompt object. The chat then displays a raw tool result such as `Plugin tool: github`, the plugin input, and JSON output. This is confusing because the user expected TasteCode to handle the GitHub workflow, including MCP usage, not to expose the plugin prompt plumbing.

The underlying issue is that the Flutter right-panel action path treats all plugin actions as direct plugin tool invocations. Workflow actions such as GitHub issue planning need to launch an assistant task that can use MCP tools during the turn, while deterministic actions such as status or setup can run directly.

## Goals

- Prevent GitHub workflow actions from surfacing raw `Plugin tool: github` workflow JSON as the main conversation outcome.
- Preserve right-panel plugin actions as a first-class UI feature.
- Route deterministic plugin actions directly and route complex workflow actions through an assistant task.
- Keep GitHub safety rules intact: ask before comments, labels, merges, closes, releases, or repository setting changes.
- Keep the implementation focused on GitHub/right-panel workflow actions, with a small metadata shape that other plugins can adopt later.

## Non-goals

- Rebuild the entire plugin system.
- Add broad direct backend execution for every plugin workflow.
- Automatically mutate GitHub state from the right panel.
- Solve unrelated MCP authentication or server lifecycle issues beyond reporting clear recovery guidance.

## Current behavior

The relevant current flow is:

```text
Right panel button
→ pluginSidebarActionPrompt()
→ /plugin run github {"action":"issue_plan"}
→ plugin tool returns workflow JSON/prompt
→ chat displays raw “Plugin tool: github … Output …”
```

The GitHub plugin manifest declares a `workflowPanel` tab with actions including `issue_plan`, `pr_review`, `release_notes`, `mcp_setup`, and `status`. The Flutter handler `_runPluginSidebarAction()` currently builds a plugin run prompt for all of them.

## Proposed behavior

Introduce explicit plugin action execution intent:

- `assistant_workflow`: launches a clean assistant task prompt. The assistant uses MCP tools during the conversation as needed.
- `direct`: invokes the plugin/tool directly and presents a compact result outside the raw chat transcript path.

New flow:

```text
Right panel button
→ inspect action execution intent
→ if direct:
     call direct plugin/tool path and show compact status/result
  if assistant_workflow:
     build a user-facing assistant task prompt
     submit that prompt to chat
     assistant uses MCP tools during the turn
```

For the bundled GitHub plugin:

- `issue_plan`, `pr_review`, and `release_notes` are `assistant_workflow` actions.
- `status`, `mcp_setup`, and future setup/config actions are `direct` actions.

## Data model

Extend right-sidebar action metadata with an optional execution field:

```json
{
  "id": "issue-plan",
  "label": "Issue Plan",
  "action": "issue_plan",
  "execution": "assistant_workflow",
  "primary": true
}
```

Rules:

- Known values are `assistant_workflow` and `direct`.
- Unknown values should fall back safely to `assistant_workflow` for workflow panels, so the UI avoids dumping low-level plugin JSON.
- Omitted values may preserve compatibility, but GitHub should declare explicit values.

## Flutter design

Update `PluginRightSidebarActionItem` parsing and serialization to include `execution`.

Change `_runPluginSidebarAction()` so it no longer always calls `pluginSidebarActionPrompt()` and submits `/plugin run ...`.

Add or split helpers:

- `pluginSidebarAssistantWorkflowPrompt(...)`: builds a clean assistant task for `assistant_workflow` actions.
- Existing low-level plugin prompt helper should be kept only for direct invocation, or renamed to clarify that it creates a direct plugin command.

For assistant workflow actions, submit:

- Display text: concise, e.g. `GitHub: Issue Plan`.
- Actual prompt: includes plugin name, action label, panel input, repo/issue/task context if supplied, instructions to use configured MCP server when needed, and safety rules.

The assistant prompt should instruct the assistant to:

1. Use the configured MCP server for live GitHub state when needed.
2. Discover MCP tools first when the workflow requires live GitHub access.
3. Ask only for missing blockers, such as repository or issue number.
4. Avoid posting comments or mutating GitHub state unless the user explicitly approves.
5. Report recovery guidance if GitHub MCP is unavailable.

## Direct action design

Direct actions should not be routed as visible workflow-launch chat messages. They may use an existing direct plugin invocation path at first, but their result should be shown as a panel status, toast, or compact action result instead of surfacing raw workflow JSON as the primary conversation output.

If no direct API exists for a specific direct action yet, the implementation plan may phase this in, but workflow actions must stop using the direct plugin-command path.

## Error handling

- Missing repository, issue, PR, or release context: assistant asks for only the missing blocker.
- GitHub MCP unavailable: assistant reports actionable recovery steps from plugin/MCP status.
- Plugin disabled or unavailable: panel shows an error toast or inline status and does not submit a confusing chat prompt.
- Unknown execution intent: fallback to safe assistant workflow behavior.
- Empty panel input is allowed for workflow launch, but the assistant must ask for missing live GitHub context before attempting MCP calls.

## Testing

Add focused regression coverage:

- Flutter model test parses and preserves `PluginRightSidebarActionItem.execution`.
- Flutter prompt test verifies GitHub `issue_plan` builds an assistant workflow prompt, not `/plugin run github ...`.
- Flutter widget/action test verifies clicking **Issue Plan** submits display text `GitHub: Issue Plan` and does not route through the raw plugin result path.
- Go/plugin manifest test verifies the bundled GitHub manifest exposes expected action execution metadata.
- Regression assertion: right-panel workflow-launch path does not surface raw `Plugin tool: github` output for `issue_plan`.

## Acceptance criteria

- Clicking **GitHub → Issue Plan** no longer displays raw plugin tool JSON as the main outcome.
- The resulting assistant turn is understandable to the user and uses GitHub MCP tools when sufficient context is available.
- If context is missing, the assistant asks for the missing repository/issue rather than dumping internal workflow guidance.
- Direct GitHub actions remain available and are clearly separated from assistant workflow actions.
- Existing plugin tabs continue to render, and plugins without the new field do not crash.
