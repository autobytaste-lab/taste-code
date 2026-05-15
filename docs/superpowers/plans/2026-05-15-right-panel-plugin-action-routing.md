# Right-Panel Plugin Action Routing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Route right-panel GitHub workflow actions into clean assistant tasks instead of dumping raw plugin tool JSON, while preserving direct plugin commands for deterministic actions.

**Architecture:** Add an `execution` field to plugin right-sidebar action manifests, parse it in both Go and Flutter models, and branch Flutter right-panel action handling based on execution intent. Assistant workflow actions build a user-facing task prompt with GitHub MCP safety instructions; direct actions continue using the existing `/plugin run ...` prompt helper for compatibility.

**Tech Stack:** Flutter/Dart UI and widget tests, Go plugin manifest structs/tests, JSON plugin manifests, existing TasteCode chat `_submitPrompt` path.

---

## File structure

- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add `execution` to `PluginRightSidebarActionItem`.
  - Add constants/helpers for `assistant_workflow` and `direct` behavior.
  - Add `pluginSidebarAssistantWorkflowPrompt(...)` and rename/keep the existing direct plugin prompt helper.
- Modify `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart`
  - Change `_runPluginSidebarAction(...)` to branch on `action.execution`.
  - Submit assistant workflow prompts with display text such as `GitHub: Issue Plan`.
- Modify `go/internal/plugin/plugin.go`
  - Add `Execution string` to `PluginRightSidebarActionSpec`.
- Modify `go/plugins/github/plugin.json`
  - Mark `issue_plan`, `pr_review`, and `release_notes` as `assistant_workflow`.
  - Mark `mcp_setup` and `status` as `direct`.
- Test `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add model parsing and prompt helper coverage.
- Test `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`
  - Add widget callback coverage that verifies action execution metadata reaches the panel callback.
- Test `go/internal/plugin/plugin_test.go`
  - Add manifest unmarshal coverage for right-sidebar action execution metadata.

## Task 1: Add Flutter action execution model and prompt helpers

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart:5973-6054`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing Flutter model tests**

Add this group near the existing runtime model tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`, before the final helper/client classes:

```dart
group('plugin right-sidebar action execution', () {
  PluginSummaryItem pluginFixture(Map<String, Object?> actionJson) {
    return PluginSummaryItem.fromJson({
      'id': 'github',
      'name': 'GitHub',
      'version': '0.1.0',
      'description': 'GitHub workflows',
      'kind': 'builtin',
      'enabled': true,
      'state': 'ready',
      'lastError': '',
      'toolCount': 1,
      'root': '/tmp/github',
      'ui': {
        'rightSidebarTabs': [
          {
            'id': 'github',
            'title': 'GitHub',
            'icon': 'web',
            'renderer': 'workflowPanel',
            'tool': 'github',
            'inputLabel': 'Repository or task',
            'actions': [actionJson],
          },
        ],
      },
    });
  }

  test('parses explicit assistant workflow execution', () {
    final plugin = pluginFixture({
      'id': 'issue-plan',
      'label': 'Issue Plan',
      'action': 'issue_plan',
      'execution': 'assistant_workflow',
      'primary': true,
    });

    final action = plugin.ui.rightSidebarTabs.single.actions.single;

    expect(action.execution, pluginActionExecutionAssistantWorkflow);
    expect(action.isAssistantWorkflow, isTrue);
    expect(action.isDirectExecution, isFalse);
  });

  test('unknown workflow panel execution falls back to assistant workflow', () {
    final plugin = pluginFixture({
      'id': 'custom-workflow',
      'label': 'Custom Workflow',
      'action': 'custom_workflow',
      'execution': 'custom_future_value',
    });
    final tab = plugin.ui.rightSidebarTabs.single;
    final action = tab.actions.single;

    expect(pluginRightSidebarActionExecution(tab, action),
        pluginActionExecutionAssistantWorkflow);
  });

  test('direct action keeps direct plugin command prompt', () {
    final plugin = pluginFixture({
      'id': 'status',
      'label': 'Status',
      'action': 'status',
      'execution': 'direct',
    });
    final tab = plugin.ui.rightSidebarTabs.single;
    final action = tab.actions.single;

    final prompt = pluginSidebarDirectActionPrompt(
      plugin: plugin,
      tab: tab,
      action: action,
      input: 'owner/repo',
    );

    expect(prompt, '/plugin run github {"action":"status","args":"owner/repo","objective":"owner/repo"}');
  });

  test('assistant workflow prompt is user-facing and hides plugin run command', () {
    final plugin = pluginFixture({
      'id': 'issue-plan',
      'label': 'Issue Plan',
      'action': 'issue_plan',
      'execution': 'assistant_workflow',
    });
    final tab = plugin.ui.rightSidebarTabs.single;
    final action = tab.actions.single;

    final prompt = pluginSidebarAssistantWorkflowPrompt(
      plugin: plugin,
      tab: tab,
      action: action,
      input: 'autobytaste/taste-code issue 123',
    );

    expect(prompt, contains('Run the GitHub right-panel workflow "Issue Plan".'));
    expect(prompt, contains('autobytaste/taste-code issue 123'));
    expect(prompt, contains('Use the configured MCP server'));
    expect(prompt, contains('Do not post comments, apply labels, merge, close, create releases'));
    expect(prompt, isNot(contains('/plugin run')));
    expect(prompt, isNot(contains('Plugin tool: github')));
  });
});
```

- [x] **Step 2: Run the focused Flutter tests and verify failure**

Run from the Flutter package directory:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'plugin right-sidebar action execution'
```

Expected: FAIL because `pluginActionExecutionAssistantWorkflow`, `pluginRightSidebarActionExecution`, `pluginSidebarDirectActionPrompt`, `pluginSidebarAssistantWorkflowPrompt`, and `PluginRightSidebarActionItem.execution` do not exist yet.

- [x] **Step 3: Implement model field and helpers**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, replace the current `PluginRightSidebarActionItem` class and prompt helper region with this code. Keep the existing surrounding classes unchanged.

```dart
const pluginActionExecutionAssistantWorkflow = 'assistant_workflow';
const pluginActionExecutionDirect = 'direct';

class PluginRightSidebarActionItem {
  const PluginRightSidebarActionItem({
    required this.id,
    required this.label,
    required this.description,
    required this.tool,
    required this.action,
    required this.promptTemplate,
    required this.execution,
    required this.primary,
  });

  factory PluginRightSidebarActionItem.fromJson(Map<String, dynamic> json) {
    final action = _string(json['action']);
    return PluginRightSidebarActionItem(
      id: _string(json['id'], fallback: action),
      label: _string(json['label']),
      description: _string(json['description']),
      tool: _string(json['tool']),
      action: action,
      promptTemplate: _string(json['promptTemplate']),
      execution: _string(json['execution']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String label;
  final String description;
  final String tool;
  final String action;
  final String promptTemplate;
  final String execution;
  final bool primary;

  bool get isAssistantWorkflow =>
      execution.trim() == pluginActionExecutionAssistantWorkflow;

  bool get isDirectExecution =>
      execution.trim() == pluginActionExecutionDirect;
}

String pluginRightSidebarActionExecution(
  PluginRightSidebarTabItem tab,
  PluginRightSidebarActionItem action,
) {
  final execution = action.execution.trim();
  if (execution == pluginActionExecutionDirect ||
      execution == pluginActionExecutionAssistantWorkflow) {
    return execution;
  }
  if (tab.renderer.trim() == 'workflowPanel') {
    return pluginActionExecutionAssistantWorkflow;
  }
  return pluginActionExecutionDirect;
}

String pluginRightSidebarTabKey(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
) {
  return '${plugin.id}:${tab.id}';
}

String pluginSidebarActionDisplayText({
  required PluginSummaryItem plugin,
  required PluginRightSidebarActionItem action,
}) {
  final pluginName = plugin.name.trim().isEmpty ? plugin.id.trim() : plugin.name.trim();
  final actionLabel = action.label.trim();
  if (actionLabel.isEmpty) {
    return '$pluginName action';
  }
  return '$pluginName: $actionLabel';
}

String pluginSidebarDirectActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final trimmedInput = input.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final actionName = action.action.trim();
  final template = action.promptTemplate.trim();
  if (template.isNotEmpty) {
    return template
        .replaceAll('{plugin}', plugin.name)
        .replaceAll('{tool}', tool)
        .replaceAll('{action}', actionName)
        .replaceAll('{input}', trimmedInput);
  }
  final payload = <String, Object>{};
  if (actionName.isNotEmpty) {
    payload['action'] = actionName;
  }
  if (trimmedInput.isNotEmpty) {
    payload['args'] = trimmedInput;
    payload['objective'] = trimmedInput;
  }
  final encoded = jsonEncode(payload);
  return '/plugin run ${tool.isEmpty ? plugin.name : tool} $encoded';
}

String pluginSidebarActionPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  return pluginSidebarDirectActionPrompt(
    plugin: plugin,
    tab: tab,
    action: action,
    input: input,
  );
}

String pluginSidebarAssistantWorkflowPrompt({
  required PluginSummaryItem plugin,
  required PluginRightSidebarTabItem tab,
  required PluginRightSidebarActionItem action,
  required String input,
}) {
  final pluginName = plugin.name.trim().isEmpty ? plugin.id.trim() : plugin.name.trim();
  final actionLabel = action.label.trim().isEmpty ? action.action.trim() : action.label.trim();
  final actionName = action.action.trim();
  final tool = (action.tool.trim().isNotEmpty ? action.tool : tab.tool).trim();
  final trimmedInput = input.trim();
  final buffer = StringBuffer()
    ..writeln('Run the $pluginName right-panel workflow "$actionLabel".')
    ..writeln()
    ..writeln('Workflow metadata:')
    ..writeln('- Plugin: $pluginName')
    ..writeln('- Tool: ${tool.isEmpty ? plugin.id : tool}')
    ..writeln('- Action: ${actionName.isEmpty ? action.id : actionName}')
    ..writeln('- Source: right panel')
    ..writeln();
  if (trimmedInput.isNotEmpty) {
    buffer
      ..writeln('User-provided context:')
      ..writeln(trimmedInput)
      ..writeln();
  } else {
    buffer
      ..writeln('User-provided context: none')
      ..writeln();
  }
  buffer
    ..writeln('Instructions:')
    ..writeln('1. Use the configured MCP server for live $pluginName state when the workflow needs live repository data.')
    ..writeln('2. Discover available MCP tools before attempting live $pluginName operations.')
    ..writeln('3. Ask only for missing blockers, such as repository, issue, pull request, or release context.')
    ..writeln('4. Do not post comments, apply labels, merge, close, create releases, or change repository settings unless the user explicitly approves that mutation in this conversation.')
    ..writeln('5. If the $pluginName MCP server is unavailable, explain the recovery steps clearly and avoid exposing raw plugin workflow JSON.')
    ..writeln('6. Present the result as a concise assistant response for the user, not as a plugin tool transcript.');
  return buffer.toString().trimRight();
}
```

- [x] **Step 4: Run the focused Flutter tests and verify pass**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'plugin right-sidebar action execution'
```

Expected: PASS.

- [x] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat(ui): model plugin sidebar action execution"
```

## Task 2: Route Flutter right-panel actions by execution intent

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart:559-575`
- Test: `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`

- [x] **Step 1: Write failing widget callback test**

Add this test inside the existing `group('plugin right-sidebar compact dashboard', () { ... })` in `clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart`:

```dart
testWidgets('passes assistant workflow execution metadata when action is tapped',
    (tester) async {
  final plugin = _pluginFixture(actions: const [
    {
      'id': 'issue-plan',
      'label': 'Issue Plan',
      'action': 'issue_plan',
      'execution': 'assistant_workflow',
      'primary': true,
    },
  ]);
  final item = pluginRightSidebarTabs([plugin]).single;
  final executions = <String>[];

  await tester.pumpWidget(_panelHost(PluginWorkflowPanel(
    item: item,
    onRunAction: (plugin, tab, action, input) async {
      executions.add(pluginRightSidebarActionExecution(tab, action));
    },
  )));

  await tester.enterText(
      find.byKey(ValueKey('plugin-sidebar-input-${item.key}')),
      'autobytaste/taste-code issue 123');
  await tester.tap(find.widgetWithText(ElevatedButton, 'Issue Plan'));
  await tester.pump();
  await tester.pump();

  expect(executions, [pluginActionExecutionAssistantWorkflow]);
});
```

- [x] **Step 2: Run widget test and verify failure before Task 1 is implemented**

If Task 1 is already complete, this test may pass immediately. Otherwise run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/plugin_sidebar_panel_test.dart --plain-name 'passes assistant workflow execution metadata when action is tapped'
```

Expected before Task 1: FAIL because execution helpers do not exist. Expected after Task 1: PASS.

- [x] **Step 3: Implement right-panel action routing**

In `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart`, replace `_runPluginSidebarAction(...)` with:

```dart
Future<void> _runPluginSidebarAction(
  PluginSummaryItem plugin,
  PluginRightSidebarTabItem tab,
  PluginRightSidebarActionItem action,
  String input,
) {
  final execution = pluginRightSidebarActionExecution(tab, action);
  final display = pluginSidebarActionDisplayText(
    plugin: plugin,
    action: action,
  );
  final prompt = execution == pluginActionExecutionDirect
      ? pluginSidebarDirectActionPrompt(
          plugin: plugin,
          tab: tab,
          action: action,
          input: input,
        )
      : pluginSidebarAssistantWorkflowPrompt(
          plugin: plugin,
          tab: tab,
          action: action,
          input: input,
        );
  return _submitPrompt(prompt, displayText: display);
}
```

- [x] **Step 4: Run focused Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'plugin right-sidebar action execution'
flutter test test/plugin_sidebar_panel_test.dart --plain-name 'passes assistant workflow execution metadata when action is tapped'
```

Expected: both PASS.

- [x] **Step 5: Run broader right-panel Flutter tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/plugin_sidebar_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS. Existing right-panel tab behavior should not regress.

- [x] **Step 6: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart
git commit -m "feat(ui): route plugin sidebar workflow actions"
```

## Task 3: Add Go manifest execution field and GitHub metadata

**Files:**
- Modify: `go/internal/plugin/plugin.go:147-155`
- Modify: `go/plugins/github/plugin.json:20-43`
- Test: `go/internal/plugin/plugin_test.go`

- [x] **Step 1: Write failing Go manifest test**

Add this test to `go/internal/plugin/plugin_test.go` near other manifest tests:

```go
func TestPluginManifest_RightSidebarActionExecution(t *testing.T) {
	var manifest PluginManifest
	data := []byte(`{
		"name": "github",
		"version": "0.1.0",
		"ui": {
			"rightSidebarTabs": [
				{
					"id": "github",
					"title": "GitHub",
					"renderer": "workflowPanel",
					"tool": "github",
					"actions": [
						{
							"id": "issue-plan",
							"label": "Issue Plan",
							"action": "issue_plan",
							"execution": "assistant_workflow",
							"primary": true
						},
						{
							"id": "status",
							"label": "Status",
							"action": "status",
							"execution": "direct"
						}
					]
				}
			]
		}
	}`)
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	actions := manifest.UI.RightSidebarTabs[0].Actions
	if got := actions[0].Execution; got != "assistant_workflow" {
		t.Fatalf("issue plan execution = %q, want assistant_workflow", got)
	}
	if got := actions[1].Execution; got != "direct" {
		t.Fatalf("status execution = %q, want direct", got)
	}
}
```

- [x] **Step 2: Run Go test and verify failure**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/plugin -run TestPluginManifest_RightSidebarActionExecution -count=1
```

Expected: FAIL because `PluginRightSidebarActionSpec.Execution` does not exist.

- [x] **Step 3: Add Go manifest field**

In `go/internal/plugin/plugin.go`, update `PluginRightSidebarActionSpec` to include `Execution`:

```go
type PluginRightSidebarActionSpec struct {
	ID             string `json:"id,omitempty"`
	Label          string `json:"label"`
	Description    string `json:"description,omitempty"`
	Tool           string `json:"tool,omitempty"`
	Action         string `json:"action,omitempty"`
	Execution      string `json:"execution,omitempty"`
	PromptTemplate string `json:"promptTemplate,omitempty"`
	Primary        bool   `json:"primary,omitempty"`
}
```

- [x] **Step 4: Update bundled GitHub plugin manifest**

In `go/plugins/github/plugin.json`, update the right-sidebar action entries so the actions array contains these objects:

```json
{
  "id": "issue-plan",
  "label": "Issue Plan",
  "action": "issue_plan",
  "execution": "assistant_workflow",
  "primary": true
},
{
  "id": "pr-review",
  "label": "PR Review",
  "action": "pr_review",
  "execution": "assistant_workflow"
},
{
  "id": "release-notes",
  "label": "Release Notes",
  "action": "release_notes",
  "execution": "assistant_workflow"
},
{
  "id": "mcp-setup",
  "label": "MCP Setup",
  "action": "mcp_setup",
  "execution": "direct"
},
{
  "id": "status",
  "label": "Status",
  "action": "status",
  "execution": "direct"
}
```

- [x] **Step 5: Run Go plugin tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/plugin -run 'TestPluginManifest_RightSidebarActionExecution|TestPluginManifest_Validation' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/plugin/plugin.go go/internal/plugin/plugin_test.go go/plugins/github/plugin.json
git commit -m "feat(plugin): declare sidebar action execution intent"
```

## Task 4: Add regression coverage for GitHub manifest and prompt behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Modify: `go/internal/plugin/plugin_test.go`

- [x] **Step 1: Add Flutter regression test for GitHub issue-plan prompt**

Add this test to the `plugin right-sidebar action execution` group in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('github issue plan assistant workflow prompt avoids raw plugin transcript markers', () {
  final plugin = PluginSummaryItem.fromJson({
    'id': 'github',
    'name': 'GitHub',
    'version': '0.1.0',
    'description': 'GitHub workflows',
    'kind': 'builtin',
    'enabled': true,
    'state': 'ready',
    'lastError': '',
    'toolCount': 1,
    'root': '/tmp/github',
    'ui': {
      'rightSidebarTabs': [
        {
          'id': 'github',
          'title': 'GitHub',
          'renderer': 'workflowPanel',
          'tool': 'github',
          'actions': [
            {
              'id': 'issue-plan',
              'label': 'Issue Plan',
              'action': 'issue_plan',
              'execution': 'assistant_workflow',
              'primary': true,
            },
          ],
        },
      ],
    },
  });
  final tab = plugin.ui.rightSidebarTabs.single;
  final action = tab.actions.single;

  final display = pluginSidebarActionDisplayText(plugin: plugin, action: action);
  final prompt = pluginSidebarAssistantWorkflowPrompt(
    plugin: plugin,
    tab: tab,
    action: action,
    input: 'owner/repo issue 456',
  );

  expect(display, 'GitHub: Issue Plan');
  expect(prompt, contains('Run the GitHub right-panel workflow "Issue Plan".'));
  expect(prompt, contains('owner/repo issue 456'));
  expect(prompt, isNot(contains('/plugin run github')));
  expect(prompt, isNot(contains('Plugin tool: github')));
  expect(prompt, isNot(contains('"action":"issue_plan"')));
});
```

- [x] **Step 2: Add Go regression test for bundled GitHub plugin manifest**

Add this test to `go/internal/plugin/plugin_test.go`:

```go
func TestBundledGitHubManifest_RightSidebarActionExecution(t *testing.T) {
	manifestPath := filepath.Join("..", "..", "plugins", "github", "plugin.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read github plugin manifest: %v", err)
	}
	var manifest PluginManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("unmarshal github plugin manifest: %v", err)
	}
	if len(manifest.UI.RightSidebarTabs) != 1 {
		t.Fatalf("right sidebar tab count = %d, want 1", len(manifest.UI.RightSidebarTabs))
	}
	actions := map[string]string{}
	for _, action := range manifest.UI.RightSidebarTabs[0].Actions {
		actions[action.Action] = action.Execution
	}
	want := map[string]string{
		"issue_plan":    "assistant_workflow",
		"pr_review":     "assistant_workflow",
		"release_notes": "assistant_workflow",
		"mcp_setup":     "direct",
		"status":        "direct",
	}
	for action, execution := range want {
		if got := actions[action]; got != execution {
			t.Fatalf("github action %s execution = %q, want %q", action, got, execution)
		}
	}
}
```

- [x] **Step 3: Run regression tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart --plain-name 'github issue plan assistant workflow prompt avoids raw plugin transcript markers'

cd /Users/dev/autobytaste/taste-code/go
go test ./internal/plugin -run 'TestBundledGitHubManifest_RightSidebarActionExecution|TestPluginManifest_RightSidebarActionExecution' -count=1
```

Expected: both PASS.

- [x] **Step 4: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/test/runtime_models_test.dart go/internal/plugin/plugin_test.go
git commit -m "test: cover github sidebar workflow routing"
```

## Task 5: Final verification and cleanup

**Files:**
- Verify only; no planned source changes unless tests reveal a defect.

- [x] **Step 1: Run relevant Flutter test suite**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart test/plugin_sidebar_panel_test.dart test/right_panel_tabs_test.dart
```

Expected: PASS.

- [x] **Step 2: Run relevant Go test suite**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/plugin ./internal/pluginmcp ./internal/runtime -count=1
```

Expected: PASS.

- [x] **Step 3: Inspect final diff for accidental unrelated edits**

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat HEAD~4..HEAD
git diff --name-only HEAD~4..HEAD
```

Expected changed files include only:

```text
clients/flutter/tastecode_ui/lib/src/app/taste_code_home_right_panel.dart
clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart
clients/flutter/tastecode_ui/test/plugin_sidebar_panel_test.dart
clients/flutter/tastecode_ui/test/runtime_models_test.dart
go/internal/plugin/plugin.go
go/internal/plugin/plugin_test.go
go/plugins/github/plugin.json
```

- [x] **Step 4: Manual smoke-check behavior in the UI**

Run the app using the repository’s normal development command, open the GitHub right-sidebar tab, enter `owner/repo issue 123`, and click **Issue Plan**.

Expected behavior:

```text
The chat user-facing display is: GitHub: Issue Plan
The submitted assistant prompt asks to run the GitHub workflow.
The prompt does not contain: /plugin run github
The conversation does not show a raw Plugin tool: github transcript as the main outcome.
```

- [x] **Step 5: Commit verification fixes only if needed**

If Step 1 or Step 2 required small fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui go/internal/plugin go/plugins/github/plugin.json
git commit -m "fix: stabilize plugin sidebar workflow routing"
```

If no fixes were needed, do not create an empty commit.

## Self-review

- Spec coverage: The plan covers the model field, assistant-vs-direct routing, GitHub manifest metadata, assistant prompt safety instructions, fallback behavior for unknown workflow panel execution, and regression assertions against `/plugin run github` / `Plugin tool: github` leakage.
- Placeholder scan: No `TBD`, `TODO`, “similar to”, or unspecified edge-case steps remain. Every code-changing step includes concrete code and exact commands.
- Type consistency: Dart uses `execution`, `pluginActionExecutionAssistantWorkflow`, `pluginActionExecutionDirect`, `pluginRightSidebarActionExecution`, `pluginSidebarDirectActionPrompt`, `pluginSidebarAssistantWorkflowPrompt`, and `pluginSidebarActionDisplayText` consistently. Go uses `Execution string \`json:"execution,omitempty"\`` consistently with `plugin.json` values.
